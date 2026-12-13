// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// TestUnplugTextFor: the advice to unplug the KB7 names it by the rule of
// module.DeviceName, byte for byte the tray's notification title before it
// came from here.
func TestUnplugTextFor(t *testing.T) {
	if got := UnplugTextFor(kb7ProductName); got != "Unplug the KB7 and plug it back in." {
		t.Errorf("KB7: %q", got)
	}
	if got := UnplugTextFor(myBoard); got != "Unplug My board and plug it back in." {
		t.Errorf("My board: %q", got)
	}
}

// TestUnplugAdviceInTheState: while the KB7's error is one that unplugging it
// solves, the window's state carries the advice, with the KB7 named as it is
// named now, until the KB7 is in use again; a state without that error ends
// it, so the next such error is advised again. Any other error has none.
func TestUnplugAdviceInTheState(t *testing.T) {
	s, reg, _ := kb7Service(t, writeFolder(t))
	upload := "Could not save to the KB7. Apply: keyboard: the picture upload was interrupted."
	away := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: -1, Waiting: "keyboard"}, Err: upload, ErrUnplug: true}
	failed := supervisor.State{Phase: supervisor.Failed, Run: run.Status{Profile: -1}, Err: upload, ErrUnplug: true}
	inUse := away
	inUse.Run = run.Status{Profile: 0}
	other := away
	other.Err, other.ErrUnplug = "Could not save to the KB7. Apply: profile 2: no free picture slot.", false
	plain := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 0}}
	advice := func(st supervisor.State) string {
		t.Helper()
		s.SetState(st)
		return s.state(st).Keyboard.Unplug
	}
	steps := []struct {
		name string
		st   supervisor.State
		want string
	}{
		{"the KB7 away", away, "Unplug the KB7 and plug it back in."},
		{"no loop", failed, "Unplug the KB7 and plug it back in."},
		{"another error", other, ""},
		{"the error again", away, "Unplug the KB7 and plug it back in."},
		{"the KB7 in use", inUse, ""},
		{"away after it was in use", away, ""},
		{"no error", plain, ""},
		{"a new error", away, "Unplug the KB7 and plug it back in."},
	}
	for _, c := range steps {
		if got := advice(c.st); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if err := reg.Rename("kb7", "My board"); err != nil {
		t.Fatal(err)
	}
	if got := advice(away); got != "Unplug My board and plug it back in." {
		t.Errorf("renamed: %q", got)
	}
	// In the state call's JSON, and left out without the advice.
	kb := call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["unplug"] != "Unplug My board and plug it back in." {
		t.Errorf("state call: keyboard %v", kb)
	}
	s.SetState(plain)
	if kb := call(t, s, "state", "")["keyboard"].(map[string]any); kb["unplug"] != nil {
		t.Errorf("without the error: keyboard %v", kb)
	}
}
