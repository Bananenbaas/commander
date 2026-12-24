// SPDX-License-Identifier: GPL-2.0-or-later

package g703

type Kind int

const (
	KindOther Kind = iota
	KindMouse
	KindKey
	KindDPI
	KindNone
)

// Source: union hidpp20_button_binding in src/hidpp20.h, libratbag (MIT)
// Source: modifiers in lib/logitech_receiver/special_keys.py, Solaar (GPL-2.0-or-later), for Alt and Win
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

const (
	typeButton   byte = 0x80
	subMouse     byte = 0x01
	subKey       byte = 0x02
	typeSpecial  byte = 0x90
	typeDisabled byte = 0xff
)

const modMask = ModCtrl | ModShift | ModAlt | ModWin

type Binding struct {
	Kind   Kind
	Button uint16
	Mods   byte
	Usage  byte
	DPI    byte
	Raw    [4]byte
}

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
