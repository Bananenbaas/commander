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
		"off":              {g703.LED{Mode: g703.LEDOff}, zoneOut{"off", "#FFFFFF", 8000, 100}},
		"red":              {g703.LED{Mode: g703.LEDFixed, R: 0xff}, zoneOut{"color", "#FF0000", 8000, 100}},
		"red at 80 %":      {g703.LED{Mode: g703.LEDFixed, R: 0xcc}, zoneOut{"color", "#FF0000", 8000, 80}},
		"orange at 50 %":   {g703.LED{Mode: g703.LEDFixed, R: 0x80, G: 0x40}, zoneOut{"color", "#FF8000", 8000, 50}},
		"black":            {g703.LED{Mode: g703.LEDFixed}, zoneOut{"color", "#000000", 8000, 100}},
		"a cycle":          {g703.LED{Mode: g703.LEDCycle, PeriodMs: 8000, Intensity: 50}, zoneOut{"cycle", "#FFFFFF", 8000, 50}},
		"intensity 0":      {g703.LED{Mode: g703.LEDCycle, PeriodMs: 500}, zoneOut{"cycle", "#FFFFFF", 500, 100}},
		"intensity 200":    {g703.LED{Mode: g703.LEDCycle, PeriodMs: 8000, Intensity: 200}, zoneOut{"cycle", "#FFFFFF", 8000, 100}},
		"breathing":        {g703.LED{Mode: g703.LEDBreathing, B: 0xff, PeriodMs: 4000, Intensity: 100}, zoneOut{"breathing", "#0000FF", 4000, 100}},
		"breathing at 0":   {g703.LED{Mode: g703.LEDBreathing, R: 0x80, PeriodMs: 500}, zoneOut{"breathing", "#800000", 500, 100}},
		"breathing at 30":  {g703.LED{Mode: g703.LEDBreathing, G: 0xff, PeriodMs: 10000, Intensity: 30, Waveform: 2}, zoneOut{"breathing", "#00FF00", 10000, 30}},
		"a mode not known": {g703.ParseLED([g703.LEDSize]byte{0x05, 1, 2, 3}), zoneOut{"other", "#FFFFFF", 8000, 100}},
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
		"breathing":           {zoneIn{"breathing", "#0000ff", 4000, 100}, g703.LED{Mode: g703.LEDBreathing, B: 0xff, PeriodMs: 4000, Intensity: 100}},
		"breathing at 1 %":    {zoneIn{"breathing", "#FF8000", 10000, 1}, g703.LED{Mode: g703.LEDBreathing, R: 0xff, G: 0x80, PeriodMs: 10000, Intensity: 1}},
		"breathing, 1 s":      {zoneIn{"breathing", "#FFFFFF", 1000, 50}, g703.LED{Mode: g703.LEDBreathing, R: 0xff, G: 0xff, B: 0xff, PeriodMs: 1000, Intensity: 50}},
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
	other := g703.ParseLED([g703.LEDSize]byte{0x05, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10})
	if got, err := (zoneIn{Effect: "other"}).led(other); err != nil || !got.Same(other) {
		t.Errorf("other kept: %+v, %v", got, err)
	}
	for name, z := range map[string]zoneIn{
		"other over a cycle":     {Effect: "other"},
		"brightness 0":           {"color", "#FF0000", 0, 0},
		"brightness 101":         {"cycle", "", 8000, 101},
		"a bad colour":           {"color", "red", 0, 50},
		"a cycle of 1.5 s":       {"cycle", "", 1500, 100},
		"a cycle of 21 s":        {"cycle", "", 21000, 100},
		"a cycle of 0 s":         {"cycle", "", 0, 100},
		"an effect not known":    {"wave", "", 8000, 100},
		"a colour without one":   {"color", "", 0, 100},
		"a breathing of 11 s":    {"breathing", "#FF0000", 11000, 100},
		"a breathing of 1.5 s":   {"breathing", "#FF0000", 1500, 100},
		"a breathing of 0 s":     {"breathing", "#FF0000", 0, 100},
		"the cycle's speed held": {"breathing", "#FF0000", 500, 100},
		"a breathing at 0":       {"breathing", "#FF0000", 4000, 0},
		"a breathing without":    {"breathing", "", 4000, 100},
	} {
		if _, err := z.led(cycle); !errors.Is(err, errValue) {
			t.Errorf("%s: %v, want errValue", name, err)
		}
	}
}

// A breathing the window leaves as it is keeps its bytes, its waveform
// included; a changed one has waveform 00. A breathing's speed held is
// kept, also outside 1 to 10 seconds.
func TestZoneInBreathing(t *testing.T) {
	raw := [g703.LEDSize]byte{0x0a, 0xff, 0x00, 0x00, 0x01, 0xf4, 0x02, 0x50, 0x00, 0x00, 0x00} // red, 500 ms, waveform 02, 80
	held := g703.ParseLED(raw)
	z := zoneIn(ledOut(held))
	got, err := z.led(held)
	if b, _ := got.Bytes(); err != nil || b != raw {
		t.Errorf("unchanged: % x, %v; want % x", b, err, raw)
	}
	z.Brightness = 60
	got, err = z.led(held)
	want := [g703.LEDSize]byte{0x0a, 0xff, 0x00, 0x00, 0x01, 0xf4, 0x00, 0x3c, 0x00, 0x00, 0x00}
	if b, _ := got.Bytes(); err != nil || b != want {
		t.Errorf("brightness changed: % x, %v; want % x", b, err, want)
	}
	z = zoneIn(ledOut(held))
	z.Color = "#00FF00"
	got, err = z.led(held)
	want = [g703.LEDSize]byte{0x0a, 0x00, 0xff, 0x00, 0x01, 0xf4, 0x00, 0x50, 0x00, 0x00, 0x00}
	if b, _ := got.Bytes(); err != nil || b != want {
		t.Errorf("colour changed: % x, %v; want % x", b, err, want)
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
	// logo entry 1. Without "still" the setting is kept as read, Dimmed
	// at 50 %: entries 2 and 3 are the two at half the brightness.
	red := []byte{0x01, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	cycle := []byte{0x03, 0, 0, 0, 0, 0, 0x0b, 0xb8, 0x3c, 0, 0}
	redHalf := []byte{0x01, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	cycleHalf := []byte{0x03, 0, 0, 0, 0, 0, 0x0b, 0xb8, 0x1e, 0, 0}
	want := bytes.Join([][]byte{cycle, red, cycleHalf, redHalf}, nil)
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

// A breathing from the window is written as the one seen working on our
// G703: blue, 4000 ms, waveform 00, intensity 100.
func TestSaveMouseBreathing(t *testing.T) {
	s, fm, _ := mouseService(t)
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	blue := map[string]any{"effect": "breathing", "color": "#0000FF", "periodMs": 4000, "brightness": 100}
	lightingZones(p, blue, blue)
	m := call(t, s, "saveMouse", saveMouseArgs(t, p))
	if m["ok"] != true || m["written"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	entry := []byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64, 0x00, 0x00, 0x00}
	half := []byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x32, 0x00, 0x00, 0x00}
	if want := bytes.Join([][]byte{entry, entry, half, half}, nil); !bytes.Equal(fm.Sectors[1][208:252], want) {
		t.Errorf("LED entries % x, want % x", fm.Sectors[1][208:252], want)
	}
	got := profileOf(t, m["mouse"].(map[string]any))["lighting"].([]any)
	for i, z := range got {
		if z := z.(map[string]any); z["effect"] != "breathing" || z["color"] != "#0000FF" || z["periodMs"] != float64(4000) || z["brightness"] != float64(100) {
			t.Errorf("zone %d after the save: %v", i, z)
		}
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
		"one zone":            {map[string]any{"effect": "off"}},
		"a breathing of 20 s": {map[string]any{"effect": "breathing", "color": "#FF0000", "periodMs": 20000, "brightness": 100}, map[string]any{"effect": "off"}},
		"a cycle of 0":        {map[string]any{"effect": "cycle", "periodMs": 0, "brightness": 100}, map[string]any{"effect": "off"}},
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

// still is the lighting while still of a mouse answer.
func still(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	s, ok := profileOf(t, m)["still"].(map[string]any)
	if !ok {
		t.Fatalf("no lighting while still in %v", m)
	}
	return s
}

// The lighting while still as the window gets it: the factory state is
// Dimmed at 50 %, copies are Dimmed at 100 %, both off is Off, anything
// else is a lighting of its own.
func TestMouseCallStill(t *testing.T) {
	red := []byte{0x01, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	blue := []byte{0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64, 0x00, 0x00, 0x00}
	off := make([]byte, 11)
	for name, c := range map[string]struct {
		still      []byte // entries 2 and 3
		kind       string
		brightness float64
		logo       string // the effect of the logo while still
	}{
		"factory":               {nil, "dimmed", 50, "cycle"},
		"copies":                {nil, "dimmed", 100, "cycle"},
		"off":                   {bytes.Join([][]byte{off, off}, nil), "off", 50, "off"},
		"a lighting of its own": {bytes.Join([][]byte{red, blue}, nil), "own", 50, "breathing"},
	} {
		s, fm, _ := mouseService(t)
		switch {
		case name == "copies":
			fm.Sectors[1] = sectorWith(fm.Sectors[1], 230, fm.Sectors[1][208:230]...)
		case c.still != nil:
			fm.Sectors[1] = sectorWith(fm.Sectors[1], 230, c.still...)
		}
		got := still(t, call(t, s, "mouse", `{"device":"g703"}`))
		zones := got["zones"].([]any)
		if got["kind"] != c.kind || got["brightness"] != c.brightness || len(zones) != 2 || zones[0].(map[string]any)["effect"] != c.logo {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSaveMouseStill(t *testing.T) {
	red := map[string]any{"effect": "color", "color": "#FF0000", "periodMs": 8000, "brightness": 100}
	offZone := map[string]any{"effect": "off", "color": "#FFFFFF", "periodMs": 8000, "brightness": 100}
	for name, c := range map[string]struct {
		still map[string]any
		want  []byte // entries 2 and 3
	}{
		"dimmed to 20 %": {map[string]any{"kind": "dimmed", "brightness": 20}, []byte{
			0x03, 0, 0, 0, 0, 0, 0x1f, 0x40, 0x14, 0, 0,
			0x03, 0, 0, 0, 0, 0, 0x1f, 0x40, 0x14, 0, 0,
		}},
		"off": {map[string]any{"kind": "off", "brightness": 50}, make([]byte, 22)},
		"own": {map[string]any{"kind": "own", "brightness": 50, "zones": []any{red, offZone}}, []byte{
			0x00, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0x01, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		}},
	} {
		s, fm, _ := mouseService(t)
		before := bytes.Clone(fm.Sectors[1])
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		p["still"] = c.still
		m := call(t, s, "saveMouse", saveMouseArgs(t, p))
		if m["ok"] != true || m["written"] != true {
			t.Fatalf("%s: saveMouse answered %v", name, m)
		}
		after := fm.Sectors[1]
		for i := range before {
			if before[i] != after[i] && (i < 230 || i > 251) && i != 253 && i != 254 {
				t.Errorf("%s: byte %d changed", name, i)
			}
		}
		if !bytes.Equal(after[230:252], c.want) {
			t.Errorf("%s: entries 2 and 3 % x, want % x", name, after[230:252], c.want)
		}
		if got := still(t, m["mouse"].(map[string]any)); got["kind"] != c.still["kind"] {
			t.Errorf("%s: after the save %v", name, got)
		}
	}
}

// The profile handed back as the window got it, the lighting while still
// included, writes nothing; changed in a button only, the four LED entries
// stay byte for byte.
func TestSaveMouseStillAsReadKeepsTheEntries(t *testing.T) {
	s, fm, _ := mouseService(t)
	p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true || m["written"] != false {
		t.Fatalf("saveMouse answered %v", m)
	}
	if len(fm.Writes()) != 0 {
		t.Fatalf("%d write requests", len(fm.Writes()))
	}
	setButton(p, 3, map[string]any{"kind": "key", "key": "ScrollLock"})
	if m := call(t, s, "saveMouse", saveMouseArgs(t, p)); m["ok"] != true || m["written"] != true {
		t.Fatalf("saveMouse answered %v", m)
	}
	if !bytes.Equal(fm.Sectors[1][208:252], testdataFile(t, "sector-0001.bin")[208:252]) {
		t.Error("the LED entries changed")
	}
}

func TestSaveMouseRefusesStill(t *testing.T) {
	for name, st := range map[string]map[string]any{
		"dimmed to 0":       {"kind": "dimmed", "brightness": 0},
		"dimmed to 101":     {"kind": "dimmed", "brightness": 101},
		"a kind not known":  {"kind": "bright", "brightness": 50},
		"own without zones": {"kind": "own", "brightness": 50},
		"own, other":        {"kind": "own", "brightness": 50, "zones": []any{map[string]any{"effect": "other"}, map[string]any{"effect": "off"}}},
		"own, a cycle of 0": {"kind": "own", "brightness": 50, "zones": []any{map[string]any{"effect": "cycle", "periodMs": 0, "brightness": 100}, map[string]any{"effect": "off"}}},
	} {
		s, fm, _ := mouseService(t)
		p := profileOf(t, call(t, s, "mouse", `{"device":"g703"}`))
		p["still"] = st
		m := call(t, s, "saveMouse", saveMouseArgs(t, p))
		if m["ok"] != false || m["refused"] != "value" {
			t.Errorf("%s: saveMouse answered %v", name, m)
		}
		if len(fm.Writes()) != 0 {
			t.Errorf("%s: %d write requests", name, len(fm.Writes()))
		}
	}
}
