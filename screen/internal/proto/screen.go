// SPDX-License-Identifier: GPL-2.0-or-later

package proto

import "fmt"

const (
	// Len0d is the length of report 0x0d as GetFeature returns it and as it
	// is written: the report id, 0x14 and 18 bytes.
	Len0d = 20

	screenMinutes = 2 // the byte that holds the timeout

	// MinScreenOff and MaxScreenOff are the screen timeouts Swarm II
	// offers, in minutes.
	MinScreenOff = 1
	MaxScreenOff = 30
)

// Table0d is report 0x0d, the KB7's screen settings: `0d 14`, the screen
// timeout in minutes in byte 2, and bytes whose meaning is not known, kept
// as read. It has no checksum: the frames seen end in zero bytes and their
// sums match nothing.
type Table0d struct{ b [Len0d]byte }

// ParseTable0d parses report 0x0d as GetFeature returns it, report ID first.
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

// Minutes is the screen timeout in minutes, as the report holds it.
func (t *Table0d) Minutes() int { return int(t.b[screenMinutes]) }

// WithMinutes returns a copy with the screen timeout set to m minutes and
// every other byte as read. It refuses a value outside 1 to 30.
func (t *Table0d) WithMinutes(m int) (*Table0d, error) {
	if m < MinScreenOff || m > MaxScreenOff {
		return nil, fmt.Errorf("report 0x0d: %d minutes is not from %d to %d", m, MinScreenOff, MaxScreenOff)
	}
	c := *t
	c.b[screenMinutes] = byte(m)
	return &c, nil
}

// Bytes returns the 20-byte report to write.
func (t *Table0d) Bytes() []byte {
	out := make([]byte, Len0d)
	copy(out, t.b[:])
	return out
}
