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
	FeatureOnboardProfiles: {0, 1, 2, 3, 4, 5, 6, 7, 8}, // 1 only as ReloadProfile sends it: 02, then 01
	FeatureBatteryVoltage:  {0},
	FeatureAdjustableDPI:   {0, 1},
	FeatureReportRate:      {0},
	// The RGB effects: the info reads, lighting a zone live, and who is in
	// control of the lamps (5) and their power mode (8), each only as its
	// get and its one set.
	FeatureRGBEffects: {0, 1, 5, 8},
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
		"ReloadProfile":      func() { d.ReloadProfile() },
		"WriteSector":        func() { d.WriteSector(1, pattern(255)) },
		"BatteryVoltage":     func() { d.BatteryVoltage() },
		"SensorCount":        func() { d.SensorCount() },
		"DPIList":            func() { d.DPIList(0) },
		"ReportRates":        func() { d.ReportRates() },
		"ZoneEffects":        func() { d.ZoneEffects(1) },
		"SetZoneEffect":      func() { d.SetZoneEffect(1, 1, [ZoneEffectParams]byte{0x64, 0xc6, 0xc6, 0x02}) },
		"Close":              func() { d.Close() },
		// Who is in control of the lamps, and their power mode.
		"LampControl":            func() { d.LampControl() },
		"GiveLampControlToMouse": func() { d.GiveLampControlToMouse() },
		"LampPower":              func() { d.LampPower() },
		"SwitchLampsOn":          func() { d.SwitchLampsOn() },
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
	// These were sent, each once.
	for _, want := range []Request{
		{Feature: FeatureBatteryVoltage, Function: 0},
		{Feature: FeatureAdjustableDPI, Function: 0},
		{Feature: FeatureAdjustableDPI, Function: 1},
		{Feature: FeatureReportRate, Function: 0},
		{Feature: FeatureRGBEffects, Function: 1},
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
		case 0x00c2, 0x8110:
			t.Errorf("request to feature %04x", r.Feature)
		}
		// The RGB effects get only the info reads of a zone and its
		// effects (zone, ff or the effect, 00) and a zone effect of 13
		// bytes that ends in 01; lamp control and lamp power only their
		// get and their one set, byte for byte.
		if r.Feature == FeatureRGBEffects {
			switch r.Function {
			case 0:
				if r.Params[2] != 0x00 || slices.ContainsFunc(r.Params[3:], func(b byte) bool { return b != 0 }) {
					t.Errorf("an RGB effects read with the parameters % x", r.Params)
				}
			case 1:
				if r.Params[12] != 0x01 || slices.ContainsFunc(r.Params[13:], func(b byte) bool { return b != 0 }) {
					t.Errorf("a zone effect with the parameters % x", r.Params)
				}
			case 5:
				// The get, or the mouse in control: nothing else.
				if r.Params != params(0x00) && r.Params != params(0x01, 0x00, 0x06) {
					t.Errorf("lamp control with the parameters % x", r.Params)
				}
			case 8:
				// The get, or the lamps on: nothing else.
				if r.Params != params(0x00) && r.Params != params(0x01, 0x01) {
					t.Errorf("lamp power with the parameters % x", r.Params)
				}
			}
		}
	}
	// The onboard mode is set only to host and straight back: the two
	// requests of ReloadProfile, one after the other, and nothing else.
	var modes [][16]byte
	for i, r := range m.Requests() {
		if r.Feature != FeatureOnboardProfiles || r.Function != 1 {
			continue
		}
		modes = append(modes, r.Params)
		if r.Params[0] == ModeHost {
			if next := m.Requests()[i+1:]; len(next) == 0 || next[0].Feature != FeatureOnboardProfiles || next[0].Function != 1 {
				t.Error("the request for host mode is not followed at once by the way back")
			}
		}
	}
	if len(modes) != 2 || modes[0] != params(ModeHost) || modes[1] != params(ModeOnboard) {
		t.Errorf("the onboard mode was set with % x, want 02 then 01", modes)
	}
	if m.Mode != ModeOnboard {
		t.Errorf("the mouse is left in mode %02x", m.Mode)
	}
}
