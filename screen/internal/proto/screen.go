// SPDX-License-Identifier: GPL-2.0-or-later

package proto

import "fmt"

const (
	Len0d = 20

	screenMinutes = 2

	MinScreenOff = 1
	MaxScreenOff = 30
)

type Table0d struct{ b [Len0d]byte }

func ParseTable0d(b []byte) (*Table0d, error) {
	if len(b) != Len0d {
		return nil, fmt.Errorf("report 0x0d: %d bytes, want %d", len(b), Len0d)
	}
	if b[0] != 0x0d || b[1] != 0x14 {
		return nil, fmt.Errorf("report 0x0d: starts %02x %02x, want 0d 14", b[0], b[1])
	}
	t := new(Table0d)
	copy(t.b[:], b)
	return t, nil
}

func (t *Table0d) Minutes() int { return int(t.b[screenMinutes]) }

func (t *Table0d) WithMinutes(m int) (*Table0d, error) {
	if m < MinScreenOff || m > MaxScreenOff {
		return nil, fmt.Errorf("report 0x0d: %d minutes is not from %d to %d", m, MinScreenOff, MaxScreenOff)
	}
	c := *t
	c.b[screenMinutes] = byte(m)
	return &c, nil
}

func (t *Table0d) Bytes() []byte {
	out := make([]byte, Len0d)
	copy(out, t.b[:])
	return out
}
