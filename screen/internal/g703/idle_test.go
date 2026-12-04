// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

// Our sector holds the factory times: 60 s and 240 s, little endian.
func TestIdleAsRead(t *testing.T) {
	raw := load(t, "sector-0001.bin")
	if !bytes.Equal(raw[28:32], []byte{0x3c, 0x00, 0xf0, 0x00}) {
		t.Fatalf("bytes 28 to 31: % x, want 3c 00 f0 00", raw[28:32])
	}
	if got := measured(t).Idle(); got != (Idle{DimAfter: 60, OffAfter: 240}) {
		t.Errorf("Idle() = %+v, want 60 and 240", got)
	}
}

func TestSetIdleBytesAndCRC(t *testing.T) {
	before := load(t, "sector-0001.bin")
	for _, c := range []struct {
		set  Idle
		want []byte // bytes 28 to 31
		at   []int
	}{
		// The pair written on the mouse on 2026-12-04.
		{Idle{60, 120}, []byte{0x3c, 0x00, 0x78, 0x00}, []int{30, 253, 254}},
		{Idle{120, 240}, []byte{0x78, 0x00, 0xf0, 0x00}, []int{28, 253, 254}},
		// 300 is 012c and 600 is 0258: the low byte comes first.
		{Idle{300, 600}, []byte{0x2c, 0x01, 0x58, 0x02}, []int{28, 29, 30, 31, 253, 254}},
		{Idle{600, 300}, []byte{0x58, 0x02, 0x2c, 0x01}, []int{28, 29, 30, 31, 253, 254}},
	} {
		p := measured(t)
		if err := p.SetIdle(c.set); err != nil {
			t.Fatalf("%+v: %v", c.set, err)
		}
		after := p.Bytes()
		if !bytes.Equal(after[28:32], c.want) {
			t.Errorf("%+v: bytes 28 to 31 % x, want % x", c.set, after[28:32], c.want)
		}
		if got := differ(before, after); !sameInts(got, c.at) {
			t.Errorf("%+v: bytes %v changed, want %v", c.set, got, c.at)
		}
		// The check value is the CRC of the 253 bytes before it, big endian.
		crc := CRC(after[:253])
		if after[253] != byte(crc>>8) || after[254] != byte(crc) {
			t.Errorf("%+v: check value % x, want %04x", c.set, after[253:], crc)
		}
		if err := Check(after); err != nil {
			t.Errorf("%+v: %v", c.set, err)
		}
		if got := p.Idle(); got != c.set {
			t.Errorf("read back %+v, want %+v", got, c.set)
		}
	}
}

// The check value of the pair written on the mouse, worked out apart from
// this package and kept: a change of the CRC or of the place of the times
// shows here.
func TestSetIdleKnownCRC(t *testing.T) {
	p := measured(t)
	if err := p.SetIdle(Idle{60, 120}); err != nil {
		t.Fatal(err)
	}
	after := p.Bytes()
	if !bytes.Equal(after[253:], []byte{0x49, 0x17}) {
		t.Errorf("check value % x, want 49 17 (it was 2c ac)", after[253:])
	}
}

// The times as read, also the factory 240 that is not among the four,
// change nothing.
func TestSetIdleAsReadKeepsTheSector(t *testing.T) {
	p := measured(t)
	if err := p.SetIdle(p.Idle()); err != nil {
		t.Fatal(err)
	}
	if got := sum(p.Bytes()); got != hashSector0001 {
		t.Error("the sector changed")
	}
}

func TestSetIdleRefuses(t *testing.T) {
	for _, bad := range []uint16{0, 1, 30, 59, 61, 90, 180, 240, 601, 900, 3600, 0xffff} {
		for _, set := range []Idle{{bad, 240}, {60, bad}, {bad, bad}, {120, bad}, {bad, 300}} {
			if set == (Idle{60, 240}) {
				continue // as read
			}
			p := measured(t)
			err := p.SetIdle(set)
			if bad == 240 && set.DimAfter != 240 {
				// 240 is what the sector holds as the second time.
				if err != nil {
					t.Errorf("%+v: %v", set, err)
				}
				continue
			}
			if !errors.Is(err, ErrIdle) {
				t.Errorf("%+v: %v, want ErrIdle", set, err)
			}
			if got := sum(p.Bytes()); got != hashSector0001 {
				t.Errorf("%+v: refused, and the sector changed", set)
			}
		}
	}
}

// A time outside the four that the sector holds stays; once changed, it is
// not taken back.
func TestSetIdleFromATimeOutsideTheList(t *testing.T) {
	p := measured(t)
	if err := p.SetIdle(Idle{120, 240}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetIdle(Idle{120, 600}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetIdle(Idle{120, 240}); !errors.Is(err, ErrIdle) {
		t.Errorf("back to 240: %v, want ErrIdle", err)
	}
	if got := p.Idle(); got != (Idle{120, 600}) {
		t.Errorf("Idle() = %+v", got)
	}
}

func TestIdleTimesAreTheFourTried(t *testing.T) {
	if !slices.Equal(IdleTimes, []uint16{60, 120, 300, 600}) {
		t.Errorf("IdleTimes = %v, want 60, 120, 300 and 600", IdleTimes)
	}
}
