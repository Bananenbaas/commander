// SPDX-License-Identifier: GPL-2.0-or-later

package proto

const (
	SelButtons byte = 0xB9
	SelTypes   byte = 0xB8
	SelNames   byte = 0xBA
)

func Sum16(b []byte) uint16 {
	var s uint16
	for _, v := range b {
		s += uint16(v)
	}
	return s
}

func Notifications(on bool) []byte {
	var v byte
	if on {
		v = 1
	}
	return []byte{0x0e, 0x05, v, 0x00, 0x00}
}

func SwitchProfile(p byte) []byte {
	return []byte{0x06, 0x04, p, 0x05}
}

func Select(profile, selector byte) []byte {
	return []byte{0x05, profile, selector, 0x00}
}

func FactoryReset() []byte {
	return []byte{0xa5, 0xf2, 0x00, 0x00}
}

func WidgetType(position, typ, value byte) []byte {
	f := []byte{0x35, 0x0c, 0x01, position, 0x01, 0x00, typ, 0x00, value, 0x00}
	s := Sum16(f)
	return append(f, byte(s), byte(s>>8))
}
