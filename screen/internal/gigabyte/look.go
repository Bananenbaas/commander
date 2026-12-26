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
	case EffectColor:
		return Adjust{Brightness: true}
	case EffectCycle, EffectBreathing:
		return Adjust{Brightness: true, Speed: true}
	}
	return Adjust{}
}

func (l ZoneLook) moves() bool {
	return l.Look.Effect == EffectCycle || l.Look.Effect == EffectBreathing
}

func (l Look) packetFor(z Zone) (packet, error) {
	if l.Brightness < 1 || l.Brightness > MaxBrightness {
		return packet{}, fmt.Errorf("gigabyte: a brightness of %d", l.Brightness)
	}
	if l.Speed < 1 || l.Speed > MaxSpeed {
		return packet{}, fmt.Errorf("gigabyte: a speed of %d", l.Speed)
	}
	switch l.Effect {
	case EffectColor:
		return effectPacket(z, effectStatic, l.Color, l.Brightness, l.Speed), nil
	case EffectBreathing:
		return effectPacket(z, effectBreathing, l.Color, l.Brightness, l.Speed), nil
	case EffectCycle:
		return effectPacket(z, effectCycle, Color{}, l.Brightness, l.Speed), nil
	case EffectOff:
		return effectPacket(z, effectStatic, Color{}, MaxBrightness, l.Speed), nil
	}
	return packet{}, fmt.Errorf("gigabyte: unknown effect %q", l.Effect)
}
