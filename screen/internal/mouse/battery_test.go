// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"errors"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// Battery reads the level as measured (4187 mV: 100 %), sends no write and
// leaves the mouse closed.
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
			// The onboard description is how the supported mouse is known;
			// no sector is read.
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
	fm.Canned[hidpp.FeatureBatteryVoltage][0] = []byte{0x0f, 0x6e, 0x80} // 3950 mV, charging
	b, err := mousetest.Owner(t, fm).Battery()
	if err != nil || !b.Charging || b.Percent != 75 {
		t.Fatalf("battery %+v, %v; want 75 %% charging", b, err)
	}
}

func TestBatteryVoltageNotBelievable(t *testing.T) {
	fm := measured(t)
	fm.Canned[hidpp.FeatureBatteryVoltage][0] = []byte{0x13, 0x88} // 5000 mV
	b, err := mousetest.Owner(t, fm).Battery()
	if err == nil || b.Percent != -1 {
		t.Fatalf("battery %+v, %v; want not known and an error", b, err)
	}
}

// While G HUB runs, or when the processes cannot be listed, the mouse is
// not even opened.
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

// A read of the mouse for the window hands its battery level to OnBattery,
// so the battery in the notification area knows it too.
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
