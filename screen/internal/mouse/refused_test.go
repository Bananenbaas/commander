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

func TestNoAnswerOnTheCableOrReceiver(t *testing.T) {
	for name, feature := range map[string]uint16{"ping": 0, "name": hidpp.FeatureName, "description": hidpp.FeatureOnboardProfiles} {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			index := byte(hidpp.WiredIndex)
			o.Open = func() (*hidpp.Device, error) {
				f := fm.Transport()
				answer := f.Answer
				f.Answer = func(req []byte) [][]byte {
					req[1] = hidpp.MouseIndex
					replies := answer(req)
					requests := fm.Requests()
					if requests[len(requests)-1].Feature == feature {
						return nil
					}
					for _, r := range replies {
						r[1] = index
					}
					return replies
				}
				return hidpp.New(f, index), nil
			}
			if feature == 0 {
				o.Running = func([]string) (map[string]bool, error) {
					return map[string]bool{procs.GHub[0]: true}, nil
				}
				o.Battery()
				if _, err := o.Read(); !errors.Is(err, device.ErrTimeout) || !o.Undecided() || o.Refusal().Kind != device.NotRefused {
					t.Errorf("first ping on the cable: %v, %+v", err, o.Refusal())
				}
			}
			if _, err := o.Read(); !errors.Is(err, device.ErrTimeout) || o.Undecided() || o.Refusal().Kind != device.Silent {
				t.Errorf("on the cable: %v, %+v", err, o.Refusal())
			}
			index = hidpp.MouseIndex
			if r, err := o.Read(); err != nil || r.Found || o.Refusal().Kind != device.NotRefused {
				t.Errorf("on the receiver: found %v, %v, %+v", r.Found, err, o.Refusal())
			}
		})
	}
}

func TestWiredPingSettlesOnTheSecondCheck(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	var got []mouse.Verdict
	o.OnVerdict = func(v mouse.Verdict) { got = append(got, v) }
	o.Open = func() (*hidpp.Device, error) {
		f := fm.Transport()
		answer := f.Answer
		f.Answer = func(req []byte) [][]byte {
			req[1] = hidpp.MouseIndex
			replies := answer(req)
			for _, r := range replies {
				r[1] = hidpp.WiredIndex
			}
			return replies
		}
		return hidpp.New(f, hidpp.WiredIndex), nil
	}
	fm.Silent = true
	if o.Check() {
		t.Fatal("first check found a mouse that did not answer")
	}
	fm.Silent = false
	if !o.Check() {
		t.Fatal("second check missed the mouse")
	}
	want := []mouse.Verdict{{Undecided: true}, {}}
	if !slices.Equal(got, want) {
		t.Errorf("reported %+v, want %+v", got, want)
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

func TestRefusedMouseIsGHubsWhileGHubRuns(t *testing.T) {
	for name, change := range refusedMice() {
		t.Run(name, func(t *testing.T) {
			fm := measured(t)
			o := mousetest.Owner(t, fm)
			e := readEdit(t, o)
			e.RateMillis = 2
			change(fm, o)
			o.Running = func([]string) (map[string]bool, error) { return map[string]bool{procs.GHub[0]: true}, nil }
			r, err := o.Read()
			if err != nil || !r.Found || !r.GHub || r.Readable || r.Profile != nil || r.Battery != -1 {
				t.Errorf("Read: %+v, %v; want a mouse that G HUB controls", r, err)
			}
			if !o.Check() {
				t.Error("Check does not find it")
			}
			if o.Undecided() || o.Refusal() != (device.Refusal{}) {
				t.Error("judged while G HUB runs")
			}
			if _, err := o.Save(e); !errors.Is(err, mouse.ErrGHub) {
				t.Errorf("Save: %v", err)
			}
			if w := fm.Writes(); len(w) != 0 {
				t.Errorf("%d writes", len(w))
			}
		})
	}
}

func TestEveryLookReportsAChangedVerdict(t *testing.T) {
	fm := measured(t)
	o := mousetest.Owner(t, fm)
	was := fm.Description[1]
	fm.Description[1] = 5
	now, ghub := time.Unix(1000, 0), false
	o.Now = func() time.Time { return now }
	o.Running = func([]string) (map[string]bool, error) { return map[string]bool{procs.GHub[0]: ghub}, nil }
	var got []mouse.Verdict
	o.OnVerdict = func(v mouse.Verdict) { got = append(got, v) }
	refused := mouse.Verdict{Refusal: device.Refusal{Kind: device.Firmware}}
	look := func(what string, want ...mouse.Verdict) {
		t.Helper()
		got = nil
		o.Battery()
		if !slices.Equal(got, want) {
			t.Errorf("%s: reported %+v, want %+v", what, got, want)
		}
		now = now.Add(5 * time.Second)
	}
	look("first look", mouse.Verdict{Undecided: true})
	look("after five seconds")
	look("after ten seconds", refused)
	look("still refused")
	ghub = true
	look("G HUB started", mouse.Verdict{})
	look("G HUB still runs")
	ghub = false
	look("G HUB closed", mouse.Verdict{Undecided: true})
	look("five seconds later")
	look("ten seconds later", refused)
	fm.Off = true
	look("switched off", mouse.Verdict{})
	fm.Off = false
	look("switched on", mouse.Verdict{Undecided: true})
	fm.Description[1] = was
	look("as measured", mouse.Verdict{})
	look("still as measured")
}
