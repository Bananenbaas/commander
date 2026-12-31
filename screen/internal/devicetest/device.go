// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	Red   = "red"
	Green = "green"
	Blue  = "blue"
	Off   = "off"
)

type Packet struct {
	Kind  device.ReportKind
	Bytes []byte
	Wait  time.Duration
	Reply *Read
	Shown int
}

type Span = answer.Span

type Read struct {
	Name    string
	Ask     Packet
	Answer  Packet
	Timeout time.Duration
	Is      func(received []byte) bool
	Need    int
	Zero    bool
	Known   func(answer []byte) []Span
	Texts   []answer.Text
	Mask    []Span
	Needed  bool
	Offered bool
	Check   func(answer []byte) error
	Facts   func(answer []byte) []string
	Back    func(answer []byte) (Packet, bool)
	Example []byte
}

func (r Read) rule() answer.Rule {
	return answer.Rule{
		Starts: r.Answer.Bytes, Is: r.Is, Need: max(r.Need, len(r.Answer.Bytes)), ZeroNumber: r.Zero,
		Check: r.Check, Known: r.Known, Texts: r.Texts, Secret: r.Mask,
	}
}

func (r Read) facts(a answer.Answer) []string {
	if r.Facts == nil {
		return nil
	}
	var out []string
	shown := r.Facts(a.Shown())
	for i, line := range r.Facts(a.Bytes()) {
		if i < len(shown) && line == shown[i] {
			out = append(out, line)
		} else if i < len(shown) {
			if name, _, ok := strings.Cut(shown[i], ": "); ok {
				out = append(out, fmt.Sprintf(textLineLeftOut, name))
			}
		}
	}
	return out
}

func (r Read) by(rule answer.Rule) Read {
	r.Is, r.Need, r.Check, r.Known, r.Texts = rule.Is, rule.Need, rule.Check, rule.Known, rule.Texts
	return r
}

type Answers map[string][]byte

type Show struct {
	Color   string
	Packets []Packet
}

type Zone struct {
	Name      string
	Shows     []Show
	Second    []Show
	AllZones  bool
	EachColor bool
	Strip     bool
	Connector string
	BuiltIn   bool
	Fit       func(shows []Show, a Answers) Fitted
	Explain   func(a Answers) string
	Before    string
	Guide     *Guide
}

type Guide struct {
	Note   string
	Listen *Listen
	Asks   []Question
}

type Listen struct {
	Answer  Packet
	Stage   string
	Wait    time.Duration
	Shown   int
	Prompt  string
	Nothing string
	Release string
	Extra   string
	Known   []Span
	Valid   func(report []byte) bool
	Heard   func(report []byte) bool
	Result  func(report []byte) Told
	Example []byte
}

type Told struct {
	Screen, Report, Result string
}

type Question struct {
	Wait   time.Duration
	Text   string
	Prompt string
	Name   string
	Read   func(typed string) Answer
	Dry    string
}

type Answer struct {
	Result string
	Words  bool
	Last   bool
}

type Fitted struct {
	Shows []Show
	Skip  string
	Note  string
}

type Forbidden struct {
	Kind   device.ReportKind
	At     int
	Prefix []byte
	Why    string
}

func (f Forbidden) is(p Packet) bool {
	return f.Kind == p.Kind && len(p.Bytes) >= f.At+len(f.Prefix) && bytes.Equal(p.Bytes[f.At:f.At+len(f.Prefix)], f.Prefix)
}

type Device struct {
	Name            string
	Vendor, Product uint16
	Match           func(device.HIDCollection) bool
	Unnumbered      bool
	ReadOnly        bool
	Named           func(name string) bool
	OtherName       string
	Programs        []Program
	Background      []Program
	Reads           []Read
	Ready           func(a Answers) error
	Does            string
	Intro           string
	Start           []Packet
	Zones           []Zone
	Known           func(a Answers) bool
	Headers         bool
	AskStrips       bool
	Restore         []Packet
	Back            func(shown []bool) []Packet
	PutBack         string
	WayBack         string
	AskBack         *AskBack
	Watch           *Watch
	Never           []Forbidden
	Example         device.HIDCollection
}

type Use struct {
	Feature, Output bool
}

type Handle interface {
	SetFeature(report []byte) error
	GetFeatureCount(report []byte) (received int, err error)
	Write(report []byte) error
	Read(timeout time.Duration) ([]byte, error)
	Flush() error
	Close() error
}

func (d Device) is(c device.HIDCollection) bool {
	return c.Vendor == d.Vendor && c.Product == d.Product
}

func (d Device) takes(c device.HIDCollection) bool {
	return d.is(c) && (d.Match == nil || d.Match(c))
}

func (d Device) named(c device.HIDCollection, cs []device.HIDCollection) bool {
	return d.Named == nil || slices.ContainsFunc(cs, func(o device.HIDCollection) bool { return d.is(o) && sameDevice(c, o) && d.Named(o.Name) })
}

func sameDevice(a, b device.HIDCollection) bool {
	return a.Path == b.Path || a.Device != "" && a.Device == b.Device
}

func (d Device) steps() int { return stepsOf(d.Zones) }

func stepsOf(zones []Zone) int {
	n := 0
	for _, z := range zones {
		n += len(z.Shows)
	}
	return n
}

func (d Device) slowReads() int {
	var longest time.Duration
	for _, r := range d.Reads {
		if r.Answer.Kind == device.InputReport {
			longest += cmp.Or(r.Timeout, answerWait)
		}
	}
	if longest <= quietFor {
		return 0
	}
	return int(longest.Seconds())
}

func (d Device) packets() []Packet {
	var out []Packet
	for _, r := range d.Reads {
		if len(r.Ask.Bytes) > 0 {
			out = append(out, r.Ask)
		}
	}
	out = append(out, d.Start...)
	for _, z := range d.Zones {
		for _, s := range slices.Concat(z.Shows, z.Second) {
			out = append(out, s.Packets...)
		}
	}
	return append(out, d.Restore...)
}

func (d Device) answers() []Read {
	out := slices.Clone(d.Reads)
	for _, p := range d.packets() {
		if p.Reply != nil {
			out = append(out, *p.Reply)
		}
	}
	return out
}

func (d Device) listens() []Listen {
	var out []Listen
	for _, z := range d.Zones {
		if z.Guide != nil && z.Guide.Listen != nil {
			out = append(out, *z.Guide.Listen)
		}
	}
	return out
}

func (d Device) forbidden(p Packet) error {
	for _, f := range d.Never {
		if f.is(p) {
			return fmt.Errorf("devicetest: % x is on the list, but it's never sent: %s", p.Bytes, f.Why)
		}
	}
	return nil
}

func (d Device) check() error {
	if d.Name == "" || d.WayBack == "" {
		return errors.New("devicetest: a device without a name or a way back")
	}
	for _, r := range d.answers() {
		if len(r.Answer.Bytes) == 0 || r.Answer.Kind == device.OutputReport {
			return fmt.Errorf("devicetest: read %q has no answer to look for", r.Name)
		}
		for _, m := range r.Mask {
			if m.From < 0 || m.To <= m.From {
				return fmt.Errorf("devicetest: read %q hides bytes %d to %d", r.Name, m.From, m.To)
			}
		}
	}
	for _, z := range d.Zones {
		if z.Name == "" || len(z.Shows) == 0 {
			return errors.New("devicetest: a zone without a name or colors")
		}
		for _, s := range slices.Concat(z.Shows, z.Second) {
			if len(s.Packets) == 0 && (z.Guide == nil || z.Guide.Listen == nil) {
				return fmt.Errorf("devicetest: %s has nothing to send for %s", z.Name, s.Color)
			}
		}
	}
	for _, p := range d.packets() {
		if len(p.Bytes) == 0 || p.Kind == device.InputReport {
			return errors.New("devicetest: a packet that can't be sent")
		}
		if err := d.forbidden(p); err != nil {
			return err
		}
	}
	return nil
}
