// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

func TestBattery(t *testing.T) {
	fm := measured(t)
	b, err := mousetest.Owner(t, fm).Battery()
	if err != nil || b != (mouse.Battery{Percent: 100}) {
		t.Fatalf("battery %+v, %v", b, err)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Fatalf("writes: %+v", w)
	}
	asked := false
	for _, r := range fm.Requests() {
		switch r.Feature {
		case hidpp.FeatureBatteryVoltage:
			asked = true
		case hidpp.FeatureOnboardProfiles:
			if r.Function != 0 {
				t.Errorf("onboard profiles function %d asked", r.Function)
			}
		}
	}
	if !asked {
		t.Fatal("the voltage was not asked")
	}
	allClosed(t, fm)
}

func TestBatteryCharging(t *testing.T) {
	fm := measured(t)
	fm.Canned[hidpp.FeatureBatteryVoltage][0] = []byte{0x0f, 0x6e, 0x80}
	b, err := mousetest.Owner(t, fm).Battery()
	if err != nil || !b.Charging || b.Percent != 75 {
		t.Fatalf("battery %+v, %v; want 75 %% charging", b, err)
	}
}

func TestBatteryVoltageNotBelievable(t *testing.T) {
	fm := measured(t)
	fm.Canned[hidpp.FeatureBatteryVoltage][0] = []byte{0x13, 0x88}
	b, err := mousetest.Owner(t, fm).Battery()
	if err == nil || b.Percent != -1 {
		t.Fatalf("battery %+v, %v; want not known and an error", b, err)
	}
}

func TestBatteryNotReadWhileGHubRuns(t *testing.T) {
	for name, running := range map[string]func([]string) (map[string]bool, error){
		"lghub_agent": func([]string) (map[string]bool, error) {
			return map[string]bool{"lghub_agent.exe": true}, nil
		},
		"no list": func([]string) (map[string]bool, error) { return nil, errors.New("no list") },
	} {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			o.Running = running
			opened := false
			open := o.Open
			o.Open = func() (*hidpp.Device, error) { opened = true; return open() }
			b, err := o.Battery()
			if !errors.Is(err, mouse.ErrGHub) || b.Percent != -1 {
				t.Fatalf("battery %+v, %v; want ErrGHub", b, err)
			}
			if opened || len(fm.Requests()) != 0 {
				t.Fatalf("the mouse was opened (%v) or asked (%d requests)", opened, len(fm.Requests()))
			}
		})
	}
}

func TestBatteryNotFound(t *testing.T) {
	cases := map[string]func(fm *hidpp.FakeMouse, o *mouse.Owner){
		"no receiver": func(fm *hidpp.FakeMouse, o *mouse.Owner) {
			o.Open = func() (*hidpp.Device, error) { return nil, hidpp.ErrNotFound }
		},
		"switched off": func(fm *hidpp.FakeMouse, o *mouse.Owner) { fm.Off = true },
		"silent":       func(fm *hidpp.FakeMouse, o *mouse.Owner) { fm.Silent = true },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			set(fm, o)
			b, err := o.Battery()
			if !errors.Is(err, mouse.ErrNotFound) || b.Percent != -1 {
				t.Fatalf("battery %+v, %v; want ErrNotFound", b, err)
			}
			allClosed(t, fm)
		})
	}
}

func TestReadReportsTheBattery(t *testing.T) {
	o := mousetest.Owner(t, measured(t))
	var got []mouse.Battery
	o.OnBattery = func(b mouse.Battery) { got = append(got, b) }
	r, err := o.Read()
	if err != nil || r.Battery != 100 {
		t.Fatalf("read: battery %d, %v", r.Battery, err)
	}
	if len(got) != 1 || got[0] != (mouse.Battery{Percent: 100}) {
		t.Fatalf("reported %+v, want one level of 100", got)
	}
}
