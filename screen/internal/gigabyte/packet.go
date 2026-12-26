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

const registers = 8

const fullBrightness byte = 0x5a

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

func timingsOf(effect byte) [MaxSpeed]timing {
	switch effect {
	case effectBreathing:
		return [MaxSpeed]timing{
			{rise: 1600, fall: 1600, hold: 200},
			{rise: 1200, fall: 1200, hold: 200},
			{rise: 800, fall: 800, hold: 200},
			{rise: 600, fall: 600, hold: 200},
			{rise: 400, fall: 400, hold: 200},
		}
	case effectCycle:
		return [MaxSpeed]timing{
			{rise: 2400, fall: 2200, colors: 7},
			{rise: 1100, fall: 900, colors: 7},
			{rise: 700, fall: 500, colors: 7},
			{rise: 500, fall: 300, colors: 7},
			{rise: 300, fall: 100, colors: 7},
		}
	}
	return [MaxSpeed]timing{}
}

func brightnessByte(percent int) byte {
	return byte((int(fullBrightness)*percent + MaxBrightness/2) / MaxBrightness)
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

func effectPacket(z Zone, effect byte, c Color, brightness, speed int) packet {
	p := packet{ReportID, cmdEffect + z.index}
	p[offZone] = 1 << z.index
	p[offEffect] = effect
	p[offBrightness] = brightnessByte(brightness)
	p[offColor], p[offColor+1], p[offColor+2] = c.B, c.G, c.R
	copy(p[offTiming:], timingsOf(effect)[speed-1].bytes())
	return p
}

func resetPackets() [registers + 1]packet {
	var out [registers + 1]packet
	for i := range registers {
		out[i] = packet{ReportID, cmdEffect + byte(i)}
	}
	out[registers] = packet{ReportID, cmdApply, 0xff}
	return out
}

func applyPacket(zones []Zone) packet {
	p := packet{ReportID, cmdApply}
	for _, z := range zones {
		p[offZone] |= 1 << z.index
	}
	return p
}
