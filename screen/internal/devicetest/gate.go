// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

var (
	ErrRefused   = errors.New("devicetest: not on the list, not sent")
	ErrNotListed = errors.New("devicetest: Windows doesn't list the reports this test needs")

	errClosed = errors.New("devicetest: the device isn't open")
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
	refused   bool
	size      int
	read      bool
	kind      device.ReportKind
	data      []byte
	mask      []Span
	shown     int
	others    int
	left      int
	keyReport bool
	facts     []string
	err       error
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
	g.hooks.note(exchange{kind: p.Kind, data: b, shown: p.Shown, err: err})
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
	b, others, err := g.take(r)
	if b == nil {
		return
	}
	e := exchange{read: true, kind: r.Answer.Kind, data: bytes.Clone(b), mask: r.Mask, others: others}
	e.cut(err)
	if err != nil {
		e.facts = []string{textNotExpected + err.Error()}
	} else if r.Facts != nil {
		e.facts = r.Facts(b)
	}
	g.hooks.note(e)
}

func (g *gate) read(r Read) ([]byte, error) {
	if g.h == nil {
		return nil, errClosed
	}
	if len(r.Answer.Bytes) == 0 {
		return nil, ErrRefused
	}
	feature := r.Answer.Kind == device.FeatureReport
	if feature && !g.gets[r.Answer.Bytes[0]] {
		return nil, fmt.Errorf("%w: feature report %02x", ErrRefused, r.Answer.Bytes[0])
	}
	if !feature {
		if err := g.h.Flush(); err != nil {
			return nil, &DeviceError{What: "read", Err: err}
		}
	}
	if len(r.Ask.Bytes) > 0 {
		if err := g.send(r.Ask); err != nil {
			return nil, err
		}
	}
	b, others, err := g.take(r)
	if b == nil {
		return nil, err
	}
	data := bytes.Clone(b)
	if g.dev.ReadOnly {
		r.hide(data)
	}
	e := exchange{read: true, kind: r.Answer.Kind, data: data, mask: r.Mask, others: others}
	e.cut(err)
	g.hooks.note(e)
	if err != nil {
		return nil, err
	}
	g.keep(r, b)
	return b, nil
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
	for range hearMax {
		left := until.Sub(g.hooks.now())
		if left <= 0 {
			break
		}
		b, err := g.h.Read(left)
		if errors.Is(err, device.ErrTimeout) {
			break
		}
		if err != nil {
			g.hooks.note(exchange{read: true, kind: l.Answer.Kind, err: err})
			return nil, &DeviceError{What: "listen", Err: err}
		}
		if !bytes.HasPrefix(b, l.Answer.Bytes) || !l.Valid(b) {
			continue
		}
		e := exchange{read: true, kind: l.Answer.Kind, data: bytes.Clone(b), keyReport: true}
		if l.Extra(b) {
			e.facts = []string{textDeckExtra}
		}
		g.hooks.note(e)
		if l.Heard(b) {
			return b, nil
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

func (r Read) hide(b []byte) {
	for _, m := range r.Mask {
		clear(b[min(m.From, len(b)):min(m.To, len(b))])
	}
}

type countedFeature interface {
	GetFeatureCount(report []byte) (int, error)
}

func (g *gate) reject(kind device.ReportKind, size int) {
	g.hooks.note(exchange{read: true, kind: kind, refused: true, size: size})
}

func (g *gate) take(r Read) (b []byte, others int, err error) {
	if r.Answer.Kind == device.FeatureReport {
		if err := g.hooks.guard(); err != nil {
			return nil, 0, err
		}
		b = make([]byte, g.c.FeatureLen)
		b[0] = r.Answer.Bytes[0]
		if g.dev.ReadOnly {
			h, ok := g.h.(countedFeature)
			if !ok {
				return nil, 0, &DeviceError{What: "read", Err: errors.ErrUnsupported}
			}
			var n int
			n, err = h.GetFeatureCount(b)
			if err == nil && (n != len(b) || b[0] != r.Answer.Bytes[0]) {
				g.reject(r.Answer.Kind, n)
				return nil, 0, &unexpectedAnswer{ErrRefused}
			}
		} else {
			err = g.h.GetFeature(b)
		}
	} else {
		b, others, err = g.listen(r)
	}
	if err != nil {
		g.hooks.note(exchange{read: true, kind: r.Answer.Kind, others: others, err: err})
		return nil, 0, &DeviceError{What: "read", Err: err}
	}
	if !g.dev.ReadOnly {
		r.hide(b)
	}
	if r.Check != nil {
		if err := r.Check(b); err != nil {
			if g.dev.ReadOnly {
				g.reject(r.Answer.Kind, len(b))
				return nil, 0, &unexpectedAnswer{err}
			}
			return b, others, &unexpectedAnswer{err}
		}
	}
	return b, others, nil
}

func (g *gate) listen(r Read) (answer []byte, others int, err error) {
	wait := r.Timeout
	if wait <= 0 {
		wait = answerWait
	}
	until := g.hooks.now().Add(wait)
	for others < othersMax {
		left := until.Sub(g.hooks.now())
		if left <= 0 {
			break
		}
		b, err := g.h.Read(left)
		if err != nil {
			return nil, others, err
		}
		if bytes.HasPrefix(b, r.Answer.Bytes) && (!g.dev.ReadOnly || len(b) == g.c.InputLen) {
			full := make([]byte, max(len(b), g.c.InputLen))
			copy(full, b)
			return full, others, nil
		}
		if g.dev.ReadOnly {
			g.reject(r.Answer.Kind, len(b))
		}
		others++
	}
	return nil, others, device.ErrTimeout
}

func (e exchange) dry(what string) string {
	return fmt.Sprintf("  %s: %s report, %d bytes: %s", what, e.kind, len(e.data), e.hex())
}

func (e exchange) hex() string {
	if e.left > 0 {
		return fmt.Sprintf("% x + %d bytes left out", e.data, e.left)
	}
	if e.shown > 0 && e.shown < len(e.data) {
		return fmt.Sprintf("% x + %d more bytes", e.data[:e.shown], len(e.data)-e.shown)
	}
	last := len(e.data)
	for last > 0 && e.data[last-1] == 0 {
		last--
	}
	for _, m := range e.mask {
		last = max(last, min(m.To, len(e.data)))
	}
	var s strings.Builder
	for i, v := range e.data[:last] {
		if i > 0 {
			s.WriteByte(' ')
		}
		if slices.ContainsFunc(e.mask, func(m Span) bool { return i >= m.From && i < m.To }) {
			s.WriteString("xx")
			continue
		}
		fmt.Fprintf(&s, "%02x", v)
	}
	if rest := len(e.data) - last; rest > 0 {
		if last > 0 {
			s.WriteString(" + ")
		}
		fmt.Fprintf(&s, "%d x 00", rest)
	}
	return s.String()
}
