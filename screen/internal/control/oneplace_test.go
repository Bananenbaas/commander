// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestTakeOffAndPutOn: a game profile is taken off the KB7 and put on again
// with saveGameProfile, as its page saves any change: kb7 null and then a
// free place. Each is an Apply; the answers say where the game profile is
// and how many places are in use, in the state too. Its KB7 file stays in
// between and comes back as it was.
func TestTakeOffAndPutOn(t *testing.T) {
	dir := gamesFolder(t)
	rewrite(t, dir)
	s, c := countingDeps(t, dir)
	kb7File := filepath.Join(dir, "devices", "kb7", "profiles", "sc.toml")
	before, err := os.ReadFile(kb7File)
	if err != nil {
		t.Fatal(err)
	}
	inUse := func(want float64) {
		t.Helper()
		k := call(t, s, "state", "")["kb7"].(map[string]any)
		if k["places"] != float64(5) || k["inUse"] != want {
			t.Errorf("state kb7 %v, want %v of 5 in use", k, want)
		}
	}
	inUse(2)

	m := call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"), "name": "Star Citizen", "program": "StarCitizen.exe", "kb7": nil}))
	if m["ok"] != true || m["change"] != "apply" || c.apply != 1 {
		t.Fatalf("take off: %v apply %d", m, c.apply)
	}
	g := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`)
	if g["kb7"] != nil || !reflect.DeepEqual(g["places"], wantPlaces(0)) {
		t.Errorf("off: kb7 %v places %v", g["kb7"], g["places"])
	}
	if after, err := os.ReadFile(kb7File); err != nil || string(after) != string(before) {
		t.Errorf("the KB7 file after the take off: %q %v", after, err)
	}
	inUse(1)

	m = call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": g["version"], "name": "Star Citizen", "program": "StarCitizen.exe", "kb7": 1}))
	if m["ok"] != true || m["change"] != "apply" || c.apply != 2 {
		t.Fatalf("put on: %v apply %d", m, c.apply)
	}
	if g := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`); g["kb7"] != float64(1) || !reflect.DeepEqual(g["places"], wantPlaces(0)) {
		t.Errorf("on: kb7 %v places %v", g["kb7"], g["places"])
	}
	if after, err := os.ReadFile(kb7File); err != nil || string(after) != string(before) {
		t.Errorf("the KB7 file after the put on: %q %v", after, err)
	}
	inUse(2)

	// The default profile cannot be taken off.
	m = call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "desktop", "version": versionOf(t, dir, "profiles/desktop.toml"), "name": "Desktop", "kb7": nil}))
	if m["ok"] != false || m["error"] != "Desktop needs a KB7 profile." || c.apply != 2 {
		t.Errorf("take off the default profile: %v", m)
	}
}

// TestNoPlacesWithoutTheKB7: while the KB7 is not in the window a game
// profile's page has no row for it, and the state no count.
func TestNoPlacesWithoutTheKB7(t *testing.T) {
	s, _, _ := kb7Service(t, gamesFolder(t), "kb7")
	if g := call(t, s, "gameProfile", `{"id":"profiles/sc.toml"}`); !reflect.DeepEqual(g["places"], []any{}) {
		t.Errorf("places %v", g["places"])
	}
	if k := call(t, s, "state", "")["kb7"].(map[string]any); k["places"] != float64(0) || k["inUse"] != float64(0) {
		t.Errorf("state kb7 %v", k)
	}
}
