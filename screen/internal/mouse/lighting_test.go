// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// lightingOf is the edit's lighting as the mouse holds it.
func lightingOf(t *testing.T, o *mouse.Owner) *[g703.LEDZones]g703.LED {
	t.Helper()
	r, err := o.Read()
	if err != nil {
		t.Fatal(err)
	}
	return &[g703.LEDZones]g703.LED{r.Profile.Zone(g703.ZoneLogo), r.Profile.Zone(g703.ZoneWheel)}
}

func TestSaveLighting(t *testing.T) {
	red := g703.LED{Mode: g703.LEDFixed, R: 0xff}
	cycle := g703.LED{Mode: g703.LEDCycle, PeriodMs: 2000, Intensity: 40}
	before, after, out := savePointer(t, func(e *mouse.Edit) {
		e.Lighting = &[g703.LEDZones]g703.LED{red, cycle}
	})
	var leds []int
	for i := 208; i <= 251; i++ {
		leds = append(leds, i)
	}
	onlyAt(t, before, after, append(leds, 253, 254)...)
	if bytes.Equal(before[253:], after[253:]) {
		t.Error("the check value did not change")
	}
	if err := g703.Check(after); err != nil {
		t.Fatal(err)
	}
	// The setting while still is kept as read, Dimmed at 50 %: entries 2
	// and 3 are 0 and 1 at half the brightness.
	wantStill := []byte{
		0x03, 0, 0, 0, 0, 0, 0x07, 0xd0, 0x14, 0, 0,
		0x01, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	}
	if !bytes.Equal(after[230:252], wantStill) {
		t.Errorf("entries 2 and 3 % x, want % x", after[230:252], wantStill)
	}
	// The scroll wheel is entry 0, the logo entry 1.
	p := out.Reading.Profile
	if !p.LED(0).Same(cycle) || !p.LED(1).Same(red) {
		t.Errorf("read back %+v %+v", p.LED(0), p.LED(1))
	}
}

func TestSaveLightingAsReadWritesNothing(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Lighting = lightingOf(t, o)
	out, err := o.Save(e)
	if err != nil || out.Written || len(fm.Writes()) != 0 {
		t.Fatalf("%+v, %v, %d write requests", out, err, len(fm.Writes()))
	}
	// A button changed and the lighting as read: entries 2 and 3 keep
	// their intensity of 50.
	e.Lighting = lightingOf(t, o)
	e.Buttons[g703.ButtonBack] = scrollLock
	if _, err := o.Save(e); err != nil {
		t.Fatal(err)
	}
	onlyAt(t, file(t, "sector-0001.bin"), fm.Sectors[1], 44, 45, 46, 47, 253, 254)
}

// The setting while still as read, given or left out, with the lighting
// as read: nothing is written.
func TestSaveStillAsReadWritesNothing(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	r, err := o.Read()
	if err != nil {
		t.Fatal(err)
	}
	still := r.Profile.Still()
	if still.Kind != g703.StillDimmed || still.Brightness != 50 {
		t.Fatalf("the measured mouse reads as %+v, want Dimmed at 50", still)
	}
	e := readEdit(t, o)
	e.Lighting = lightingOf(t, o)
	e.Still = &still
	out, err := o.Save(e)
	if err != nil || out.Written || len(fm.Writes()) != 0 {
		t.Fatalf("%+v, %v, %d write requests", out, err, len(fm.Writes()))
	}
}

func TestSaveStill(t *testing.T) {
	blue := g703.LED{Mode: g703.LEDBreathing, B: 0xff, PeriodMs: 4000, Intensity: 100}
	for name, c := range map[string]struct {
		still g703.Still
		want  []byte // entries 2 and 3
	}{
		"off": {g703.Still{Kind: g703.StillOff}, make([]byte, 22)},
		"dimmed to 20 %": {g703.Still{Kind: g703.StillDimmed, Brightness: 20}, []byte{
			0x03, 0, 0, 0, 0, 0, 0x1f, 0x40, 0x14, 0, 0,
			0x03, 0, 0, 0, 0, 0, 0x1f, 0x40, 0x14, 0, 0,
		}},
		"own": {g703.Still{Kind: g703.StillOwn, Zones: [g703.LEDZones]g703.LED{blue, {Mode: g703.LEDOff}}}, []byte{
			0x00, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0x0a, 0x00, 0x00, 0xff, 0x0f, 0xa0, 0x00, 0x64, 0x00, 0x00, 0x00,
		}},
	} {
		fm := measured(t)
		o := mousetest.Owner(t, fm)
		e := readEdit(t, o)
		e.Still = &c.still
		out, err := o.Save(e)
		if err != nil || !out.Written {
			t.Fatalf("%s: %+v, %v", name, out, err)
		}
		before := file(t, "sector-0001.bin")
		after := fm.Sectors[1]
		var at []int
		for i := 230; i <= 251; i++ {
			at = append(at, i)
		}
		onlyAt(t, before, after, append(at, 253, 254)...)
		if !bytes.Equal(after[230:252], c.want) {
			t.Errorf("%s: entries 2 and 3 % x, want % x", name, after[230:252], c.want)
		}
		if got := out.Reading.Profile.Still(); got.Kind != c.still.Kind {
			t.Errorf("%s: read back as %+v", name, got)
		}
	}
}

func TestSaveRefusesLightingTheMouseCannotHold(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Lighting = &[g703.LEDZones]g703.LED{{Mode: g703.LEDCycle, PeriodMs: 8000, Intensity: 0}, {Mode: g703.LEDOff}}
	if _, err := o.Save(e); !errors.Is(err, g703.ErrLED) {
		t.Fatalf("%v, want ErrLED", err)
	}
	e.Lighting = nil
	e.Still = &g703.Still{Kind: g703.StillDimmed, Brightness: 0}
	if _, err := o.Save(e); !errors.Is(err, g703.ErrLED) {
		t.Fatalf("dimmed to 0: %v, want ErrLED", err)
	}
	if len(fm.Writes()) != 0 {
		t.Fatalf("%d write requests", len(fm.Writes()))
	}
}

// Restoring the default settings brings the lighting back with the rest
// of the sector.
func TestRestoreBringsTheLightingBack(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Lighting = &[g703.LEDZones]g703.LED{{Mode: g703.LEDOff}, {Mode: g703.LEDFixed, G: 0xff}}
	if _, err := o.Save(e); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(fm.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("the save changed nothing")
	}
	if _, err := o.RestoreDefaults(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fm.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("the mouse does not hold its defaults")
	}
}
