// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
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
	hidpp.FeatureOnboardProfiles: {0, 2, 3, 4, 5, 6, 7, 8},
	hidpp.FeatureBatteryVoltage:  {0},
	hidpp.FeatureAdjustableDPI:   {0, 1},
	hidpp.FeatureReportRate:      {0},
	// The effects of a zone, and lighting a zone live after a select.
	hidpp.FeatureRGBEffects: {0, 1},
}

// onlyAllowed fails for a request to fm outside the allow-list, a request
// that sets the onboard mode, and a write that starts at sector 0000.
func onlyAllowed(t *testing.T, fm *hidpp.FakeMouse) {
	t.Helper()
	if len(fm.Requests()) == 0 {
		t.Fatal("no request recorded")
	}
	for _, r := range fm.Requests() {
		fns, ok := allowed[r.Feature]
		if !ok || !slices.Contains(fns, r.Function) {
			t.Errorf("request outside the allow-list: feature %04x function %d", r.Feature, r.Function)
		}
		if r.Feature == hidpp.FeatureOnboardProfiles && r.Function == 1 {
			t.Error("the onboard mode was set")
		}
		if r.Feature == hidpp.FeatureOnboardProfiles && r.Function == fnStart && r.Params[0] == 0 && r.Params[1] == 0 {
			t.Error("a write of sector 0000")
		}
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
	onlyAllowed(t, fm)
	allClosed(t, fm)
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
