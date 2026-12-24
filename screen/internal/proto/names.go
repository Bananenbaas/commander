// SPDX-License-Identifier: GPL-2.0-or-later

package proto

import "fmt"

const (
	Len16 = 104

	nameSlots = 5
	nameSize  = 20
	nameBase  = 2

	MaxNameLen = nameSize - 1
)

type Table16 struct{ b [Len16]byte }

func ParseTable16(b []byte) (*Table16, error) {
	if len(b) != Len16 {
		return nil, fmt.Errorf("report 0x16: %d bytes, want %d", len(b), Len16)
	}
	if b[0] != 0x16 || b[1] != 0x68 {
		return nil, fmt.Errorf("report 0x16: starts %02x %02x, want 16 68", b[0], b[1])
	}
	s := Sum16(b[:Len16-2])
	if b[Len16-2] != byte(s) || b[Len16-1] != byte(s>>8) {
		return nil, fmt.Errorf("report 0x16: bad checksum")
	}
	t := new(Table16)
	copy(t.b[:], b)
	return t, nil
}

func (t *Table16) field(slot int) []byte {
	return t.b[nameBase+slot*nameSize : nameBase+(slot+1)*nameSize]
}

func (t *Table16) Name(slot int) string {
	if slot < 0 || slot >= nameSlots {
		return ""
	}
	f := t.field(slot)
	n := 0
	for n < len(f) && f[n] != 0 {
		n++
	}
	return string(f[:n])
}

func CheckName(name string) error {
	if len(name) < 1 || len(name) > MaxNameLen {
		return fmt.Errorf("a profile name is 1 to %d characters, got %d", MaxNameLen, len(name))
	}
	for i := 0; i < len(name); i++ {
		if c := name[i]; c < 0x20 || c > 0x7e {
			return fmt.Errorf("a profile name is printable ASCII, got byte 0x%02x", c)
		}
	}
	return nil
}

func (t *Table16) SetName(slot int, name string) error {
	if slot < 0 || slot >= nameSlots {
		return fmt.Errorf("report 0x16: slot %d is not from 0 to %d", slot, nameSlots-1)
	}
	if err := CheckName(name); err != nil {
		return err
	}
	f := t.field(slot)
	clear(f)
	copy(f, name)
	return nil
}

func (t *Table16) Bytes() []byte {
	out := make([]byte, Len16)
	copy(out, t.b[:])
	s := Sum16(out[:Len16-2])
	out[Len16-2], out[Len16-1] = byte(s), byte(s>>8)
	return out
}
