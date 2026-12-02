// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/g703"
)

// The G703's lighting as the window sees it: per zone, the logo and the
// scroll wheel, an effect with a colour, a speed and a brightness.

// The effects of a zone in the calls. A mode the mouse holds that
// Commander does not know is "other" and is kept as read.
const (
	effectOff       = "off"
	effectColor     = "color"
	effectCycle     = "cycle"
	effectBreathing = "breathing"
	effectOther     = "other"
)

// The speeds the window offers, in whole seconds: a colour cycle 1 to 20,
// a breathing 1 to 10.
const (
	cycleMinMs  = 1000
	cycleMaxMs  = 20000
	breathMinMs = 1000
	breathMaxMs = 10000
)

// What a zone shows for the fields its effect does not use, so the window
// has a value when the effect changes.
const (
	zoneColor      = "#FFFFFF"
	zonePeriodMs   = 8000
	zoneBrightness = 100
)

// zoneOut is a zone as the window sees it. One colour has no brightness
// of its own in the mouse: its brightness scales the colour, and a colour
// read is shown at full strength with the brightness that gives it. A
// colour cycle and a breathing have an intensity, which is the brightness.
type zoneOut struct {
	Effect     string `json:"effect"`
	Color      string `json:"color"`      // "#RRGGBB"
	PeriodMs   int    `json:"periodMs"`   // one colour cycle or one breath
	Brightness int    `json:"brightness"` // 1 to 100
}

// zoneIn is a zone from the window.
type zoneIn zoneOut

func colorText(r, g, b byte) string {
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

// parseColor reads "#RRGGBB".
func parseColor(s string) (r, g, b byte, ok bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return byte(v >> 16), byte(v >> 8), byte(v), true
}

// ledOut is an LED entry as the window sees it.
func ledOut(l g703.LED) zoneOut {
	z := zoneOut{Effect: effectOther, Color: zoneColor, PeriodMs: zonePeriodMs, Brightness: zoneBrightness}
	switch l.Mode {
	case g703.LEDOff:
		z.Effect = effectOff
	case g703.LEDFixed:
		z.Effect = effectColor
		m := max(l.R, l.G, l.B)
		if m == 0 {
			z.Color = colorText(0, 0, 0)
			break
		}
		full := func(c byte) byte {
			return byte((int(c)*255 + int(m)/2) / int(m))
		}
		z.Color = colorText(full(l.R), full(l.G), full(l.B))
		z.Brightness = max(1, (int(m)*100+127)/255)
	case g703.LEDCycle:
		z.Effect = effectCycle
		z.PeriodMs = int(l.PeriodMs)
		z.Brightness = intensityOut(l.Intensity)
	case g703.LEDBreathing:
		z.Effect = effectBreathing
		z.Color = colorText(l.R, l.G, l.B)
		z.PeriodMs = int(l.PeriodMs)
		z.Brightness = intensityOut(l.Intensity)
	}
	return z
}

// intensityOut is an intensity as a brightness: 0 is full strength
// (libratbag), and above 100 is shown as 100.
func intensityOut(i byte) int {
	if i == 0 || i > 100 {
		return 100
	}
	return int(i)
}

// same reports whether the window's zone lights as held does: the fields
// of its effect.
func (z zoneIn) same(held zoneOut) bool {
	if z.Effect != held.Effect {
		return false
	}
	switch z.Effect {
	case effectColor:
		return strings.EqualFold(z.Color, held.Color) && z.Brightness == held.Brightness
	case effectCycle:
		return z.PeriodMs == held.PeriodMs && z.Brightness == held.Brightness
	case effectBreathing:
		return strings.EqualFold(z.Color, held.Color) && z.PeriodMs == held.PeriodMs && z.Brightness == held.Brightness
	}
	return true
}

// led turns the window's zone into an LED entry. held is the entry the
// zone holds in base: a zone the window leaves as it is keeps it byte for
// byte, "other" included, and so does a breathing's waveform. A changed
// colour cycle takes a speed of whole seconds from 1 to 20, a changed
// breathing 1 to 10, or the speed held in that effect; the brightness is
// 1 to 100 and is written as it is, also 100. A changed breathing has
// waveform 00, libratbag's default.
func (z zoneIn) led(held g703.LED) (g703.LED, error) {
	if z.same(ledOut(held)) {
		return held, nil
	}
	if z.Effect != effectOff && z.Effect != effectOther && (z.Brightness < 1 || z.Brightness > 100) {
		return g703.LED{}, fmt.Errorf("%w: a brightness of %d", errValue, z.Brightness)
	}
	switch z.Effect {
	case effectOff:
		return g703.LED{Mode: g703.LEDOff}, nil
	case effectColor:
		r, g, b, ok := parseColor(z.Color)
		if !ok {
			return g703.LED{}, fmt.Errorf("%w: the colour %q", errValue, z.Color)
		}
		scale := func(c byte) byte {
			return byte((int(c)*z.Brightness + 50) / 100)
		}
		return g703.LED{Mode: g703.LEDFixed, R: scale(r), G: scale(g), B: scale(b)}, nil
	case effectCycle:
		keep := held.Mode == g703.LEDCycle && z.PeriodMs == int(held.PeriodMs)
		if !keep && (z.PeriodMs < cycleMinMs || z.PeriodMs > cycleMaxMs || z.PeriodMs%1000 != 0) {
			return g703.LED{}, fmt.Errorf("%w: a colour cycle of %d ms", errValue, z.PeriodMs)
		}
		return g703.LED{Mode: g703.LEDCycle, PeriodMs: uint16(z.PeriodMs), Intensity: byte(z.Brightness)}, nil
	case effectBreathing:
		r, g, b, ok := parseColor(z.Color)
		if !ok {
			return g703.LED{}, fmt.Errorf("%w: the colour %q", errValue, z.Color)
		}
		keep := held.Mode == g703.LEDBreathing && z.PeriodMs == int(held.PeriodMs)
		if !keep && (z.PeriodMs < breathMinMs || z.PeriodMs > breathMaxMs || z.PeriodMs%1000 != 0) {
			return g703.LED{}, fmt.Errorf("%w: a breathing of %d ms", errValue, z.PeriodMs)
		}
		return g703.LED{Mode: g703.LEDBreathing, R: r, G: g, B: b, PeriodMs: uint16(z.PeriodMs), Intensity: byte(z.Brightness)}, nil
	}
	return g703.LED{}, fmt.Errorf("%w: lighting of kind %q", errValue, z.Effect)
}

// lightingOut is the logo and the scroll wheel of a profile.
func lightingOut(p *g703.Profile) []zoneOut {
	out := make([]zoneOut, g703.LEDZones)
	for i := range out {
		out[i] = ledOut(p.Zone(i))
	}
	return out
}

// lighting turns the window's zones into the edit's lighting; none keeps
// the lighting as read. held is the profile in base, nil when it cannot be
// read.
func lighting(zones []zoneIn, held *g703.Profile) (*[g703.LEDZones]g703.LED, error) {
	if zones == nil {
		return nil, nil
	}
	if len(zones) != g703.LEDZones {
		return nil, fmt.Errorf("%w: %d lighting zones", errValue, len(zones))
	}
	var out [g703.LEDZones]g703.LED
	for i, z := range zones {
		var h g703.LED
		if held != nil {
			h = held.Zone(i)
		}
		l, err := z.led(h)
		if err != nil {
			return nil, fmt.Errorf("lighting zone %d: %w", i, err)
		}
		out[i] = l
	}
	return &out, nil
}
