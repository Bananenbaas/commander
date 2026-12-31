// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

func serviceOf(t *testing.T, r *rig) *control.Service {
	t.Helper()
	return control.New(control.Deps{
		Dir: r.dir, Modules: r.reg, Logf: r.logf, Load: layout.Load, MissingFile: r.d.Missing,
		Autostart: func() (bool, error) { return false, nil }, CheckUpdates: func() (bool, error) { return false, nil },
		Theme: func() (string, error) { return "", nil }, Offered: func() (string, string, bool) { return "", "", false },
		DefaultsInfo: func() (defaults.Info, bool, error) { return defaults.Info{}, false, nil },
	})
}

func entryOf(t *testing.T, s *control.Service) (entry, page map[string]any) {
	t.Helper()
	got, err := s.Handle(context.Background(), "state", nil)
	if err != nil {
		t.Fatal(err)
	}
	text, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Devices []map[string]any
		Units   map[string]map[string]any
	}
	if err := json.Unmarshal(text, &st); err != nil {
		t.Fatal(err)
	}
	for _, d := range st.Devices {
		if d["id"] == keyboardID {
			return d, st.Units[keyboardID]
		}
	}
	return nil, nil
}

func TestWhatThePageSaysOfEachState(t *testing.T) {
	lines := func(s ...any) []any { return s }
	cant := map[string]any{"failed": true, "status": "error"}
	away := map[string]any{"status": "not connected"}
	synapse := map[string]any{"held": true, "status": "not connected",
		"heldLines": lines("Razer Synapse is controlling the Toy keyboard.", "Close Razer Synapse to use the Toy keyboard in Commander."),
		"heldHelp":  map[string]any{"name": "About Razer Synapse", "text": "Razer Synapse keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit."}}
	works := map[string]any{"connected": true, "status": "connected", "tone": "ok"}
	wants := map[string]map[string]any{
		"ready ": works, "ready firmware": works,
		"held maker_software": synapse, "held maker_software windows_lighting": synapse, "held windows_lighting maker_software": synapse,
		"held windows_lighting": {"held": true, "status": "not connected",
			"heldLines": lines("Windows Dynamic Lighting is controlling the Toy keyboard.", "Turn off Dynamic Lighting in Windows Settings to use the Toy keyboard in Commander."),
			"heldHelp":  map[string]any{"name": "About Dynamic Lighting", "text": `In Windows Settings, open Personalization, then Dynamic Lighting, and turn off "Use Dynamic Lighting on my devices".`}},
		"held ": cant, "refused ": cant, "refused two_alike": cant, "refused shape": cant, "failed ": cant,
		"silent ": {"unanswered": true, "status": "not responding"},
		"refused not_identified": {"unanswered": true, "status": "not responding",
			"refused": lines("The Toy keyboard isn't responding.", "Unplug the Toy keyboard and plug it back in.")},
		"opening ": away, "paused ": away, "stopping ": away, "still_stopping ": away, "closed ": away,
	}
	r := newRig(t)
	r.p.Close()
	s := serviceOf(t, r)
	t.Cleanup(s.Close)
	r.reg.Start(context.Background(), r.host)
	t.Cleanup(func() { r.reg.Stop(module.StopWait) })
	for _, row := range hearing {
		name := string(row.state) + " " + row.reasons
		p := &pretend{life: module.Running, run: 1, units: map[guest.Unit]guest.Found{"u1": theKeyboard}}
		firmware := "1.5"
		first := says(row.state, row.reasons)
		first.Firmware = &firmware
		p.firsts = map[string]guest.Status{keyboardID: first}
		u, _, err := layout.TakeUnit(unitOf(theKeyboard))
		if err != nil {
			t.Fatal(err)
		}
		if err := r.d.units.Found(u, &link{p: p, at: guest.Place{Run: 1, Unit: "u1"}, name: u.Name, logf: r.logf}); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"id": keyboardID, "name": "Toy keyboard", "known": true, "connected": false, "tone": "warm"}
		for key, value := range wants[name] {
			want[key] = value
		}
		if wants[name] == nil {
			t.Errorf("%q has no row here", name)
			continue
		}
		var entry, page map[string]any
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			p.mu.Lock()
			isHeard := len(p.uses) == 1
			p.mu.Unlock()
			if entry, page = entryOf(t, s); isHeard && reflect.DeepEqual(entry, want) {
				break
			}
		}
		if !reflect.DeepEqual(entry, want) {
			t.Errorf("%s: %v\nwant %v", name, entry, want)
		}
		if isRead := name == "ready firmware"; isRead != (page["readOnly"] == true) || isRead != (page["firmware"] == firmware) {
			t.Errorf("%s: the page %v", name, page)
		}
	}
}
