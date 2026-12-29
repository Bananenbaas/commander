// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func placesFolder(t *testing.T) string {
	return filesFolder(t, map[string]string{
		"profiles/desktop.toml":             "name = \"Desktop\"\n\n[devices]\nkb7 = 0\n",
		"profiles/sc.toml":                  "name = \"Star Citizen\"\nprogram = \"StarCitizen.exe\"\n\n[devices]\nkb7 = 1\n",
		"profiles/elite.toml":               "name = \"Elite Dangerous\"\nprogram = \"Elite.exe\"\norder = 2\n\n[devices]\nkb7 = 2\n",
		"devices/kb7/profiles/desktop.toml": "",
		"devices/kb7/profiles/sc.toml":      "",
		"devices/kb7/profiles/elite.toml":   "",
	})
}

func placesNow(t *testing.T, s *Service) string {
	t.Helper()
	version, _ := call(t, s, "state", "")["kb7"].(map[string]any)["placesVersion"].(string)
	if version == "" {
		t.Fatal("the state has no version of the places")
	}
	return version
}

func moving(t *testing.T, version string, places ...map[string]any) string {
	return argsOf(t, map[string]any{"device": "kb7", "version": version, "places": places})
}

func TestSaveProfilePlaces(t *testing.T) {
	s, c := countingDeps(t, placesFolder(t))
	version := placesNow(t, s)
	swap := moving(t, version, map[string]any{"id": "desktop", "place": 2}, map[string]any{"id": "profiles/elite.toml", "place": 0})
	m := call(t, s, "saveProfilePlaces", swap)
	if m["ok"] != true || m["change"] != "apply" || c.apply != 1 || c.reload != 0 {
		t.Fatalf("the move: %v, apply %d, reload %d", m, c.apply, c.reload)
	}
	if got, want := kb7Names(t, s), (map[float64]any{0: "Elite Dangerous", 1: "Star Citizen", 2: "Desktop"}); !reflect.DeepEqual(got, want) {
		t.Errorf("the names on the KB7: %v, want %v", got, want)
	}
	st := call(t, s, "state", "")
	if d := st["desktop"].(map[string]any); d["kb7"] != float64(2) {
		t.Errorf("the default profile: %v", d)
	}
	if m["version"] != placesNow(t, s) || m["version"] == version {
		t.Errorf("version %v, the state has %v", m["version"], placesNow(t, s))
	}

	m = call(t, s, "saveProfilePlaces", swap)
	want := map[string]any{"ok": false, "changed": true, "error": "The profiles on the KB7 were changed outside Commander since you moved them."}
	if !reflect.DeepEqual(m, want) || c.apply != 1 {
		t.Errorf("an old version: %v, apply %d", m, c.apply)
	}
	for _, args := range []string{
		moving(t, placesNow(t, s), map[string]any{"id": "desktop", "place": -1}),
		moving(t, placesNow(t, s), map[string]any{"id": "desktop", "place": 256}),
		moving(t, placesNow(t, s), map[string]any{"id": "desktop", "place": 3}, map[string]any{"id": "desktop", "place": 4}),
		argsOf(t, map[string]any{"device": "g703", "version": "", "places": []any{}}),
		`[]`,
	} {
		if _, err := s.Handle(context.Background(), "saveProfilePlaces", json.RawMessage(args)); err == nil {
			t.Errorf("%s: no error", args)
		}
	}
	if m := call(t, s, "saveProfilePlaces", moving(t, placesNow(t, s), map[string]any{"id": "desktop", "place": 5})); m["ok"] != false {
		t.Errorf("a sixth place: %v", m)
	}
}

func TestPlacesOfOneBatchAreOneApply(t *testing.T) {
	s, c := countingDeps(t, placesFolder(t))
	call(t, s, "saveBegin", "")
	m := call(t, s, "saveProfilePlaces", moving(t, placesNow(t, s), map[string]any{"id": "profiles/sc.toml", "place": 4}))
	if m["ok"] != true || c.apply != 0 {
		t.Fatalf("in the batch: %v, apply %d", m, c.apply)
	}
	call(t, s, "saveEnd", "")
	if c.apply != 1 {
		t.Errorf("apply %d after the batch", c.apply)
	}
}

func TestSaveProfilePlacesWithoutTheKB7(t *testing.T) {
	s, _ := countingDeps(t, placesFolder(t))
	args := moving(t, placesNow(t, s), map[string]any{"id": "desktop", "place": 3})
	s.SetState(supervisor.State{Phase: supervisor.Off})
	if _, err := s.Handle(context.Background(), "saveProfilePlaces", json.RawMessage(args)); err == nil || err.Error() != "saveProfilePlaces: the KB7 is not available" {
		t.Errorf("err = %v", err)
	}
}

func TestNewProfileOnAPlace(t *testing.T) {
	s, c := countingDeps(t, placesFolder(t))
	m := call(t, s, "newProfile", `{"place":4}`)
	if m["ok"] != true || m["newProfile"] != float64(4) || c.apply != 1 {
		t.Fatalf("on place 4: %v", m)
	}
	if got := kb7Names(t, s); got[4] != "Profile 5" {
		t.Errorf("the names on the KB7: %v", got)
	}
	if m := call(t, s, "newProfile", `{"place":4}`); m["ok"] != false || m["error"] != "Profile 5 on the KB7 is in use now." {
		t.Errorf("on a place in use: %v", m)
	}
	for _, args := range []string{`{"place":5}`, `{"place":-1}`, `[]`} {
		if _, err := s.Handle(context.Background(), "newProfile", json.RawMessage(args)); err == nil {
			t.Errorf("%s: no error", args)
		}
	}
}

func TestStateHasTheNamesOnTheKeyboard(t *testing.T) {
	s, _ := countingDeps(t, placesFolder(t))
	names := func(st supervisor.State) any {
		s.SetState(st)
		return call(t, s, "state", "")["keyboard"].(map[string]any)["names"]
	}
	st := running
	st.Run.Names = [5]string{"Desktop", "SC", "Elite", "DEFAULT 04", "DEFAULT 05"}
	if got, want := names(st), []any{"Desktop", "SC", "Elite", "DEFAULT 04", "DEFAULT 05"}; !reflect.DeepEqual(got, want) {
		t.Errorf("names %v, want %v", got, want)
	}
	if got := names(running); got != nil {
		t.Errorf("names that weren't read: %v", got)
	}
	st.Run.Waiting = "keyboard"
	if got := names(st); got != nil {
		t.Errorf("names while it isn't connected: %v", got)
	}
}
