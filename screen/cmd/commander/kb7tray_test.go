// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// The tray's states of these tests.
var (
	trayOff      = supervisor.State{Phase: supervisor.Off, Run: none}
	trayRunning  = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1, Name: "SC"}}
	trayWaiting  = supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}}
	trayFailed   = supervisor.State{Phase: supervisor.Failed, Run: none, Err: "bad layout"}
	trayResting  = supervisor.State{Phase: supervisor.Resting, Run: none, Rest: true, RestKind: defaults.RestDefaults}
	trayApplying = supervisor.State{Phase: supervisor.Applying, Run: none}
)

// TestTipWithoutTheKB7: switched off or never seen, the tooltip is
// "Commander" and what the other devices add; with the KB7 it is as before.
func TestTipWithoutTheKB7(t *testing.T) {
	const part = " · G703 95%"
	cases := []struct {
		name  string
		st    supervisor.State
		shown bool
		part  string
		want  string
	}{
		{"off", trayOff, false, "", "Commander"},
		{"off, with a battery", trayOff, false, part, "Commander · G703 95%"},
		{"never seen, the loop looks for it", trayWaiting, false, "", "Commander"},
		{"never seen, with a battery", trayWaiting, false, part, "Commander · G703 95%"},
		{"never seen, the configuration does not load", trayFailed, false, "", "Commander"},
		{"off at rest", supervisor.State{Phase: supervisor.Off, Run: none, Rest: true, RestKind: defaults.RestDefaults}, false, "", "Commander"},
		// The moment between the switch and the supervisor's answer: the
		// module is off already, the state still tells of the keyboard.
		{"switched off, the state not yet", trayRunning, false, "", "Commander"},
		{"shown", trayRunning, true, "", "Commander: SC"},
		{"shown, with a battery", trayRunning, true, part, "Commander: SC · G703 95%"},
		{"shown, not connected", trayWaiting, true, "", "Commander: KB7 not connected"},
		{"shown, at rest", trayResting, true, "", "Commander: KB7 on default settings"},
	}
	for _, c := range cases {
		if got := tipShown(c.st, kb7Product, c.shown, c.part); got != c.want {
			t.Errorf("%s: tip %q, want %q", c.name, got, c.want)
		}
	}
	// Still within the tooltip's limit.
	long := ""
	for len(long) < 300 {
		long += " · Device 100%"
	}
	if got := tipShown(trayOff, kb7Product, false, long); units(got) != maxTip {
		t.Errorf("a long tip without the KB7 has %d units", units(got))
	}
}

// TestBatteryTrayWithoutTheKB7: the tooltip the tray gets follows the
// switch, also when only the batteries change afterward.
func TestBatteryTrayWithoutTheKB7(t *testing.T) {
	b, f := newTestBatteryTray("")
	b.attach(f)
	if f.lastTip() != "Commander: Profile 1" {
		t.Fatalf("tip %q", f.lastTip())
	}
	b.setState(trayOff, false)
	if f.lastTip() != "Commander" {
		t.Fatalf("off: tip %q", f.lastTip())
	}
	b.setLevels(levels(battery.Level{Percent: 95}, true))
	if f.lastTip() != "Commander · G703 95%" {
		t.Fatalf("off, a battery read: tip %q", f.lastTip())
	}
	b.setChoice("g703")
	b.setOwn(false)
	if f.lastTip() != "Commander · G703 95%" {
		t.Fatalf("off, the icon chosen: tip %q", f.lastTip())
	}
	b.setState(trayRunning, true)
	if f.lastTip() != "Commander: SC · G703 95%" {
		t.Fatalf("on again: tip %q", f.lastTip())
	}
}

// TestNoBalloonsIntoAndOutOfOff: the switch itself shows no balloon, in
// either direction, and a KB7 that the tray does not show has none at all.
func TestNoBalloonsIntoAndOutOfOff(t *testing.T) {
	changed := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Changed: true, ChangedBy: defaults.ChangedFound}
	offChanged := supervisor.State{Phase: supervisor.Off, Run: none, Changed: true, ChangedBy: defaults.ChangedFound}
	saved := supervisor.State{Phase: supervisor.Running, Run: none, Note: "2 pictures sent, 3 unchanged."}
	fresh := supervisor.State{Phase: supervisor.Running, Run: none}
	cases := []struct {
		name       string
		prev, next supervisor.State
		shown      bool
	}{
		// Into Off. The module is off by then, so the tray does not show
		// the KB7; the cases with shown set are the supervisor's Off
		// reaching the tray before that is known.
		{"running to off", trayRunning, trayOff, false},
		{"running to off, still shown", trayRunning, trayOff, true},
		{"not connected to off", trayWaiting, trayOff, true},
		{"failed to off", trayFailed, trayOff, true},
		{"at rest to off", trayResting, supervisor.State{Phase: supervisor.Off, Run: none, Rest: true}, true},
		{"after a save to off", saved, trayOff, true},
		{"changed to off", changed, offChanged, true},
		{"started off", supervisor.State{Phase: supervisor.Starting, Run: none}, trayOff, true},
		{"started off with the notice up", supervisor.State{Phase: supervisor.Starting, Run: none}, offChanged, true},
		// Out of Off: the reload that looks for the keyboard again.
		{"off to running", trayOff, fresh, true},
		{"off to running, its first status", trayOff, trayRunning, true},
		{"off to not connected", trayOff, trayWaiting, true},
		{"off to at rest", supervisor.State{Phase: supervisor.Off, Run: none, Rest: true}, trayResting, true},
		{"off to running with the notice still up", offChanged, changed, true},
		{"off to running, not shown yet", trayOff, fresh, false},
		// Never seen, or switched off while the state still tells of it:
		// nothing of what would show with the KB7.
		{"never seen: fails", trayWaiting, trayFailed, false},
		{"never seen: reloaded", fresh, fresh, false},
		{"never seen: a save starts", trayWaiting, trayApplying, false},
		{"never seen: a save ends", trayApplying, saved, false},
		{"never seen: does not answer", trayWaiting, supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: run.WaitReplug}}, false},
		{"never seen: changed", trayRunning, changed, false},
	}
	for _, c := range cases {
		if got := balloonsShown(kb7Product, c.prev, c.next, c.shown); len(got) != 0 {
			t.Errorf("%s: balloons %+v, want none", c.name, got)
		}
	}
	// With the KB7 shown the balloons are those of balloonsFor.
	for _, c := range []struct{ prev, next supervisor.State }{
		{trayRunning, trayFailed},
		{trayRunning, trayApplying},
		{trayApplying, saved},
		{trayRunning, changed},
		{trayRunning, fresh},
		// Switched on with a configuration that does not load.
		{trayOff, trayFailed},
	} {
		want := balloonsFor(kb7Product, c.prev, c.next)
		if len(want) == 0 {
			t.Fatalf("%+v to %+v has no balloon to compare with", c.prev, c.next)
		}
		if got := balloonsShown(kb7Product, c.prev, c.next, true); !reflect.DeepEqual(got, want) {
			t.Errorf("%+v to %+v: balloons %+v, want %+v", c.prev, c.next, got, want)
		}
	}
}

// TestKB7MenuItems: "Save to the KB7" shows with the KB7, "Restore Commander
// settings" with the KB7 at rest. The rest alone does not show it: it stays
// in the state while the KB7 is switched off.
func TestKB7MenuItems(t *testing.T) {
	offAtRest := supervisor.State{Phase: supervisor.Off, Run: none, Rest: true, RestKind: defaults.RestDefaults}
	cases := []struct {
		name          string
		st            supervisor.State
		shown         bool
		save, restore bool
	}{
		{"shown, in use", trayRunning, true, true, false},
		{"shown, not connected", trayWaiting, true, true, false},
		{"shown, at rest", trayResting, true, true, true},
		{"off", trayOff, false, false, false},
		{"off at rest", offAtRest, false, false, false},
		{"never seen", trayWaiting, false, false, false},
		{"never seen, at rest in the folder", trayResting, false, false, false},
	}
	for _, c := range cases {
		if save, restore := kb7Items(c.st, c.shown); save != c.save || restore != c.restore {
			t.Errorf("%s: save %v, restore %v, want %v and %v", c.name, save, restore, c.save, c.restore)
		}
	}
}
