// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import "fmt"

type Effect string

const (
	EffectColor     Effect = "color"
	EffectCycle     Effect = "cycle"
	EffectBreathing Effect = "breathing"
	EffectOff       Effect = "off"
)

func Effects() []Effect {
	return []Effect{EffectColor, EffectCycle, EffectBreathing, EffectOff}
}

const (
	MaxBrightness     = 100
	MaxSpeed          = 5
	DefaultSpeed      = 3
	DefaultBrightness = MaxBrightness
)

type Look struct {
	Effect     Effect
	Color      Color
	Brightness int
	Speed      int
}

type ZoneLook struct {
	Zone Zone
	Look Look
}

type Adjust struct {
	Brightness bool
	Speed      bool
}

func Adjusts(e Effect) Adjust {
	switch e {
	case EffectColor, EffectBreathing:
		return Adjust{Brightness: true}
	}
	return Adjust{}
}

func (l Look) packetFor(z Zone) (packet, error) {
	if l.Brightness < 1 || l.Brightness > MaxBrightness {
		return packet{}, fmt.Errorf("gigabyte: a brightness of %d", l.Brightness)
	}
	switch l.Effect {
	case EffectColor:
		return effectPacket(z, effectStatic, l.Color.at(l.Brightness)), nil
	case EffectBreathing:
		return effectPacket(z, effectBreathing, l.Color.at(l.Brightness)), nil
	case EffectCycle:
		return effectPacket(z, effectCycle, Color{}), nil
	case EffectOff:
		return effectPacket(z, effectStatic, Color{}), nil
	}
	return packet{}, fmt.Errorf("gigabyte: unknown effect %q", l.Effect)
}

func (c Color) at(brightness int) Color {
	scale := func(v byte) byte { return byte((int(v)*brightness + MaxBrightness/2) / MaxBrightness) }
	return Color{R: scale(c.R), G: scale(c.G), B: scale(c.B)}
}
