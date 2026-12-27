// SPDX-License-Identifier: GPL-2.0-or-later

package proto

import (
	"errors"
	"fmt"
)

const (
	len29     = 584
	entries29 = 35
	entryBase = 7
	entrySize = 16
	labelOff  = 4
	labelSize = 12
	maxLabel  = labelSize - 1
	len25     = 164
	entries25 = 38
	typeBase  = 10
	typeSize  = 4
	keyApp    = 0x01
)

const (
	KindApp = 0x0b
	TypeApp = 0x05
)

const (
	Pages         = 3
	PagePositions = 12
	PageColumns   = 3
	typesPerPage  = PagePositions + 1
)

func checkPlace(page, position int) error {
	if page < 1 || page > Pages {
		return fmt.Errorf("page %d outside 1-%d", page, Pages)
	}
	if position < 0 || position >= PagePositions {
		return fmt.Errorf("position %d outside 0-%d", position, PagePositions-1)
	}
	return nil
}

func Entry29Index(page, position int) (int, error) {
	if err := checkPlace(page, position); err != nil {
		return 0, err
	}
	i := PagePositions*(page-1) + position
	if i >= entries29 {
		return 0, fmt.Errorf("page %d position %d has no button entry", page, position)
	}
	return i, nil
}

func TypeIndex(page, position int) (int, error) {
	if err := checkPlace(page, position); err != nil {
		return 0, err
	}
	return typesPerPage*(page-1) + position, nil
}

type Entry29 struct {
	Mod, Key, Kind, Slot byte
	Label                string
}

func AppEntry(slot byte, label string) Entry29 {
	return Entry29{Mod: 0x00, Key: keyApp, Kind: KindApp, Slot: slot, Label: label}
}

type Table29 struct{ b [len29]byte }

func checkSum(b []byte, id, hdr byte, what string) error {
	n := len(b) - 2
	if b[0] != id {
		return fmt.Errorf("%s: report id 0x%02x, want 0x%02x", what, b[0], id)
	}
	if b[1] != hdr {
		return fmt.Errorf("%s: size byte 0x%02x, want 0x%02x", what, b[1], hdr)
	}
	s := Sum16(b[:n])
	if b[n] != byte(s) || b[n+1] != byte(s>>8) {
		return fmt.Errorf("%s: bad checksum", what)
	}
	return nil
}

func fillSum(b []byte) {
	n := len(b) - 2
	s := Sum16(b[:n])
	b[n], b[n+1] = byte(s), byte(s>>8)
}

func ParseTable29(b []byte) (*Table29, error) {
	if len(b) != len29 {
		return nil, fmt.Errorf("table 0x29: %d bytes, want %d", len(b), len29)
	}
	if err := checkSum(b, 0x29, 0x48, "table 0x29"); err != nil {
		return nil, err
	}
	if b[2] != 0x02 {
		return nil, fmt.Errorf("table 0x29: third byte 0x%02x, want 0x02", b[2])
	}
	t := &Table29{}
	copy(t.b[:], b)
	return t, nil
}

func (t *Table29) Profile() byte { return t.b[3] }

func (t *Table29) Entry(pos int) Entry29 {
	if pos < 0 || pos >= entries29 {
		return Entry29{}
	}
	o := entryBase + entrySize*pos
	lab := t.b[o+labelOff : o+labelOff+labelSize]
	n := 0
	for n < len(lab) && lab[n] != 0 {
		n++
	}
	return Entry29{t.b[o], t.b[o+1], t.b[o+2], t.b[o+3], string(lab[:n])}
}

func (t *Table29) SetEntry(pos int, e Entry29) error {
	if pos < 0 || pos >= entries29 {
		return fmt.Errorf("table 0x29: position %d outside 0-%d", pos, entries29-1)
	}
	if len(e.Label) > maxLabel {
		return fmt.Errorf("table 0x29: label %q longer than %d bytes", e.Label, maxLabel)
	}
	for i := 0; i < len(e.Label); i++ {
		if c := e.Label[i]; c < 0x20 || c > 0x7e {
			return fmt.Errorf("table 0x29: label %q has a byte outside printable ASCII", e.Label)
		}
	}
	o := entryBase + entrySize*pos
	t.b[o], t.b[o+1], t.b[o+2], t.b[o+3] = e.Mod, e.Key, e.Kind, e.Slot
	lab := t.b[o+labelOff : o+labelOff+labelSize]
	clear(lab)
	copy(lab, e.Label)
	return nil
}

func (t *Table29) Bytes() []byte {
	out := append([]byte(nil), t.b[:]...)
	fillSum(out)
	return out
}

type TypeEntry struct{ Type, Value byte }

var AppType = TypeEntry{TypeApp, 0x06}

type Table25 struct{ b [len25]byte }

func ParseTable25(b []byte) (*Table25, error) {
	if len(b) != len25 {
		return nil, fmt.Errorf("table 0x25: %d bytes, want %d", len(b), len25)
	}
	if err := checkSum(b, 0x25, 0xa4, "table 0x25"); err != nil {
		return nil, err
	}
	t := &Table25{}
	copy(t.b[:], b)
	return t, nil
}

func (t *Table25) Profile() byte { return t.b[2] }

func (t *Table25) Type(pos int) TypeEntry {
	if pos < 0 || pos >= entries25 {
		return TypeEntry{}
	}
	o := typeBase + typeSize*pos
	return TypeEntry{t.b[o], t.b[o+2]}
}

func (t *Table25) SetType(pos int, te TypeEntry) error {
	if pos < 0 || pos >= entries25 {
		return errors.New("table 0x25: position outside 0-37")
	}
	o := typeBase + typeSize*pos
	t.b[o], t.b[o+1], t.b[o+2], t.b[o+3] = te.Type, 0, te.Value, 0
	return nil
}

func (t *Table25) Bytes() []byte {
	out := append([]byte(nil), t.b[:]...)
	fillSum(out)
	return out
}
