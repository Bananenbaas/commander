// SPDX-License-Identifier: GPL-2.0-or-later

package hidpp

import (
	"reflect"
	"slices"
	"sort"
	"testing"
)

// allowed lists every request this package may send: the feature id and its
// functions. Root is feature id 0000.
var allowed = map[uint16][]byte{
	0x0000:                 {0, 1},
	FeatureSet:             {0, 1},
	FeatureName:            {0, 1},
	FeatureOnboardProfiles: {0, 2, 3, 4, 5, 6, 7, 8},
	FeatureBatteryVoltage:  {0},
	FeatureAdjustableDPI:   {0, 1},
	FeatureReportRate:      {0},
}

func TestOnlyKnownRequests(t *testing.T) {
	m := NewFakeMouse()
	m.Sectors[1] = pattern(255)
	d := m.Device()

	calls := map[string]func(){
		"Request":            func() { d.Request(0, 1, 0, 0, 0xaa) },
		"Ping":               func() { d.Ping() },
		"Feature":            func() { d.Feature(FeatureOnboardProfiles) },
		"Features":           func() { d.Features() },
		"Name":               func() { d.Name() },
		"OnboardDescription": func() { d.OnboardDescription() },
		"OnboardMode":        func() { d.OnboardMode() },
		"CurrentProfile":     func() { d.CurrentProfile() },
		"SetCurrentProfile":  func() { d.SetCurrentProfile(1) },
		"ReadSector":         func() { d.ReadSector(1, 255) },
		"WriteSector":        func() { d.WriteSector(1, pattern(255)) },
		"BatteryVoltage":     func() { d.BatteryVoltage() },
		"SensorCount":        func() { d.SensorCount() },
		"DPIList":            func() { d.DPIList(0) },
		"ReportRates":        func() { d.ReportRates() },
		"Close":              func() { d.Close() },
	}
	// Every exported method is in the list, so a new one cannot slip by.
	ty := reflect.TypeOf(d)
	var missing []string
	for i := range ty.NumMethod() {
		if _, ok := calls[ty.Method(i).Name]; !ok {
			missing = append(missing, ty.Method(i).Name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("methods not called by this test: %v", missing)
	}
	names := make([]string, 0, len(calls))
	for n := range calls {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if n != "Close" {
			calls[n]()
		}
	}
	calls["Close"]()

	if len(m.Requests()) == 0 {
		t.Fatal("no request recorded")
	}
	// The three reads were made, each once.
	for _, want := range []Request{
		{Feature: FeatureBatteryVoltage, Function: 0},
		{Feature: FeatureAdjustableDPI, Function: 0},
		{Feature: FeatureAdjustableDPI, Function: 1},
		{Feature: FeatureReportRate, Function: 0},
	} {
		n := 0
		for _, r := range m.Requests() {
			if r.Feature == want.Feature && r.Function == want.Function {
				n++
			}
		}
		if n != 1 {
			t.Errorf("feature %04x function %d sent %d times, want once", want.Feature, want.Function, n)
		}
	}
	for _, r := range m.Requests() {
		fns, ok := allowed[r.Feature]
		if !ok || !slices.Contains(fns, r.Function) {
			t.Errorf("request outside the allow-list: feature %04x function %d", r.Feature, r.Function)
		}
		switch r.Feature {
		case 0x00c2, 0x8071, 0x8110:
			t.Errorf("request to feature %04x", r.Feature)
		}
		if r.Feature == FeatureOnboardProfiles && r.Function == 1 {
			t.Error("the onboard mode was set")
		}
	}
}
