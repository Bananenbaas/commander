// SPDX-License-Identifier: GPL-2.0-or-later

package g703

import (
	"errors"
	"fmt"
)

// The LED entries of a profile sector: four of 11 bytes from byte 208,
// libratbag's leds[2] (the lighting in use) and alt_leds[2] (the set shown
// while the mouse rests). Entry i belongs to zone index i of feature 8071,
// which our G703 reports as location 0001 (primary, the scroll wheel) and
// 0002 (the logo): entry 0 is the scroll wheel, entry 1 the logo, and
// entries 2 and 3 are theirs while resting. Each is a mode byte and that
// mode's fields, big endian (libratbag, struct hidpp20_internal_led in
// src/hidpp20.c, MIT licence). Measured on our G703 on 2026-12-02.
const (
	LEDSize  = 11
	LEDZones = 2 // logo and scroll wheel
	offLEDs  = 208
	ledCount = 4
)

// The zones in the order the page and the calls give them: the logo, then
// the scroll wheel.
const (
	ZoneLogo = iota
	ZoneWheel
)

// The LED entries of the zones in use; the entry plus LEDZones is the
// zone's entry while the mouse rests.
const (
	EntryWheel = 0
	EntryLogo  = 1
)

// zoneEntry is the LED entry of each zone.
var zoneEntry = [LEDZones]int{ZoneLogo: EntryLogo, ZoneWheel: EntryWheel}

// The modes of an LED entry (libratbag: HIDPP20_LED_OFF, _ON, _CYCLE and
// _BREATHING).
const (
	LEDOff       = 0x00
	LEDFixed     = 0x01
	LEDCycle     = 0x03
	LEDBreathing = 0x0a
)

// The places of the fields in an entry, after the mode byte at 0.
const (
	ledColour    = 1 // R, G, B of a fixed colour and of a breathing
	ledPeriod    = 6 // the period of a colour cycle in ms, two bytes
	ledIntensity = 8 // the intensity of a colour cycle, 1 to 100

	ledBreathPeriod    = 4 // the period of a breathing in ms, two bytes
	ledBreathWaveform  = 6 // the waveform of a breathing
	ledBreathIntensity = 7 // the intensity of a breathing, 1 to 100
)

// ErrLED is an LED entry the mouse cannot hold, or a mode the package does
// not know that is not the entry's own.
var ErrLED = errors.New("g703: the mouse cannot hold that lighting")

// LED is one LED entry. Off, Fixed, Cycle and Breathing are known; any
// other mode is kept as read.
type LED struct {
	Mode      byte
	R, G, B   byte   // Fixed and Breathing
	PeriodMs  uint16 // Cycle and Breathing
	Intensity byte   // Cycle and Breathing: 1 to 100; 0 reads as 100 (libratbag)
	Waveform  byte   // Breathing: 00 is libratbag's default

	raw  [LEDSize]byte // as read
	read bool          // raw holds the entry as read
}

// ParseLED reads an LED entry.
func ParseLED(raw [LEDSize]byte) LED {
	l := LED{Mode: raw[0], raw: raw, read: true}
	switch l.Mode {
	case LEDFixed:
		l.R, l.G, l.B = raw[ledColour], raw[ledColour+1], raw[ledColour+2]
	case LEDCycle:
		l.PeriodMs = uint16(raw[ledPeriod])<<8 | uint16(raw[ledPeriod+1])
		l.Intensity = raw[ledIntensity]
	case LEDBreathing:
		l.R, l.G, l.B = raw[ledColour], raw[ledColour+1], raw[ledColour+2]
		l.PeriodMs = uint16(raw[ledBreathPeriod])<<8 | uint16(raw[ledBreathPeriod+1])
		l.Waveform = raw[ledBreathWaveform]
		l.Intensity = raw[ledBreathIntensity]
	}
	return l
}

// Known reports whether the mode is one the package writes.
func (l LED) Known() bool {
	return l.Mode == LEDOff || l.Mode == LEDFixed || l.Mode == LEDCycle || l.Mode == LEDBreathing
}

// Same reports whether l and m light the same: the fields of their mode,
// or for a mode the package does not know, the bytes as read.
func (l LED) Same(m LED) bool {
	if l.Mode != m.Mode {
		return false
	}
	switch l.Mode {
	case LEDOff:
		return true
	case LEDFixed:
		return l.R == m.R && l.G == m.G && l.B == m.B
	case LEDCycle:
		return l.PeriodMs == m.PeriodMs && l.Intensity == m.Intensity
	case LEDBreathing:
		return l.R == m.R && l.G == m.G && l.B == m.B && l.PeriodMs == m.PeriodMs &&
			l.Intensity == m.Intensity && l.Waveform == m.Waveform
	}
	return l.read && m.read && l.raw == m.raw
}

// Bytes returns the entry. An entry as read, unchanged, keeps its bytes;
// otherwise the bytes a mode does not use are 00, as libratbag writes them.
// A mode the package does not know has only the bytes it was read with.
func (l LED) Bytes() ([LEDSize]byte, error) {
	if l.read && l.Same(ParseLED(l.raw)) {
		return l.raw, nil
	}
	var out [LEDSize]byte
	out[0] = l.Mode
	switch l.Mode {
	case LEDOff:
	case LEDFixed:
		out[ledColour], out[ledColour+1], out[ledColour+2] = l.R, l.G, l.B
	case LEDCycle:
		if l.PeriodMs == 0 {
			return out, fmt.Errorf("%w: a colour cycle of 0 ms", ErrLED)
		}
		if l.Intensity == 0 || l.Intensity > 100 {
			return out, fmt.Errorf("%w: an intensity of %d", ErrLED, l.Intensity)
		}
		out[ledPeriod], out[ledPeriod+1] = byte(l.PeriodMs>>8), byte(l.PeriodMs)
		out[ledIntensity] = l.Intensity
	case LEDBreathing:
		// Written and seen working on our G703 on 2026-12-02:
		// 0a 00 00 ff 0f a0 00 64 00 00 00, blue, 4000 ms, 100.
		if l.PeriodMs == 0 {
			return out, fmt.Errorf("%w: a breathing of 0 ms", ErrLED)
		}
		if l.Intensity == 0 || l.Intensity > 100 {
			return out, fmt.Errorf("%w: an intensity of %d", ErrLED, l.Intensity)
		}
		out[ledColour], out[ledColour+1], out[ledColour+2] = l.R, l.G, l.B
		out[ledBreathPeriod], out[ledBreathPeriod+1] = byte(l.PeriodMs>>8), byte(l.PeriodMs)
		out[ledBreathWaveform] = l.Waveform
		out[ledBreathIntensity] = l.Intensity
	default:
		return out, fmt.Errorf("%w: mode %02x", ErrLED, l.Mode)
	}
	return out, nil
}

// LED returns LED entry i, 0 to 3: the scroll wheel, the logo, and the
// two shown while the mouse rests.
func (p *Profile) LED(i int) LED {
	var raw [LEDSize]byte
	copy(raw[:], p.b[offLEDs+LEDSize*i:])
	return ParseLED(raw)
}

// Zone returns the lighting in use of zone z, ZoneLogo or ZoneWheel.
func (p *Profile) Zone(z int) LED {
	return p.LED(zoneEntry[z])
}

// StillZone returns the lighting of zone z while the mouse lies still:
// entry 3 for the logo, entry 2 for the scroll wheel.
func (p *Profile) StillZone(z int) LED {
	return p.LED(zoneEntry[z] + LEDZones)
}

// The kinds of lighting while the mouse lies still (entries 2 and 3), as
// decided on 2026-12-02 in docs/design/g703-lighting.md.
const (
	StillDimmed = iota // the lighting in use at a lower brightness
	StillOwn           // a lighting of its own
	StillOff           // both zones off
)

// StillBrightness is the brightness of Dimmed unless another is chosen:
// 50 %, which is what our G703 came with (a colour cycle at intensity 50
// under one at 100).
const StillBrightness = 50

// Still is the lighting while the mouse lies still.
type Still struct {
	Kind       int
	Brightness int // Dimmed: 1 to 100
	// Zones is the lighting of its own, by zone (ZoneLogo, ZoneWheel).
	// Profile.Still gives the entries as read whatever the kind.
	Zones [LEDZones]LED
}

// scale is v at brightness percent, rounded.
func scale(v, brightness int) int {
	return (v*brightness + 50) / 100
}

// intensityOf is an intensity as it lights: 0 is 100 (libratbag).
func intensityOf(i byte) byte {
	if i == 0 {
		return 100
	}
	return i
}

// Dim is l at a brightness of 1 to 100: a colour cycle and a breathing
// keep their effect and speed with the intensity scaled (at least 1), one
// colour is scaled in R, G and B. A zone that is off stays off, a mode not
// known stays as it is, and at 100 l is returned as it is.
func Dim(l LED, brightness int) LED {
	if brightness >= 100 {
		return l
	}
	intensity := byte(max(1, scale(int(intensityOf(l.Intensity)), brightness)))
	switch l.Mode {
	case LEDFixed:
		return LED{Mode: LEDFixed,
			R: byte(scale(int(l.R), brightness)),
			G: byte(scale(int(l.G), brightness)),
			B: byte(scale(int(l.B), brightness))}
	case LEDCycle:
		return LED{Mode: LEDCycle, PeriodMs: l.PeriodMs, Intensity: intensity}
	case LEDBreathing:
		return LED{Mode: LEDBreathing, R: l.R, G: l.G, B: l.B, PeriodMs: l.PeriodMs,
			Waveform: l.Waveform, Intensity: intensity}
	}
	return l
}

// Still reads the lighting while the mouse lies still. Entries 2 and 3
// that are both off are Off. Entries that are the lighting in use dimmed
// by one brightness are Dimmed with that brightness: 100 when they are
// copies, else 50 when it fits, else the middle of the brightnesses that
// fit (several can, as the bytes are rounded). Anything else is Own.
func (p *Profile) Still() Still {
	s := Still{Kind: StillOwn, Brightness: StillBrightness}
	for z := range LEDZones {
		s.Zones[z] = p.StillZone(z)
	}
	if s.Zones[ZoneLogo].Mode == LEDOff && s.Zones[ZoneWheel].Mode == LEDOff {
		s.Kind = StillOff
		return s
	}
	fits := func(b int) bool {
		for z := range LEDZones {
			if !Dim(p.Zone(z), b).Same(s.Zones[z]) {
				return false
			}
		}
		return true
	}
	lo, hi := 0, 0
	for b := 1; b <= 100; b++ {
		if fits(b) {
			if lo == 0 {
				lo = b
			}
			hi = b
		}
	}
	switch {
	case lo == 0:
		return s
	case hi == 100:
		s.Brightness = 100
	case fits(StillBrightness):
		s.Brightness = StillBrightness
	default:
		s.Brightness = (lo + hi) / 2
		if !fits(s.Brightness) {
			s.Brightness = lo
		}
	}
	s.Kind = StillDimmed
	return s
}

// SetLighting sets the lighting in use of the logo and the scroll wheel
// (entries 1 and 0) and the lighting while the mouse lies still (entries 3
// and 2): Dimmed is the lighting in use at the brightness, Own the zones
// given, Off both zones off. An entry that lights as the sector holds keeps
// its bytes, so a save that leaves the lighting and the setting as read
// keeps all four byte for byte. A mode the package does not know is taken
// only as read, from the entry it was read from (ErrLED); Dimmed keeps
// such a zone in use as it is.
func (p *Profile) SetLighting(logo, wheel LED, still Still) error {
	zones := [LEDZones]LED{ZoneLogo: logo, ZoneWheel: wheel}
	var want [ledCount]LED
	for z, l := range zones {
		if !l.Known() && !l.Same(p.Zone(z)) {
			return fmt.Errorf("%w: entry %d, mode %02x", ErrLED, zoneEntry[z], l.Mode)
		}
		want[zoneEntry[z]] = l
		var s LED
		switch still.Kind {
		case StillDimmed:
			if still.Brightness < 1 || still.Brightness > 100 {
				return fmt.Errorf("%w: dimmed to %d %%", ErrLED, still.Brightness)
			}
			s = Dim(l, still.Brightness)
		case StillOwn:
			s = still.Zones[z]
			if !s.Known() && !s.Same(p.StillZone(z)) {
				return fmt.Errorf("%w: entry %d, mode %02x", ErrLED, zoneEntry[z]+LEDZones, s.Mode)
			}
		case StillOff:
			s = LED{Mode: LEDOff}
		default:
			return fmt.Errorf("%w: lighting while still of kind %d", ErrLED, still.Kind)
		}
		want[zoneEntry[z]+LEDZones] = s
	}
	var raw [ledCount][LEDSize]byte
	for i, l := range want {
		held := p.LED(i)
		if l.Same(held) {
			raw[i] = held.raw
			continue
		}
		b, err := l.Bytes()
		if err != nil {
			return fmt.Errorf("entry %d: %w", i, err)
		}
		raw[i] = b
	}
	for i := range ledCount {
		copy(p.b[offLEDs+LEDSize*i:], raw[i][:])
	}
	return nil
}
