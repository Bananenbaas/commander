// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/store"
)

// usedFolder has Desktop and Star Citizen on profile 1 and nothing on
// profile 0.
func usedFolder(t *testing.T) string {
	return filesFolder(t, map[string]string{
		"kb7-1.toml":            "profile = 0\nname = \"Desk\"\n",
		"kb7-2.toml":            "profile = 1\nname = \"Games\"\n",
		"profiles/desktop.toml": "name = \"Desktop\"\n\n[devices]\nkb7 = 1\n",
		"profiles/sc.toml":      "name = \"Star Citizen\"\nprogram = \"StarCitizen.exe\"\n\n[devices]\nkb7 = 1\n",
	})
}

// kb7Version is the version of the KB7 file of profile slot as the window
// gets it.
func kb7Version(t *testing.T, dir string, slot byte) string {
	t.Helper()
	_, data, err := store.LayoutFile(dir, slot)
	if err != nil {
		t.Fatal(err)
	}
	return store.Version(data)
}

// usedFolder shares a profile, so the window shows it as its first save
// writes it: Desktop keeps profile 1 (with the short name Games, the name
// the KB7 showed), Star Citizen goes off the KB7, and the layout of profile 0
// that no game profile used becomes the game profile Desk.
func TestProfileInfo(t *testing.T) {
	dir := usedFolder(t)
	s, _ := countingDeps(t, dir)
	m := call(t, s, "profileInfo", `{"profile":1}`)
	want := map[string]any{
		"profile": float64(1), "name": "Desktop", "version": kb7Version(t, dir, 1),
		"usedBy": []any{"Desktop"}, "canDuplicate": true,
	}
	if !reflect.DeepEqual(m, want) {
		t.Errorf("got  %v\nwant %v", m, want)
	}
	m = call(t, s, "profileInfo", `{"profile":0}`)
	if !reflect.DeepEqual(m["usedBy"], []any{"Desk"}) || m["name"] != "Desk" {
		t.Errorf("profile 0: %v", m)
	}
	off := false
	for _, g := range call(t, s, "state", "")["games"].([]any) {
		g := g.(map[string]any)
		off = off || g["name"] == "Star Citizen" && g["kb7"] == nil
	}
	if !off {
		t.Error("Star Citizen is not a game profile off the KB7")
	}

	// Desktop without a file of its own is on the lowest profile no game uses.
	if err := os.Remove(filepath.Join(dir, "profiles", "desktop.toml")); err != nil {
		t.Fatal(err)
	}
	if m := call(t, s, "profileInfo", `{"profile":0}`); !reflect.DeepEqual(m["usedBy"], []any{"Desktop"}) {
		t.Errorf("profile 0 without desktop.toml: %v", m)
	}
	for _, args := range []string{`{"profile":2}`, `{"profile":3}`, `{"profile":5}`, `{"profile":-1}`, `{}`, `x`} {
		if _, err := s.Handle(context.Background(), "profileInfo", json.RawMessage(args)); err == nil {
			t.Errorf("%s: no error", args)
		}
	}
}
func TestProfileInfoFull(t *testing.T) {
	files := map[string]string{}
	for n := range 5 {
		files[string(rune('a'+n))+".toml"] = "profile = " + string(rune('0'+n)) + "\n"
	}
	s, _ := countingDeps(t, filesFolder(t, files))
	if m := call(t, s, "profileInfo", `{"profile":4}`); m["canDuplicate"] != false {
		t.Errorf("five layouts: %v", m)
	}
	m := call(t, s, "duplicateProfile", `{"profile":4}`)
	if m["ok"] != false || m["error"] != "The KB7 has five profiles and all five are in use." {
		t.Errorf("sixth: %v", m)
	}
}

// The name of a KB7 profile is that of its game profile: a rename shows on
// the KB7 page and is sent to the keyboard.
func TestRenameShowsOnTheKB7Profile(t *testing.T) {
	dir := gamesFolder(t)
	rewrite(t, dir)
	s, c := countingDeps(t, dir)
	m := call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"), "name": "Squadron", "program": "StarCitizen.exe", "kb7": 1}))
	if m["ok"] != true || m["change"] != "apply" || c.apply != 1 {
		t.Fatalf("rename: %v apply %d", m, c.apply)
	}
	if got := call(t, s, "profileInfo", `{"profile":1}`); got["name"] != "Squadron" || !reflect.DeepEqual(got["usedBy"], []any{"Squadron"}) {
		t.Errorf("profile 1: %v", got)
	}
	// A short name the keyboard cannot show is refused at its field.
	m = call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"), "name": "Squadron", "shortName": "\u00c9", "program": "StarCitizen.exe", "kb7": 1}))
	want := map[string]any{"ok": false, "field": "shortName", "error": "The keyboard can only show plain letters, digits and symbols (no accents or emoji)."}
	if !reflect.DeepEqual(m, want) || c.apply != 1 {
		t.Errorf("short name: %v", m)
	}
	// A profile held by another game profile is refused.
	m = call(t, s, "saveGameProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml"), "name": "Squadron", "program": "StarCitizen.exe", "kb7": 0}))
	if m["ok"] != false || m["error"] != "Desktop uses this profile; choose another profile there first." {
		t.Errorf("taken: %v", m)
	}
}

func TestDuplicateProfile(t *testing.T) {
	dir := usedFolder(t)
	s, c := countingDeps(t, dir)
	m := call(t, s, "duplicateProfile", `{"profile":1}`)
	if m["ok"] != true || m["newProfile"] != float64(2) || m["change"] != "apply" || c.apply != 1 || c.reload != 0 {
		t.Fatalf("duplicate: %v apply %d reload %d", m, c.apply, c.reload)
	}
	if got := call(t, s, "profileInfo", `{"profile":2}`); got["name"] != "Desktop copy" || !reflect.DeepEqual(got["usedBy"], []any{"Desktop copy"}) {
		t.Errorf("copy: %v", got)
	}
	if _, err := s.Handle(context.Background(), "duplicateProfile", json.RawMessage(`{"profile":9}`)); err == nil {
		t.Error("profile 9: no error")
	}
}

func TestDeleteProfile(t *testing.T) {
	dir := usedFolder(t)
	s, c := countingDeps(t, dir)
	m := call(t, s, "deleteProfile", argsOf(t, map[string]any{"profile": 1, "version": kb7Version(t, dir, 1)}))
	want := map[string]any{"ok": false, "error": "Desktop uses this profile; choose another profile there first."}
	if !reflect.DeepEqual(m, want) || c.apply != 0 || c.reload != 0 {
		t.Errorf("used: %v apply %d reload %d", m, c.apply, c.reload)
	}
	m = call(t, s, "deleteProfile", `{"profile":0,"version":"stale"}`)
	if m["ok"] != false || m["changed"] != true {
		t.Errorf("stale: %v", m)
	}
	// Profile 0 belongs to a game profile without a program: both go.
	m = call(t, s, "deleteProfile", argsOf(t, map[string]any{"profile": 0, "version": kb7Version(t, dir, 0)}))
	if m["ok"] != true || m["change"] != "apply" || c.apply != 1 || c.reload != 0 {
		t.Fatalf("delete: %v apply %d reload %d", m, c.apply, c.reload)
	}
	for _, rel := range []string{"kb7-1.toml", "profiles/desk.toml", "devices/kb7/profiles/desk.toml"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still there: %v", rel, err)
		}
	}
	for _, g := range call(t, s, "state", "")["games"].([]any) {
		if g.(map[string]any)["name"] == "Desk" {
			t.Error("the game profile Desk is still there")
		}
	}
	// Without "files" its files are kept, for New to load again.
	want = map[string]any{"profiles": []any{map[string]any{"id": "desk", "name": "Desk"}}}
	if m := call(t, s, "keptGameProfiles", ""); !reflect.DeepEqual(m, want) {
		t.Errorf("kept: %v", m)
	}
}

// TestDeleteProfileFiles: "files" is handed to the store as a delete of a
// game profile does.
func TestDeleteProfileFiles(t *testing.T) {
	s, _ := countingDeps(t, usedFolder(t))
	orig := deleteLayout
	t.Cleanup(func() { deleteLayout = orig })
	var got []store.DeleteOpts
	deleteLayout = func(_ string, _ byte, _ string, o store.DeleteOpts) (store.Result, error) {
		got = append(got, o)
		return store.Result{Change: store.Apply}, nil
	}
	call(t, s, "deleteProfile", `{"profile":0,"version":"v"}`)
	call(t, s, "deleteProfile", `{"profile":0,"version":"v","files":true}`)
	if len(got) != 2 || got[0].Files || !got[1].Files {
		t.Errorf("opts = %+v", got)
	}
}

func TestDeleteProfileFailureAfterWriteReloads(t *testing.T) {
	s, c := countingDeps(t, usedFolder(t))
	orig := deleteLayout
	t.Cleanup(func() { deleteLayout = orig })
	deleteLayout = func(string, byte, string, store.DeleteOpts) (store.Result, error) {
		return store.Result{Written: true, Change: store.Apply}, errors.New("disk full")
	}
	m := call(t, s, "deleteProfile", `{"profile":0,"version":"v"}`)
	if m["ok"] != false || m["error"] != "disk full" || c.reload != 1 || c.apply != 0 {
		t.Errorf("partial write: %v reload %d apply %d", m, c.reload, c.apply)
	}
}

func TestProfileCallsNeedAVersion(t *testing.T) {
	s, c := countingDeps(t, usedFolder(t))
	for _, call := range []string{"deleteProfile"} {
		for _, args := range []string{`{"profile":0,"name":"X"}`, `{"profile":0,"version":"","name":"X"}`} {
			if _, err := s.Handle(context.Background(), call, json.RawMessage(args)); err == nil {
				t.Errorf("%s %s: no error", call, args)
			}
		}
	}
	if c.apply != 0 || c.reload != 0 {
		t.Errorf("apply %d reload %d", c.apply, c.reload)
	}
}
