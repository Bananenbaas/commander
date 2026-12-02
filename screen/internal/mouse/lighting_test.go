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
	// Entries 2 and 3 are 0 and 1 again.
	if !bytes.Equal(after[208:230], after[230:252]) {
		t.Errorf("entries 0 and 1 % x, 2 and 3 % x", after[208:230], after[230:252])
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

func TestSaveRefusesLightingTheMouseCannotHold(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Lighting = &[g703.LEDZones]g703.LED{{Mode: g703.LEDCycle, PeriodMs: 8000, Intensity: 0}, {Mode: g703.LEDOff}}
	if _, err := o.Save(e); !errors.Is(err, g703.ErrLED) {
		t.Fatalf("%v, want ErrLED", err)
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
