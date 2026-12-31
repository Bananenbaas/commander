// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

var (
	ErrRefused   = errors.New("devicetest: not on the list, not sent")
	ErrNotListed = errors.New("devicetest: Windows doesn't list the reports this test needs")

	errClosed  = errors.New("devicetest: the device isn't open")
	errForeign = errors.New(answer.TextForeign)
)

const (
	answerWait = time.Second
	othersMax  = 1000
	hearMax    = 64
)

type DeviceError struct {
	What string
	Err  error
}

func (e *DeviceError) Error() string { return e.What + ": " + e.Err.Error() }
func (e *DeviceError) Unwrap() error { return e.Err }

type unexpectedAnswer struct{ error }

func (e *unexpectedAnswer) Unwrap() error { return e.error }

type exchange struct {
	refused error
	size    int
	read    bool
	kind    device.ReportKind
	sent    []byte
	shown   int
	answer  string
	others  int
	key     string
	facts   []string
	err     error
}

type hooks struct {
	guard func() error
	note  func(exchange)
	sleep func(time.Duration)
	now   func() time.Time
}

type before struct {
	packets map[string]Packet
	closed  bool
}

func newBefore() *before { return &before{packets: map[string]Packet{}} }

type gate struct {
	dev     Device
	c       device.HIDCollection
	before  *before
	asks    map[string]bool
	allowed map[string]bool
	gets    map[byte]bool
	use     Use
	h       Handle
	hooks   hooks
}

func newGate(d Device, c device.HIDCollection) (*gate, error) {
	if d.ReadOnly && !d.takes(c) {
		return nil, ErrRefused
	}
	if err := d.check(); err != nil {
		return nil, err
	}
	g := &gate{dev: d, c: c, before: newBefore(), asks: map[string]bool{}, allowed: map[string]bool{}, gets: map[byte]bool{}}
	for _, p := range d.packets() {
		if d.ReadOnly && !boardAllows(c, p) {
			return nil, ErrRefused
		}
		if err := g.listed(p.Kind, p.Bytes[0], len(p.Bytes)); err != nil {
			return nil, err
		}
		g.allowed[key(p.Kind, g.fill(p))] = true
		g.uses(p.Kind)
	}
	for _, r := range d.Reads {
		if len(r.Ask.Bytes) > 0 {
			g.asks[key(r.Ask.Kind, g.fill(r.Ask))] = true
		}
	}
	for _, l := range d.listens() {
		if err := g.listed(l.Answer.Kind, l.Answer.Bytes[0], l.Shown); err != nil {
			return nil, err
		}
		g.uses(l.Answer.Kind)
	}
	for _, r := range d.answers() {
		if !g.offers(r) {
			continue
		}
		need := max(len(r.Answer.Bytes), len(r.Example))
		for _, m := range r.Mask {
			need = max(need, m.To)
		}
		if err := g.listed(r.Answer.Kind, r.Answer.Bytes[0], need); err != nil {
			return nil, err
		}
		if r.Answer.Kind == device.FeatureReport {
			if d.ReadOnly && (!mysticCollection(c) || r.Answer.Bytes[0] != 0x52) {
				return nil, ErrRefused
			}
			g.gets[r.Answer.Bytes[0]] = true
		}
		g.uses(r.Answer.Kind)
	}
	return g, nil
}

func (g *gate) offers(r Read) bool {
	return !r.Offered || slices.Contains(g.c.ReportIDs(r.Answer.Kind), r.Answer.Bytes[0])
}

func (g *gate) uses(kind device.ReportKind) {
	if kind == device.FeatureReport {
		g.use.Feature = true
	} else {
		g.use.Output = true
	}
}

func (g *gate) length(kind device.ReportKind) int {
	switch kind {
	case device.InputReport:
		return g.c.InputLen
	case device.OutputReport:
		return g.c.OutputLen
	case device.FeatureReport:
		return g.c.FeatureLen
	}
	return 0
}

func (g *gate) listed(kind device.ReportKind, id byte, need int) error {
	ids := g.c.ReportIDs(kind)
	unnumbered := g.dev.Unnumbered && id == 0 && len(ids) == 0
	if !slices.Contains(ids, id) && !unnumbered {
		return fmt.Errorf("%w: no %s report %02x", ErrNotListed, kind, id)
	}
	if n := g.length(kind); n < need {
		return fmt.Errorf("%w: %s reports of %d bytes, %d needed", ErrNotListed, kind, n, need)
	}
	return nil
}

func (g *gate) fill(p Packet) []byte {
	b := make([]byte, max(g.length(p.Kind), len(p.Bytes)))
	copy(b, p.Bytes)
	return b
}

func key(kind device.ReportKind, b []byte) string {
	return string([]byte{byte(kind)}) + string(b)
}

func (g *gate) open(open func(device.HIDCollection, Use) (Handle, error), h hooks) error {
	if err := h.guard(); err != nil {
		return err
	}
	d, err := open(g.c, g.use)
	if err != nil {
		return err
	}
	g.h, g.hooks = d, h
	return nil
}

func (g *gate) close() error {
	if g.h == nil {
		return nil
	}
	h := g.h
	g.h = nil
	return h.Close()
}

func (g *gate) send(p Packet) error {
	if g.h == nil {
		return errClosed
	}
	b := g.fill(p)
	k := key(p.Kind, b)
	if !g.allowed[k] && (g.dev.ReadOnly || !g.isBefore(k)) {
		return fmt.Errorf("%w: %s report % x", ErrRefused, p.Kind, b[:min(len(b), 4)])
	}
	if err := g.hooks.guard(); err != nil {
		return err
	}
	if p.Reply != nil && p.Reply.Answer.Kind == device.InputReport {
		if err := g.h.Flush(); err != nil {
			return &DeviceError{What: "send", Err: err}
		}
	}
	if !g.asks[k] {
		g.before.closed = true
	}
	out := bytes.Clone(b)
	var err error
	if p.Kind == device.FeatureReport {
		err = g.h.SetFeature(out)
	} else {
		err = g.h.Write(out)
	}
	e := exchange{kind: p.Kind, size: len(b), sent: b, shown: p.Shown, err: err}
	if !g.allowed[k] {
		e.answer = answer.Numbers(b)
	}
	g.hooks.note(e)
	if err != nil {
		return &DeviceError{What: "send", Err: err}
	}
	if p.Wait > 0 {
		g.hooks.sleep(p.Wait)
	}
	if p.Reply != nil {
		g.reply(*p.Reply)
	}
	return nil
}

func (g *gate) reply(r Read) {
	a, others, err := g.take(r)
	if err != nil {
		return
	}
	e := received(r.Answer.Kind, a, others)
	e.facts = r.facts(a)
	g.hooks.note(e)
}

func received(kind device.ReportKind, a answer.Answer, others int) exchange {
	return exchange{read: true, kind: kind, size: a.Size(), answer: a.String(), others: others}
}

func (g *gate) read(r Read) (answer.Answer, error) {
	var none answer.Answer
	if g.h == nil {
		return none, errClosed
	}
	if len(r.Answer.Bytes) == 0 {
		return none, ErrRefused
	}
	feature := r.Answer.Kind == device.FeatureReport
	if feature && !g.gets[r.Answer.Bytes[0]] {
		return none, fmt.Errorf("%w: feature report %02x", ErrRefused, r.Answer.Bytes[0])
	}
	if !feature {
		if err := g.h.Flush(); err != nil {
			return none, &DeviceError{What: "read", Err: err}
		}
	}
	if len(r.Ask.Bytes) > 0 {
		if err := g.send(r.Ask); err != nil {
			return none, err
		}
	}
	a, others, err := g.take(r)
	if err != nil {
		return none, err
	}
	g.hooks.note(received(r.Answer.Kind, a, others))
	g.keep(r, a.Bytes())
	return a, nil
}

func (g *gate) hear(l Listen) ([]byte, error) {
	if g.h == nil {
		return nil, errClosed
	}
	if err := g.hooks.guard(); err != nil {
		return nil, err
	}
	if err := g.h.Flush(); err != nil {
		return nil, &DeviceError{What: "listen", Err: err}
	}
	until := g.hooks.now().Add(l.Wait)
	rule := answer.Rule{Starts: l.Answer.Bytes, Is: l.Valid, Known: answer.Spans(l.Known...)}
	for left := hearMax; left > 0; left-- {
		a, others, err := rule.Input(answer.Input{Read: g.h.Read, Now: g.hooks.now, Wait: until.Sub(g.hooks.now()), Most: left})
		if errors.Is(err, device.ErrTimeout) {
			break
		}
		if err != nil {
			g.hooks.note(exchange{read: true, kind: l.Answer.Kind, err: err})
			return nil, &DeviceError{What: "listen", Err: err}
		}
		left -= others
		e := received(l.Answer.Kind, a, 0)
		if e.key = a.Key(); a.MoreThanKnown() {
			e.facts = []string{l.Extra}
		}
		g.hooks.note(e)
		if l.Heard(a.Bytes()) {
			return a.Bytes(), nil
		}
	}
	return nil, nil
}
func (g *gate) keep(r Read, answer []byte) {
	if r.Back == nil || g.before.closed {
		return
	}
	p, ok := r.Back(answer)
	if !ok || g.dev.forbidden(p) != nil || g.listed(p.Kind, p.Bytes[0], len(p.Bytes)) != nil {
		return
	}
	g.before.packets[r.Name] = p
}

func (g *gate) isBefore(k string) bool {
	for _, p := range g.before.packets {
		if key(p.Kind, g.fill(p)) == k {
			return true
		}
	}
	return false
}

func (g *gate) reject(kind device.ReportKind, size int, why error) {
	g.hooks.note(exchange{read: true, kind: kind, size: size, refused: why})
}

func (g *gate) take(r Read) (a answer.Answer, others int, err error) {
	if r.Answer.Kind == device.FeatureReport {
		if err := g.hooks.guard(); err != nil {
			return answer.Answer{}, 0, err
		}
		a, err = r.rule().Feature(g.h.GetFeatureCount, r.Answer.Bytes[0], g.c.FeatureLen)
	} else {
		in := answer.Input{Read: g.h.Read, Now: g.hooks.now, Wait: cmp.Or(max(r.Timeout, 0), answerWait), Most: othersMax, Length: g.c.InputLen}
		if g.dev.ReadOnly {
			in.Over = func(size int) { g.reject(r.Answer.Kind, size, errForeign) }
		}
		a, others, err = r.rule().Input(in)
	}
	var refused *answer.Refused
	switch {
	case errors.As(err, &refused):
		g.reject(r.Answer.Kind, refused.Size, refused)
		return answer.Answer{}, others, &unexpectedAnswer{err}
	case err != nil:
		g.hooks.note(exchange{read: true, kind: r.Answer.Kind, others: others, err: err})
		return answer.Answer{}, others, &DeviceError{What: "read", Err: err}
	}
	return a, others, nil
}

func (e exchange) dry(what string) string {
	return fmt.Sprintf("  %s: %s report, %d bytes: %s", what, e.kind, e.size, e.hex())
}

func (e exchange) hex() string {
	switch {
	case e.read || e.answer != "":
		return e.answer
	case e.shown > 0 && e.shown < len(e.sent):
		return fmt.Sprintf("% x + %d more bytes", e.sent[:e.shown], len(e.sent)-e.shown)
	}
	return answer.Hex(e.sent)
}
