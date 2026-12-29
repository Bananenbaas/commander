// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func usedFolder(t *testing.T) string {
	return filesFolder(t, map[string]string{
		"kb7-1.toml":            "profile = 0\nname = \"Desk\"\n",
		"kb7-2.toml":            "profile = 1\nname = \"Games\"\n",
		"profiles/desktop.toml": "name = \"Desktop\"\n\n[devices]\nkb7 = 1\n",
		"profiles/sc.toml":      "name = \"Star Citizen\"\nprogram = \"StarCitizen.exe\"\n\n[devices]\nkb7 = 1\n",
	})
}

func TestRenameShowsOnTheKB7Profile(t *testing.T) {
	dir := gamesFolder(t)
	rewrite(t, dir)
	s, c := countingDeps(t, dir)
	m := call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"), "name": "Squadron", "program": "StarCitizen.exe", "kb7": 1}))
	if m["ok"] != true || m["change"] != "apply" || c.apply != 1 {
		t.Fatalf("rename: %v apply %d", m, c.apply)
	}
	if got := kb7Names(t, s); got[1] != "Squadron" {
		t.Errorf("the names on the KB7: %v", got)
	}
	m = call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"), "name": "Squadron", "shortName": "\u00c9", "program": "StarCitizen.exe", "kb7": 1}))
	want := map[string]any{"ok": false, "field": "shortName", "error": "The keyboard can only show plain letters, digits, and symbols (no accents or emoji)."}
	if !reflect.DeepEqual(m, want) || c.apply != 1 {
		t.Errorf("short name: %v", m)
	}
	m = call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"), "name": "Squadron", "program": "StarCitizen.exe", "kb7": 0}))
	if m["ok"] != false || m["error"] != "Desktop uses this profile; choose another profile there first." {
		t.Errorf("taken: %v", m)
	}
}

func kb7Names(t *testing.T, s *Service) map[float64]any {
	t.Helper()
	names := map[float64]any{}
	for _, p := range call(t, s, "state", "")["profiles"].([]any) {
		names[p.(map[string]any)["number"].(float64)] = p.(map[string]any)["name"]
	}
	return names
}

func TestNewProfileWithEveryPlaceInUse(t *testing.T) {
	files := map[string]string{}
	for n := range 5 {
		files[string(rune('a'+n))+".toml"] = "profile = " + string(rune('0'+n)) + "\n"
	}
	s, _ := countingDeps(t, filesFolder(t, files))
	if m := call(t, s, "newProfile", ""); m["ok"] != false || m["error"] != "All 5 profiles on the KB7 are in use." {
		t.Errorf("sixth: %v", m)
	}
}

func TestDuplicateWithEverestOff(t *testing.T) {
	dir := filesFolder(t, map[string]string{
		"profiles/sc.toml":                 "name = 'Star Citizen'\n",
		"devices/everest/profiles/sc.toml": "[lighting",
	})
	s, _ := countingDeps(t, dir)
	got := call(t, s, "duplicateGameProfile", `{"id":"profiles/sc.toml"}`)
	if got["ok"] != true {
		t.Fatal(got)
	}
}

func TestDuplicateGameProfile(t *testing.T) {
	dir := usedFolder(t)
	s, c := countingDeps(t, dir)
	m := call(t, s, "duplicateGameProfile", `{"id":"desktop"}`)
	if m["ok"] != true || m["id"] != "profiles/desktop-copy.toml" || m["change"] != "apply" || c.apply != 1 || c.reload != 0 {
		t.Fatalf("duplicate: %v apply %d reload %d", m, c.apply, c.reload)
	}
	if m["version"] != versionOf(t, dir, "profiles/desktop-copy.toml") {
		t.Errorf("version %v", m["version"])
	}
	if got := kb7Names(t, s); got[2] != "Desktop copy" {
		t.Errorf("the names on the KB7: %v", got)
	}
	m = call(t, s, "duplicateGameProfile", `{"id":"profiles/sc.toml"}`)
	if m["ok"] != true || m["change"] != "reload" || c.reload != 1 {
		t.Errorf("a game profile off the KB7: %v reload %d", m, c.reload)
	}
	if got := call(t, s, "gameProfile", `{"id":"profiles/star-citizen-copy.toml"}`); got["program"] != "" || got["kb7"] != nil || got["name"] != "Star Citizen copy" {
		t.Errorf("its copy: %v", got)
	}
	m = call(t, s, "duplicateGameProfile", `{"id":"profiles/gone.toml"}`)
	if want := map[string]any{"ok": false, "changed": true, "error": gameChangedText}; !reflect.DeepEqual(m, want) {
		t.Errorf("one that is gone: %v", m)
	}
	if _, err := s.Handle(context.Background(), "duplicateGameProfile", json.RawMessage("x")); err == nil {
		t.Error("bad arguments: no error")
	}
}
