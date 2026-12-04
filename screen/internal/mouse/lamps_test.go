// SPDX-License-Identifier: GPL-2.0-or-later

package mouse_test

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
)

// lampRequests returns the parameters of the requests to functions 5 and 8
// of the RGB effects, in order, each with its function in front.
func lampRequests(fm *hidpp.FakeMouse) [][4]byte {
	var out [][4]byte
	for _, r := range fm.Requests() {
		if r.Feature == hidpp.FeatureRGBEffects {
			out = append(out, [4]byte{r.Function, r.Params[0], r.Params[1], r.Params[2]})
		}
	}
	return out
}

// underTheService is the measured mouse as it read while the Logitech
// LampArray Service ran: the service in control, the lamps off.
func underTheService(t *testing.T) *hidpp.FakeMouse {
	t.Helper()
	fm := measured(t)
	fm.LampControl, fm.LampPower = hidpp.LampControlService, hidpp.LampPowerOff
	return fm
}

// After the service is switched off, the mouse is put in control and the
// lamps are switched on: two gets, then the two sets, and nothing else.
func TestGiveLampsBack(t *testing.T) {
	fm := underTheService(t)
	o := mousetest.Owner(t, fm)
	got := o.GiveLampsBack()
	if want := (mouse.Lamps{Asked: true, ControlTo: true, LampsOn: true}); got != want {
		t.Fatalf("GiveLampsBack: %+v, want %+v", got, want)
	}
	want := [][4]byte{
		{5, 0x00, 0x00, 0x00},
		{8, 0x00, 0x00, 0x00},
		{5, 0x01, 0x00, 0x06},
		{8, 0x01, 0x01, 0x00},
	}
	if reqs := lampRequests(fm); len(reqs) != len(want) {
		t.Fatalf("requests % x, want % x", reqs, want)
	} else {
		for i := range want {
			if reqs[i] != want[i] {
				t.Errorf("request %d: % x, want % x", i, reqs[i], want[i])
			}
		}
	}
	if fm.LampControl != hidpp.LampControlMouse || fm.LampPower != hidpp.LampPowerActive {
		t.Errorf("the mouse holds control %02x and power %02x", fm.LampControl, fm.LampPower)
	}
	if w := fm.Writes(); len(w) != 0 {
		t.Errorf("%d writes to the onboard memory", len(w))
	}
	if m := fm.ModesSet(); len(m) != 0 {
		t.Errorf("the onboard mode was set: % x", m)
	}
	onlyAllowed(t, fm)
	allClosed(t, fm)
}

// Values that are right already are read and left as they are.
func TestGiveLampsBackSendsNothingWhenRight(t *testing.T) {
	fm := measured(t) // the mouse in control, the lamps active
	o := mousetest.Owner(t, fm)
	got := o.GiveLampsBack()
	if want := (mouse.Lamps{Asked: true}); got != want {
		t.Fatalf("GiveLampsBack: %+v, want %+v", got, want)
	}
	for _, r := range lampRequests(fm) {
		if r[1] != 0x00 {
			t.Errorf("a set was sent: % x", r)
		}
	}
	if n := len(lampRequests(fm)); n != 2 {
		t.Errorf("%d requests to the lamps, want the 2 gets", n)
	}
	onlyAllowed(t, fm)
}

// Each value is put right on its own.
func TestGiveLampsBackOneValueAtATime(t *testing.T) {
	// Idle lamps are not off: the mouse lights them itself when moved.
	for name, c := range map[string]struct {
		control, power byte
		want           mouse.Lamps
		sets           [][4]byte
	}{
		"only the control": {hidpp.LampControlSoftware, hidpp.LampPowerIdle,
			mouse.Lamps{Asked: true, ControlTo: true}, [][4]byte{{5, 0x01, 0x00, 0x06}}},
		"only the power": {hidpp.LampControlMouse, hidpp.LampPowerOff,
			mouse.Lamps{Asked: true, LampsOn: true}, [][4]byte{{8, 0x01, 0x01, 0x00}}},
	} {
		fm := measured(t)
		fm.LampControl, fm.LampPower = c.control, c.power
		o := mousetest.Owner(t, fm)
		if got := o.GiveLampsBack(); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
		var sets [][4]byte
		for _, r := range lampRequests(fm) {
			if r[1] != 0x00 {
				sets = append(sets, r)
			}
		}
		if len(sets) != len(c.sets) || (len(sets) > 0 && sets[0] != c.sets[0]) {
			t.Errorf("%s: sets % x, want % x", name, sets, c.sets)
		}
		onlyAllowed(t, fm)
	}
}

// Nothing reaches the lamps while the mouse is not in onboard mode.
func TestGiveLampsBackNotInHostMode(t *testing.T) {
	fm := underTheService(t)
	fm.Mode = hidpp.ModeHost
	o := mousetest.Owner(t, fm)
	lines := logs(o)
	if got := o.GiveLampsBack(); got != (mouse.Lamps{}) {
		t.Fatalf("GiveLampsBack: %+v", got)
	}
	if reqs := lampRequests(fm); len(reqs) != 0 {
		t.Fatalf("requests to the lamps in host mode: % x", reqs)
	}
	if !hasPrefix(lines(), "mouse: the lamps are left as they are: the mouse is in mode 02") {
		t.Errorf("the log does not say why: %q", lines())
	}
	if fm.LampControl != hidpp.LampControlService || fm.LampPower != hidpp.LampPowerOff {
		t.Error("the lamps were changed")
	}
}

// While G HUB runs, or when that cannot be known, the mouse is not even
// opened.
func TestGiveLampsBackNotUnderGHub(t *testing.T) {
	for name, running := range map[string]func([]string) (map[string]bool, error){
		"G HUB runs": func(names []string) (map[string]bool, error) {
			return map[string]bool{"lghub.exe": true}, nil
		},
		"not known": nil,
	} {
		fm := underTheService(t)
		o := mousetest.Owner(t, fm)
		o.Running = running
		lines := logs(o)
		if got := o.GiveLampsBack(); got != (mouse.Lamps{}) {
			t.Fatalf("%s: GiveLampsBack: %+v", name, got)
		}
		if n := len(fm.Requests()); n != 0 {
			t.Errorf("%s: %d requests sent", name, n)
		}
		if !hasPrefix(lines(), "mouse: the lamps are left as they are: G HUB runs") {
			t.Errorf("%s: the log does not say why: %q", name, lines())
		}
	}
}

// A mouse that is not there gets nothing, and that is no failure.
func TestGiveLampsBackWithoutTheMouse(t *testing.T) {
	fm := underTheService(t)
	fm.Off = true
	o := mousetest.Owner(t, fm)
	lines := logs(o)
	if got := o.GiveLampsBack(); got != (mouse.Lamps{}) {
		t.Fatalf("GiveLampsBack: %+v", got)
	}
	if reqs := lampRequests(fm); len(reqs) != 0 {
		t.Fatalf("requests to the lamps: % x", reqs)
	}
	if !hasPrefix(lines(), "mouse: the lamps are left as they are: the mouse was not found") {
		t.Errorf("the log does not say why: %q", lines())
	}
}

// A set the mouse refuses is logged; the other one is still sent.
func TestGiveLampsBackLogsAFailure(t *testing.T) {
	fm := underTheService(t)
	o := mousetest.Owner(t, fm)
	// Count the requests of a run that works, to find the set of function 5.
	o.GiveLampsBack()
	at := -1
	for i, r := range fm.Requests() {
		if r.Feature == hidpp.FeatureRGBEffects && r.Function == 5 && r.Params[0] == 0x01 {
			at = i
		}
	}
	if at < 0 {
		t.Fatal("no set of function 5 in the first run")
	}
	fm2 := underTheService(t)
	fm2.Fail = map[int]byte{at: 2}
	o2 := mousetest.Owner(t, fm2)
	lines := logs(o2)
	got := o2.GiveLampsBack()
	if want := (mouse.Lamps{Asked: true, LampsOn: true}); got != want {
		t.Fatalf("GiveLampsBack: %+v, want %+v", got, want)
	}
	if !hasPrefix(lines(), "mouse: the mouse was not put in control of its lamps") {
		t.Errorf("the log does not say what failed: %q", lines())
	}
}
