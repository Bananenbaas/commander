// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// allowed lists every request the owner of the mouse may send: the feature
// id and its functions. Root is feature id 0000. The feature set (0001) is
// only for the measuring tool.
var allowed = map[uint16][]byte{
	0x0000:                       {0, 1},
	hidpp.FeatureName:            {0, 1},
	hidpp.FeatureOnboardProfiles: {0, 1, 2, 3, 4, 5, 6, 7, 8}, // 1 only as the reload after a select: 02, then 01
	hidpp.FeatureBatteryVoltage:  {0},
	hidpp.FeatureAdjustableDPI:   {0, 1},
	hidpp.FeatureReportRate:      {0},
	// Who is in control of the lamps (5) and their power mode (8), only
	// as GiveLampsBack sends them: the get 00, and the sets 01 00 06 and
	// 01 01. No info read and no zone effect.
	hidpp.FeatureRGBEffects: {5, 8},
}

// lampParams lists the parameters functions 5 and 8 of the RGB effects may
// carry, byte for byte.
var lampParams = map[byte][][16]byte{
	5: {{0x00}, {0x01, 0x00, 0x06}},
	8: {{0x00}, {0x01, 0x01}},
}

// onlyAllowed fails for a request to fm outside the allow-list, a write
// that starts at sector 0000, a request to the lamps with other bytes than
// lampParams, and a request that sets the onboard mode in
// another way than the reload: host mode right after a select and onboard
// mode right after that, with the mouse in onboard mode at the end.
func onlyAllowed(t *testing.T, fm *hidpp.FakeMouse) {
	t.Helper()
	rs := fm.Requests()
	if len(rs) == 0 {
		t.Fatal("no request recorded")
	}
	onboard := func(i int, fn byte) bool {
		return i >= 0 && i < len(rs) && rs[i].Feature == hidpp.FeatureOnboardProfiles && rs[i].Function == fn
	}
	for i, r := range rs {
		fns, ok := allowed[r.Feature]
		if !ok || !slices.Contains(fns, r.Function) {
			t.Errorf("request outside the allow-list: feature %04x function %d", r.Feature, r.Function)
		}
		if onboard(i, fnStart) && r.Params[0] == 0 && r.Params[1] == 0 {
			t.Error("a write of sector 0000")
		}
		if r.Feature == hidpp.FeatureRGBEffects && !slices.Contains(lampParams[r.Function], r.Params) {
			t.Errorf("request %d to the lamps, function %d, with % x", i, r.Function, r.Params)
		}
		if !onboard(i, fnSetMode) {
			continue
		}
		var host, back [16]byte
		host[0], back[0] = hidpp.ModeHost, hidpp.ModeOnboard
		switch r.Params {
		case host:
			if !onboard(i-1, fnSelect) {
				t.Errorf("request %d sets host mode, and not right after a select", i)
			}
			if !onboard(i+1, fnSetMode) || rs[i+1].Params != back {
				t.Errorf("request %d sets host mode, and the next one does not set onboard mode", i)
			}
		case back:
			if !onboard(i-1, fnSetMode) {
				t.Errorf("request %d sets onboard mode, and not right after a request that sets the mode", i)
			}
		default:
			t.Errorf("request %d sets the onboard mode with % x", i, r.Params)
		}
	}
	if fm.Mode != hidpp.ModeOnboard {
		t.Errorf("the mouse is left in mode %02x", fm.Mode)
	}
}

func TestOwnerSendsOnlyKnownRequests(t *testing.T) {
	fm := todaysMouse(t)
	o := mousetest.Owner(t, fm)
	if !o.Check() {
		t.Fatal("Check")
	}
	if _, err := o.ImportDefaults(file(t, "sector-0001.bin"), 0, backupTaken); err != nil {
		t.Fatal(err)
	}
	e := readEdit(t, o)
	e.Buttons[g703.ButtonForward] = g703.Binding{Kind: g703.KindDPI, DPI: g703.DPINext}
	e.DPI[4] = 6400
	e.RateMillis = 2
	if out, err := o.Save(e); err != nil || !out.Written {
		t.Fatalf("Save: %v", err)
	}
	if got, err := o.RestoreDefaults(); err != nil || len(got.Written) != 1 {
		t.Fatalf("RestoreDefaults: %+v, %v", got, err)
	}
	// As the mouse read while the Logitech LampArray Service ran, so both
	// sets are sent.
	fm.LampControl, fm.LampPower = hidpp.LampControlService, hidpp.LampPowerOff
	if got := o.GiveLampsBack(); !got.ControlTo || !got.LampsOn {
		t.Fatalf("GiveLampsBack: %+v", got)
	}
	onlyAllowed(t, fm)
	allClosed(t, fm)
}

// A change of the idle times alters bytes 28 to 31 and the check value of
// the profile sector and nothing else, through the save path of every
// other setting: one write, the read back, the select and the reload.
func TestIdleTimesChangeOnlyTheirBytes(t *testing.T) {
	for _, c := range []struct {
		idle g703.Idle
		want []byte // bytes 28 to 31
	}{
		{g703.Idle{DimAfter: 60, OffAfter: 120}, []byte{0x3c, 0x00, 0x78, 0x00}},
		{g703.Idle{DimAfter: 120, OffAfter: 240}, []byte{0x78, 0x00, 0xf0, 0x00}},
		{g703.Idle{DimAfter: 300, OffAfter: 600}, []byte{0x2c, 0x01, 0x58, 0x02}},
		{g703.Idle{DimAfter: 600, OffAfter: 60}, []byte{0x58, 0x02, 0x3c, 0x00}},
	} {
		fm := measured(t)
		o := mousetest.Owner(t, fm)
		e := readEdit(t, o)
		e.Idle = &c.idle
		out, err := o.Save(e)
		if err != nil || !out.Written {
			t.Fatalf("%+v: %+v, %v", c.idle, out, err)
		}
		before, after := file(t, "sector-0001.bin"), fm.Sectors[1]
		onlyAt(t, before, after, 28, 29, 30, 31, 253, 254)
		if !bytes.Equal(after[28:32], c.want) {
			t.Errorf("%+v: bytes 28 to 31 % x, want % x", c.idle, after[28:32], c.want)
		}
		if bytes.Equal(before[253:], after[253:]) {
			t.Errorf("%+v: the check value did not change", c.idle)
		}
		if err := g703.Check(after); err != nil {
			t.Errorf("%+v: %v", c.idle, err)
		}
		if got := out.Reading.Profile.Idle(); got != c.idle {
			t.Errorf("read back %+v, want %+v", got, c.idle)
		}
		// One sector write: the start, sixteen data calls, the end, then
		// the select and the two requests of the reload.
		if n := count(fm.Requests(), fnStart); n != 1 {
			t.Errorf("%+v: %d sector writes, want 1", c.idle, n)
		}
		onlyAllowed(t, fm)
		allClosed(t, fm)
	}
}

// The lighting and the idle times of one save go to the mouse in one write.
func TestIdleTimesAndLightingAreOneWrite(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	e := readEdit(t, o)
	e.Lighting = &[g703.LEDZones]g703.LED{{Mode: g703.LEDFixed, R: 0xff}, {Mode: g703.LEDOff}}
	e.Idle = &g703.Idle{DimAfter: 120, OffAfter: 300}
	if out, err := o.Save(e); err != nil || !out.Written {
		t.Fatalf("%+v, %v", out, err)
	}
	if n := count(fm.Requests(), fnStart); n != 1 {
		t.Errorf("%d sector writes, want 1", n)
	}
	at := []int{28, 29, 30, 31, 253, 254}
	for i := 208; i <= 251; i++ {
		at = append(at, i)
	}
	onlyAt(t, file(t, "sector-0001.bin"), fm.Sectors[1], at...)
	if got := fm.Sectors[1][28:32]; !bytes.Equal(got, []byte{0x78, 0x00, 0x2c, 0x01}) {
		t.Errorf("bytes 28 to 31 % x", got)
	}
	onlyAllowed(t, fm)
}

// An idle time that is not 60, 120, 300 or 600 s and not the one the mouse
// holds is refused before any write, also when the rest of the edit is
// fine. The times as read, 240 s included, write nothing.
func TestIdleTimesRefusedBeforeAnyWrite(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	for _, idle := range []g703.Idle{
		{DimAfter: 0, OffAfter: 240}, {DimAfter: 30, OffAfter: 240}, {DimAfter: 59, OffAfter: 240},
		{DimAfter: 240, OffAfter: 240}, {DimAfter: 601, OffAfter: 240}, {DimAfter: 0xffff, OffAfter: 240},
		{DimAfter: 60, OffAfter: 0}, {DimAfter: 60, OffAfter: 30}, {DimAfter: 60, OffAfter: 90},
		{DimAfter: 60, OffAfter: 601}, {DimAfter: 60, OffAfter: 3600}, {DimAfter: 120, OffAfter: 900},
	} {
		e := readEdit(t, o)
		e.Buttons[g703.ButtonBack] = scrollLock
		e.Idle = &idle
		out, err := o.Save(e)
		if !errors.Is(err, g703.ErrIdle) || out.Written {
			t.Errorf("%+v: %+v, %v, want ErrIdle", idle, out, err)
		}
	}
	e := readEdit(t, o)
	e.Idle = &g703.Idle{DimAfter: 60, OffAfter: 240}
	if out, err := o.Save(e); err != nil || out.Written {
		t.Errorf("the times as read: %+v, %v", out, err)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("%d write requests, want none", len(w))
	}
	if !bytes.Equal(fm.Sectors[1], file(t, "sector-0001.bin")) {
		t.Fatal("the sector changed")
	}
	onlyAllowed(t, fm)
}

func TestReadingSendsNoWrite(t *testing.T) {
	fm := todaysMouse(t)
	o := mousetest.Owner(t, fm)
	o.Check()
	if _, err := o.Read(); err != nil {
		t.Fatal(err)
	}
	if _, err := o.ImportDefaults(file(t, "sector-0001.bin"), 0, backupTaken); err != nil {
		t.Fatal(err)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("Check, Read and ImportDefaults sent %d writes", len(w))
	}
	onlyAllowed(t, fm)
	// Read made the three reads of the battery, the DPI choices and the
	// report rates.
	for _, want := range []hidpp.Request{
		{Feature: hidpp.FeatureBatteryVoltage, Function: 0},
		{Feature: hidpp.FeatureAdjustableDPI, Function: 0},
		{Feature: hidpp.FeatureAdjustableDPI, Function: 1},
		{Feature: hidpp.FeatureReportRate, Function: 0},
	} {
		if !slices.ContainsFunc(fm.Requests(), func(r hidpp.Request) bool {
			return r.Feature == want.Feature && r.Function == want.Function
		}) {
			t.Errorf("no request to feature %04x function %d", want.Feature, want.Function)
		}
	}
}
