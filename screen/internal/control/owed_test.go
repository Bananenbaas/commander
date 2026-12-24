// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// The state tells the window that a save did not reach the KB7, why, and
// how many saves asked for failed; at rest nothing is owed. Nothing of it is
// there while nothing is owed or failed.
func TestStateCarriesTheOwedSave(t *testing.T) {
	s := newService(t, (&fake{}).deps(writeFolder(t)))
	s.SetState(running)
	kb := call(t, s, "state", "")["keyboard"].(map[string]any)
	for _, key := range []string{"owed", "saveError", "noAnswer", "notConnected", "unsupported", "saveFails"} {
		if _, ok := kb[key]; ok {
			t.Errorf("running: keyboard has %s: %v, want it left out", key, kb)
		}
	}

	st := supervisor.State{Phase: supervisor.Running, Run: run.Status{Profile: 1}, Owed: true,
		SaveErr: "keyboard: waiting for the redraw request: device: timed out", NoAnswer: true, SaveFails: 2}
	s.SetState(st)
	kb = call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["owed"] != true || kb["noAnswer"] != true || kb["saveFails"] != float64(2) || kb["saveError"] != st.SaveErr {
		t.Errorf("owed: keyboard %v, want the owed save with why and the count", kb)
	}
	if _, ok := kb["notConnected"]; ok {
		t.Errorf("not responding: keyboard %v has notConnected", kb)
	}
	st.SaveErr, st.NoAnswer, st.NotConnected = "The KB7 isn't connected.", false, true
	s.SetState(st)
	kb = call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["notConnected"] != true || kb["saveError"] != st.SaveErr {
		t.Errorf("not connected: keyboard %v, want notConnected with why", kb)
	}

	if _, ok := kb["unsupported"]; ok {
		t.Errorf("not connected: keyboard %v has unsupported", kb)
	}
	st.SaveErr, st.Unsupported = "Commander doesn't support the KB7's firmware yet.", true
	s.SetState(st)
	kb = call(t, s, "state", "")["keyboard"].(map[string]any)
	if kb["unsupported"] != true || kb["saveError"] != st.SaveErr {
		t.Errorf("unsupported firmware: keyboard %v, want unsupported with why", kb)
	}

	st.Rest, st.Phase = true, supervisor.Resting
	s.SetState(st)
	kb = call(t, s, "state", "")["keyboard"].(map[string]any)
	if _, ok := kb["owed"]; ok || kb["saveFails"] != float64(2) {
		t.Errorf("at rest: keyboard %v, want nothing owed and the count kept", kb)
	}
}

// Try again hands the tray's Save to the KB7 to Commander: no reload of the
// other devices, and not available without the function.
func TestSaveToKB7Call(t *testing.T) {
	asked := 0
	d := (&fake{}).deps(writeFolder(t))
	d.SaveToKB7 = func() { asked++ }
	c := &counts{}
	d.Reload = func() { c.reload++ }
	d.Apply = func() { c.apply++ }
	s := newService(t, d)
	s.SetState(running)
	if got := call(t, s, "saveToKB7", `{"device":"kb7"}`); !reflect.DeepEqual(got, map[string]any{"ok": true}) || asked != 1 {
		t.Errorf("got %v, asked %d, want ok and one request", got, asked)
	}
	if *c != (counts{}) {
		t.Errorf("%+v, want no reload and no apply of a save", *c)
	}

	d = (&fake{}).deps(writeFolder(t))
	s = newService(t, d)
	s.SetState(running)
	if got := call(t, s, "saveToKB7", ""); !reflect.DeepEqual(got, map[string]any{"ok": false, "error": "Not available."}) {
		t.Errorf("without the function: got %v", got)
	}
}
