// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/g703"
)

func TestLEDOut(t *testing.T) {
	for name, c := range map[string]struct {
		l    g703.LED
		want zoneOut
	}{
		"off":            {g703.LED{Mode: g703.LEDOff}, zoneOut{"off", "#FFFFFF", 8000, 100}},
		"red":            {g703.LED{Mode: g703.LEDFixed, R: 0xff}, zoneOut{"color", "#FF0000", 8000, 100}},
		"red at 80 %":    {g703.LED{Mode: g703.LEDFixed, R: 0xcc}, zoneOut{"color", "#FF0000", 8000, 80}},
		"orange at 50 %": {g703.LED{Mode: g703.LEDFixed, R: 0x80, G: 0x40}, zoneOut{"color", "#FF8000", 8000, 50}},
		"black":          {g703.LED{Mode: g703.LEDFixed}, zoneOut{"color", "#000000", 8000, 100}},
		"a cycle":        {g703.LED{Mode: g703.LEDCycle, PeriodMs: 8000, Intensity: 50}, zoneOut{"cycle", "#FFFFFF", 8000, 50}},
		"intensity 0":    {g703.LED{Mode: g703.LEDCycle, PeriodMs: 500}, zoneOut{"cycle", "#FFFFFF", 500, 100}},
		"intensity 200":  {g703.LED{Mode: g703.LEDCycle, PeriodMs: 8000, Intensity: 200}, zoneOut{"cycle", "#FFFFFF", 8000, 100}},
		"breathing":      {g703.LED{Mode: g703.LEDBreathing}, zoneOut{"other", "#FFFFFF", 8000, 100}},
	} {
		if got := ledOut(c.l); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestZoneInLED(t *testing.T) {
	cycle := g703.ParseLED([g703.LEDSize]byte{0x03, 0, 0, 0, 0, 0, 0x01, 0xf4, 0x00}) // 500 ms, intensity 0
	for name, c := range map[string]struct {
		z    zoneIn
		want g703.LED
	}{
		"off":                 {zoneIn{Effect: "off"}, g703.LED{Mode: g703.LEDOff}},
		"red at 80 %":         {zoneIn{"color", "#ff0000", 0, 80}, g703.LED{Mode: g703.LEDFixed, R: 0xcc}},
		"white at 1 %":        {zoneIn{"color", "#FFFFFF", 0, 1}, g703.LED{Mode: g703.LEDFixed, R: 3, G: 3, B: 3}},
		"20 s at 100 %":       {zoneIn{"cycle", "", 20000, 100}, g703.LED{Mode: g703.LEDCycle, PeriodMs: 20000, Intensity: 100}},
		"the speed held kept": {zoneIn{"cycle", "", 500, 40}, g703.LED{Mode: g703.LEDCycle, PeriodMs: 500, Intensity: 40}},
	} {
		got, err := c.z.led(cycle)
		if err != nil || !got.Same(c.want) {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, c.want)
		}
	}
	// Unchanged: the entry as read, intensity 0 included.
	got, err := zoneIn{"cycle", "#123456", 500, 100}.led(cycle)
	if b, _ := got.Bytes(); err != nil || b[8] != 0 {
		t.Errorf("unchanged: % x, %v", b, err)
	}
	breathing := g703.ParseLED([g703.LEDSize]byte{0x0a, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10})
	if got, err := (zoneIn{Effect: "other"}).led(breathing); err != nil || !got.Same(breathing) {
		t.Errorf("other kept: %+v, %v", got, err)
	}
	for name, z := range map[string]zoneIn{
		"other over a cycle":   {Effect: "other"},
		"breathing":            {"breathing", "#FF0000", 4000, 100},
		"brightness 0":         {"color", "#FF0000", 0, 0},
		"brightness 101":       {"cycle", "", 8000, 101},
		"a bad colour":         {"color", "red", 0, 50},
		"a cycle of 1.5 s":     {"cycle", "", 1500, 100},
		"a cycle of 21 s":      {"cycle", "", 21000, 100},
		"a cycle of 0 s":       {"cycle", "", 0, 100},
		"an effect not known":  {"wave", "", 8000, 100},
		"a colour without one": {"color", "", 0, 100},
	} {
		if _, err := z.led(cycle); !errors.Is(err, errValue) {
			t.Errorf("%s: %v, want errValue", name, err)
		}
	}
}

// lightingZones sets the lighting of a profile of the window.
func lightingZones(p map[string]any, logo, wheel map[string]any) {
	p["lighting"] = []any{logo, wheel}
}

func TestSaveMouseLighting(t *testing.T) {
	s, fm, _ := mouseService(t)
	before := bytes.Clone(fm.Sectors[1])
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	lightingZones(p,
		map[string]any{"effect": "color", "color": "#FF0000", "periodMs": 8000, "brightness": 100},
		map[string]any{"effect": "cycle", "color": "#FFFFFF", "periodMs": 3000, "brightness": 60})
	m := call(t, s, "saveMouse", saveMouseArgs(t, p))
	if m["ok"] != true || m["written"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	after := fm.Sectors[1]
	for i := range before {
		if before[i] != after[i] && (i < 208 || i > 251) && i != 253 && i != 254 {
			t.Errorf("byte %d changed", i)
		}
	}
	// The window gives the logo first; the scroll wheel is entry 0, the
	// logo entry 1.
	red := []byte{0x01, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	cycle := []byte{0x03, 0, 0, 0, 0, 0, 0x0b, 0xb8, 0x3c, 0, 0}
	want := bytes.Join([][]byte{cycle, red, cycle, red}, nil)
	if !bytes.Equal(after[208:252], want) {
		t.Errorf("LED entries % x, want % x", after[208:252], want)
	}
	got := profileOf(t, m["mouse"].(map[string]any))["lighting"].([]any)
	if z := got[0].(map[string]any); z["effect"] != "color" || z["color"] != "#FF0000" {
		t.Errorf("logo after the save: %v", z)
	}
	if z := got[1].(map[string]any); z["effect"] != "cycle" || z["periodMs"] != float64(3000) || z["brightness"] != float64(60) {
		t.Errorf("scroll wheel after the save: %v", z)
	}
}

func TestSaveMouseWithoutLightingKeepsIt(t *testing.T) {
	s, fm, _ := mouseService(t)
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	delete(p, "lighting")
	setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	if !bytes.Equal(fm.Sectors[1][208:252], testdataFile(t, "sector-0001.bin")[208:252]) {
		t.Error("the LED entries changed")
	}
}

func TestSaveMouseRefusesLighting(t *testing.T) {
	for name, zones := range map[string][]any{
		"one zone":     {map[string]any{"effect": "off"}},
		"breathing":    {map[string]any{"effect": "breathing", "color": "#FF0000", "periodMs": 4000, "brightness": 100}, map[string]any{"effect": "off"}},
		"a cycle of 0": {map[string]any{"effect": "cycle", "periodMs": 0, "brightness": 100}, map[string]any{"effect": "off"}},
	} {
		s, fm, _ := mouseService(t)
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		p["lighting"] = zones
		m := call(t, s, "saveMouse", saveMouseArgs(t, p))
		if m["ok"] != false || m["refused"] != "value" {
			t.Errorf("%s: saveMouse answered %v", name, m)
		}
		if len(fm.Writes()) != 0 {
			t.Errorf("%s: %d write requests", name, len(fm.Writes()))
		}
	}
}
