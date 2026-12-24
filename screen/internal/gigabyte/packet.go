// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import "encoding/binary"

const (
	cmdEffect  byte = 0x20
	cmdApply   byte = 0x28
	cmdHeaders byte = 0x32
	cmdInfo    byte = 0x60
)

const (
	effectStatic    byte = 1
	effectBreathing byte = 2
	effectCycle     byte = 4
)

const brightness byte = 0x5a

const (
	offZone       = 2
	offEffect     = 11
	offBrightness = 12
	offColor      = 14
	offTiming     = 22
)

type packet [PacketLen]byte

type timing struct {
	rise, fall, hold uint16
	colors           byte
}

func timingOf(effect byte) timing {
	switch effect {
	case effectBreathing:
		return timing{rise: 800, fall: 800, hold: 200}
	case effectCycle:
		return timing{rise: 700, fall: 500, colors: 7}
	}
	return timing{}
}

func (t timing) bytes() []byte {
	b := make([]byte, PacketLen-offTiming)
	binary.LittleEndian.PutUint16(b[0:], t.rise)
	binary.LittleEndian.PutUint16(b[2:], t.fall)
	binary.LittleEndian.PutUint16(b[4:], t.hold)
	b[8] = t.colors
	return b
}

func infoPacket() packet {
	return packet{ReportID, cmdInfo}
}

func headersPacket() packet {
	return packet{ReportID, cmdHeaders}
}

func effectPacket(z Zone, effect byte, c Color) packet {
	p := packet{ReportID, cmdEffect + z.index}
	p[offZone] = 1 << z.index
	p[offEffect] = effect
	p[offBrightness] = brightness
	p[offColor], p[offColor+1], p[offColor+2] = c.B, c.G, c.R
	copy(p[offTiming:], timingOf(effect).bytes())
	return p
}

func applyPacket(zones []Zone) packet {
	p := packet{ReportID, cmdApply}
	for _, z := range zones {
		p[offZone] |= 1 << z.index
	}
	return p
}
