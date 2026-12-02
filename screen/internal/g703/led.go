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

// SetLighting sets the logo and the scroll wheel. When either lights
// otherwise than the sector holds, the scroll wheel is written to entry 0
// and the logo to entry 1, and both are copied into 2 and 3, so resting
// shows no other colours; lighting the sector already holds changes
// nothing. A mode the package does not know is taken only as read, from
// the entry it was read from (ErrLED).
func (p *Profile) SetLighting(logo, wheel LED) error {
	zones := [LEDZones]LED{ZoneLogo: logo, ZoneWheel: wheel}
	if zones[ZoneLogo].Same(p.Zone(ZoneLogo)) && zones[ZoneWheel].Same(p.Zone(ZoneWheel)) {
		return nil
	}
	var raw [LEDZones][LEDSize]byte
	for z, l := range zones {
		if !l.Known() && !l.Same(p.Zone(z)) {
			return fmt.Errorf("%w: entry %d, mode %02x", ErrLED, zoneEntry[z], l.Mode)
		}
		b, err := l.Bytes()
		if err != nil {
			return fmt.Errorf("entry %d: %w", zoneEntry[z], err)
		}
		raw[zoneEntry[z]] = b
	}
	for i := range ledCount {
		copy(p.b[offLEDs+LEDSize*i:], raw[i%LEDZones][:])
	}
	return nil
}
