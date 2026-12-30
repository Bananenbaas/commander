// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

type attempt struct {
	op     string
	report []byte
}

type Fake struct {
	attempts []attempt
	Sent     [][]byte
	Reads    int
	Closed   bool
	Queue    [][]byte
	OnSend   func(report []byte) error
	OnGet    func(report []byte) error

	c      device.HIDCollection
	plain  bool
	reads  []Read
	answer []byte
}

func NewFake(d Device, c device.HIDCollection) *Fake {
	f := &Fake{c: c, plain: d.Unnumbered, reads: slices.Clone(d.Reads)}
	for _, p := range d.packets() {
		if p.Reply != nil && p.Reply.Example != nil {
			f.reads = append(f.reads, Read{Ask: p, Answer: p.Reply.Answer, Example: p.Reply.Example})
		}
	}
	for _, l := range d.listens() {
		f.Queue = append(f.Queue, l.Example)
	}
	return f
}

func (f *Fake) takes(kind device.ReportKind, length int, report []byte) error {
	if f.Closed {
		return errors.New("fake: closed")
	}
	if len(report) != length {
		return fmt.Errorf("fake: %s report of %d bytes, want %d", kind, len(report), length)
	}
	ids := f.c.ReportIDs(kind)
	if !slices.Contains(ids, report[0]) && !(f.plain && report[0] == 0 && len(ids) == 0) {
		return fmt.Errorf("fake: %s report %02x isn't listed", kind, report[0])
	}
	return nil
}

func (f *Fake) send(kind device.ReportKind, length int, report []byte) error {
	if err := f.takes(kind, length, report); err != nil {
		return err
	}
	if f.OnSend != nil {
		if err := f.OnSend(report); err != nil {
			return err
		}
	}
	f.Sent = append(f.Sent, bytes.Clone(report))
	for _, r := range f.reads {
		n := len(r.Ask.Bytes)
		if n == 0 || r.Ask.Kind != kind || !bytes.HasPrefix(report, r.Ask.Bytes) || !zero(report[n:]) || r.Example == nil {
			continue
		}
		if r.Answer.Kind == device.FeatureReport {
			f.answer = r.Example
		} else {
			f.Queue = append(f.Queue, r.Example)
		}
	}
	return nil
}

func (f *Fake) SetFeature(report []byte) error {
	f.attempts = append(f.attempts, attempt{"set", bytes.Clone(report)})
	return f.send(device.FeatureReport, f.c.FeatureLen, report)
}

func (f *Fake) Write(report []byte) error {
	f.attempts = append(f.attempts, attempt{"write", bytes.Clone(report)})
	return f.send(device.OutputReport, f.c.OutputLen, report)
}

func (f *Fake) GetFeature(report []byte) error {
	f.attempts = append(f.attempts, attempt{"get", bytes.Clone(report)})
	_, err := f.get(report)
	return err
}

func (f *Fake) GetFeatureCount(report []byte) (int, error) {
	f.attempts = append(f.attempts, attempt{"counted get", bytes.Clone(report)})
	return f.get(report)
}

func (f *Fake) get(report []byte) (int, error) {
	if err := f.takes(device.FeatureReport, f.c.FeatureLen, report); err != nil {
		return 0, err
	}
	f.Reads++
	if f.OnGet != nil {
		if err := f.OnGet(report); err != nil {
			return 0, err
		}
	}
	answer := f.answer
	for _, r := range f.reads {
		if len(r.Ask.Bytes) == 0 && r.Answer.Kind == device.FeatureReport && r.Answer.Bytes[0] == report[0] {
			answer = r.Example
		}
	}
	clear(report)
	copy(report, answer)
	return len(answer), nil
}

func (f *Fake) Read(time.Duration) ([]byte, error) {
	if f.Closed {
		return nil, errors.New("fake: closed")
	}
	if len(f.Queue) == 0 {
		return nil, device.ErrTimeout
	}
	b := make([]byte, f.c.InputLen)
	copy(b, f.Queue[0])
	f.Queue = f.Queue[1:]
	f.Reads++
	return b, nil
}

func (f *Fake) Flush() error {
	return nil
}

func (f *Fake) Close() error {
	f.Closed = true
	return nil
}

func zero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
