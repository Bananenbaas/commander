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
	resetSent  int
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

func (b *Board) Show(looks []ZoneLook) error { return b.show(looks, false) }

func (b *Board) ShowAfterReset(looks []ZoneLook) error { return b.show(looks, true) }

func (b *Board) show(looks []ZoneLook, reset bool) error {
	if !b.identified {
		return ErrNotIdentified
	}
	if len(looks) == 0 {
		return ErrNoZone
	}
	zones := make([]Zone, len(looks))
	packets := make([]packet, len(looks))
	for i, l := range looks {
		p, err := l.Look.packetFor(l.Zone)
		if err != nil {
			return err
		}
		if err := check(p[:]); err != nil {
			return err
		}
		zones[i], packets[i] = l.Zone, p
	}
	if reset {
		b.headersOn = false
		for _, p := range resetPackets() {
			if err := b.send(p); err != nil {
				return err
			}
		}
	}
	if !b.headersOn && slices.ContainsFunc(zones, func(z Zone) bool { return z.strip }) {
		if err := b.send(headersPacket()); err != nil {
			return err
		}
		b.headersOn = true
		b.sleep(headersWait)
	}
	for _, p := range packets {
		if err := b.send(p); err != nil {
			return err
		}
	}
	return b.send(applyPacket(zones))
}

func (b *Board) send(p packet) error {
	next, err := checkNext(p, b.resetSent)
	b.resetSent = 0
	if err != nil {
		return err
	}
	report := p
	err = b.d.SetFeature(report[:])
	b.note(Exchange{Err: err, data: p})
	if err != nil {
		return fmt.Errorf("gigabyte: send command %02x: %w", p[1], err)
	}
	b.resetSent = next
	return nil
}
