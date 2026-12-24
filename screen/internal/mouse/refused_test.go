// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

func refusedMice() map[string]func(fm *hidpp.FakeMouse, o *mouse.Owner) {
	return map[string]func(fm *hidpp.FakeMouse, o *mouse.Owner){
		"cable without its HID++ part": func(_ *hidpp.FakeMouse, o *mouse.Owner) {
			_, err := hidpp.WiredLayout.Find([]device.HIDCollection{{Interface: 0, Number: -1, UsagePage: 1, Usage: 2, InputLen: 9}})
			o.Open = func() (*hidpp.Device, error) { return nil, errors.Join(hidpp.ErrNotFound, err) }
		},
		"another profile format": func(fm *hidpp.FakeMouse, _ *mouse.Owner) { fm.Description[1] = 5 },
		"longer sectors":         func(fm *hidpp.FakeMouse, _ *mouse.Owner) { fm.Description[8] = 0xfe },
		"no onboard profiles": func(fm *hidpp.FakeMouse, _ *mouse.Owner) {
			fm.Features[slices.Index(fm.Features, hidpp.FeatureOnboardProfiles)] = 0x9999
		},
	}
}

func TestRefusedMouseIsToldAfterTenSecondsAndNeverWrittenTo(t *testing.T) {
	for name, change := range refusedMice() {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			e := readEdit(t, o)
			e.RateMillis = 2
			works := o.Open
			change(fm, o)
			now := time.Unix(1000, 0)
			o.Now = func() time.Time { return now }
			lines := logs(o)
			ghub := false
			o.Running = func([]string) (map[string]bool, error) { return map[string]bool{procs.GHub[0]: ghub}, nil }
			var le *device.LayoutError
			look := func() error { _, err := o.Save(e); return err }
			for i := range 3 {
				err := look()
				if !errors.Is(err, mouse.ErrNotFound) || !errors.As(err, &le) {
					t.Fatalf("save: %v", err)
				}
				if got := o.Refusal().Kind == device.Firmware; got != (i == 2) || o.Undecided() == got {
					t.Fatalf("look %d: told %v, undecided %v", i, got, o.Undecided())
				}
				now = now.Add(5 * time.Second)
			}
			if o.Refusal() != (device.Refusal{Kind: device.Firmware}) {
				t.Errorf("refusal %+v, want one without a version", o.Refusal())
			}
			if n := len(slices.DeleteFunc(lines(), func(l string) bool { return !strings.HasPrefix(l, "G703: connected, but") })); n != 1 {
				t.Errorf("logged %q", lines())
			}
			if _, err := o.RestoreDefaults(); err == nil {
				t.Error("the default settings were restored")
			}
			if o.Check() {
				t.Error("Check finds it")
			}
			if r, err := o.Read(); err != nil || r.Found {
				t.Errorf("Read: found %v, %v", r.Found, err)
			}
			if w := fm.Writes(); len(w) != 0 {
				t.Errorf("%d writes", len(w))
			}

			now = now.Add(time.Hour)
			o.Check()
			if o.Refusal().Kind != device.Firmware {
				t.Error("a later look at the same mouse forgets it")
			}
			ghub = true
			o.Check()
			if o.Refusal() != (device.Refusal{}) || o.Undecided() {
				t.Error("told while G HUB runs")
			}
			ghub = false
			o.Check()
			fresh := measured(t)
			fm.Description, fm.Features = fresh.Description, fresh.Features
			o.Open = works
			if !o.Check() || o.Undecided() {
				t.Error("the mouse as measured isn't found")
			}
		})
	}
}

func TestOnlyTheMeasuredNameIsRefused(t *testing.T) {
	for _, name := range []string{"G703 LIGHTSPEED Wireless Gaming Mouse", "G502 LIGHTSPEED Wireless Gaming Mouse", ""} {
		fm := measured(t)
		fm.Name, fm.Description[1] = name, 5
		o := mousetest.Owner(t, fm)
		if o.Check() || o.Undecided() {
			t.Errorf("%q: found or refused, want not connected", name)
		}
	}
}
