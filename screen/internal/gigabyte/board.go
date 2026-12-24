// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	headersWait = 50 * time.Millisecond

	chipIDStart = 56
	chipIDEnd   = 60
)

type Exchange struct {
	Read bool
	Err  error
	data packet
}

func (e Exchange) Hex() string {
	last := len(e.data)
	for last > 0 && e.data[last-1] == 0 {
		last--
	}
	if e.Read {
		last = max(last, chipIDEnd)
	}
	var s strings.Builder
	for i, b := range e.data[:last] {
		if i > 0 {
			s.WriteByte(' ')
		}
		if e.Read && i >= chipIDStart && i < chipIDEnd {
			s.WriteString("xx")
			continue
		}
		fmt.Fprintf(&s, "%02x", b)
	}
	if rest := len(e.data) - last; rest > 0 {
		fmt.Fprintf(&s, " + %d x 00", rest)
	}
	return s.String()
}

type Board struct {
	d          Device
	note       func(Exchange)
	sleep      func(time.Duration)
	identified bool
	headersOn  bool
}

func New(d Device, note func(Exchange)) *Board {
	if note == nil {
		note = func(Exchange) {}
	}
	return &Board{d: d, note: note, sleep: time.Sleep}
}

func (b *Board) Close() error {
	b.identified = false
	return b.d.Close()
}

func (b *Board) ReadInfo() (Info, error) {
	b.identified = false
	if err := b.send(infoPacket()); err != nil {
		return Info{}, err
	}
	answer := packet{ReportID}
	err := b.d.GetFeature(answer[:])
	b.note(Exchange{Read: true, Err: err, data: answer})
	if err != nil {
		return Info{}, fmt.Errorf("gigabyte: read information: %w", err)
	}
	info, err := parseInfo(answer)
	if err != nil {
		return Info{}, err
	}
	b.identified = true
	return info, nil
}

func (b *Board) Static(zones []Zone, c Color) error {
	return b.light(zones, effectStatic, c)
}

func (b *Board) Off(zones []Zone) error {
	return b.light(zones, effectStatic, Color{})
}

func (b *Board) Breathing(zones []Zone, c Color) error {
	return b.light(zones, effectBreathing, c)
}

func (b *Board) ColorCycle(zones []Zone) error {
	return b.light(zones, effectCycle, Color{})
}

func (b *Board) light(zones []Zone, effect byte, c Color) error {
	if !b.identified {
		return ErrNotIdentified
	}
	if len(zones) == 0 {
		return ErrNoZone
	}
	if !b.headersOn && slices.ContainsFunc(zones, func(z Zone) bool { return z.strip }) {
		if err := b.send(headersPacket()); err != nil {
			return err
		}
		b.headersOn = true
		b.sleep(headersWait)
	}
	for _, z := range zones {
		if err := b.send(effectPacket(z, effect, c)); err != nil {
			return err
		}
	}
	return b.send(applyPacket(zones))
}

func (b *Board) send(p packet) error {
	if err := check(p[:]); err != nil {
		return err
	}
	report := p
	err := b.d.SetFeature(report[:])
	b.note(Exchange{Err: err, data: p})
	if err != nil {
		return fmt.Errorf("gigabyte: send command %02x: %w", p[1], err)
	}
	return nil
}
