// SPDX-License-Identifier: GPL-2.0-or-later

package g703

// Kind is what a button binding does.
type Kind int

const (
	KindOther Kind = iota // a macro, another function: kept as it is
	KindMouse
	KindKey
	KindDPI
	KindNone
)

// Mouse button masks, modifier bits and DPI functions.
//
// The binding bytes follow libratbag (src/hidpp20.h, union
// hidpp20_button_binding): 80 01 <mask, big endian> a mouse button, 80 02
// <modifiers> <usage> a key of the keyboard page, 90 <function> 00 00 a
// special function, a first byte ff disabled. The first three were checked
// on the mouse. libratbag names only the modifier bits for Ctrl and Shift;
// Alt and Win come from Solaar (lib/logitech_receiver/special_keys.py,
// modifiers, GPL-2.0-or-later). Left and right modifiers share one bit.
const (
	MouseLeft    uint16 = 0x0001
	MouseRight   uint16 = 0x0002
	MouseMiddle  uint16 = 0x0004
	MouseBack    uint16 = 0x0008
	MouseForward uint16 = 0x0010

	ModCtrl  byte = 0x01
	ModShift byte = 0x02
	ModAlt   byte = 0x04
	ModWin   byte = 0x08

	DPINext     byte = 0x03
	DPIPrevious byte = 0x04
	DPICycle    byte = 0x05
)

// The first two bytes of the binding types.
const (
	typeButton   byte = 0x80
	subMouse     byte = 0x01
	subKey       byte = 0x02
	typeSpecial  byte = 0x90
	typeDisabled byte = 0xff
)

// modMask holds every modifier bit.
const modMask = ModCtrl | ModShift | ModAlt | ModWin

// Binding is what one button does.
type Binding struct {
	Kind   Kind
	Button uint16  // KindMouse: one of the five masks
	Mods   byte    // KindKey
	Usage  byte    // KindKey: the keyboard page usage
	DPI    byte    // KindDPI
	Raw    [4]byte // the bytes as read
}

// ParseBinding reads the four bytes of a binding. What it does not know
// is KindOther, with the bytes in Raw.
func ParseBinding(b [4]byte) Binding {
	out := Binding{Kind: KindOther, Raw: b}
	switch {
	case b[0] == typeDisabled:
		out.Kind = KindNone
	case b[0] == typeButton && b[1] == subMouse:
		m := uint16(b[2])<<8 | uint16(b[3])
		switch m {
		case MouseLeft, MouseRight, MouseMiddle, MouseBack, MouseForward:
			out.Kind, out.Button = KindMouse, m
		}
	case b[0] == typeButton && b[1] == subKey:
		if b[3] != 0 && b[2]&^modMask == 0 {
			out.Kind, out.Mods, out.Usage = KindKey, b[2], b[3]
		}
	case b[0] == typeSpecial && b[2] == 0 && b[3] == 0:
		switch b[1] {
		case DPINext, DPIPrevious, DPICycle:
			out.Kind, out.DPI = KindDPI, b[1]
		}
	}
	return out
}

// Bytes returns the four bytes of the binding. KindOther gives Raw.
func (b Binding) Bytes() [4]byte {
	switch b.Kind {
	case KindMouse:
		return [4]byte{typeButton, subMouse, byte(b.Button >> 8), byte(b.Button)}
	case KindKey:
		return [4]byte{typeButton, subKey, b.Mods, b.Usage}
	case KindDPI:
		return [4]byte{typeSpecial, b.DPI, 0x00, 0x00}
	case KindNone:
		return [4]byte{typeDisabled, typeDisabled, typeDisabled, typeDisabled}
	}
	return b.Raw
}

// Same reports whether b and o do the same, whatever Raw holds. Two
// KindOther bindings are the same when their bytes are.
func (b Binding) Same(o Binding) bool {
	if b.Kind != o.Kind {
		return false
	}
	switch b.Kind {
	case KindMouse:
		return b.Button == o.Button
	case KindKey:
		return b.Mods == o.Mods && b.Usage == o.Usage
	case KindDPI:
		return b.DPI == o.DPI
	case KindNone:
		return true
	case KindOther:
		return b.Raw == o.Raw
	}
	return false
}
