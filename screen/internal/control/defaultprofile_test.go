// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSetDefaultProfile: setDefaultProfile makes a game profile the default profile.
// The window then finds it under "desktop" and by its file, the state names
// it as Desktop was named, and Desktop is an ordinary game profile that can
// be deleted. The default profile cannot.
func TestSetDefaultProfile(t *testing.T) {
	dir := gamesFolder(t)
	rewrite(t, dir)
	s, c := countingDeps(t, dir)

	m := call(t, s, "setDefaultProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": "stale"}))
	if m["ok"] != false || m["changed"] != true || c.reload != 0 {
		t.Fatalf("stale: %v reload %d", m, c.reload)
	}
	m = call(t, s, "setDefaultProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml")}))
	if m["ok"] != true || m["change"] != "reload" || c.reload != 1 || c.apply != 0 {
		t.Fatalf("answer: %v reload %d apply %d", m, c.reload, c.apply)
	}

	st := call(t, s, "state", "")
	if d := st["desktop"].(map[string]any); d["name"] != "Star Citizen" || d["kb7"] != float64(1) {
		t.Errorf("state desktop: %v", d)
	}
	games := st["games"].([]any)
	if len(games) != 1 || games[0].(map[string]any)["id"] != "profiles/desktop.toml" || games[0].(map[string]any)["name"] != "Desktop" {
		t.Errorf("state games: %v", games)
	}
	for _, id := range []string{"desktop", "profiles/sc.toml"} {
		g := call(t, s, "gameProfile", argsOf(t, map[string]any{"id": id}))
		if g["id"] != "desktop" || g["desktop"] != true || g["name"] != "Star Citizen" || g["program"] != "" || g["file"] != "profiles/sc.toml" {
			t.Errorf("%s: %v", id, g)
		}
	}
	g := call(t, s, "gameProfile", `{"id":"profiles/desktop.toml"}`)
	if g["id"] != "profiles/desktop.toml" || g["desktop"] != false || g["name"] != "Desktop" || g["kb7"] != float64(0) {
		t.Errorf("Desktop: %v", g)
	}

	m = call(t, s, "deleteGameProfile", `{"id":"desktop","version":""}`)
	if m["ok"] != false || m["error"] != "Star Citizen can't be deleted." {
		t.Errorf("delete the default profile: %v", m)
	}
	m = call(t, s, "deleteGameProfile", argsOf(t, map[string]any{"id": "profiles/desktop.toml", "version": versionOf(t, dir, "profiles/desktop.toml")}))
	if m["ok"] != true {
		t.Fatalf("delete Desktop: %v", m)
	}
	if _, err := os.Stat(filepath.Join(dir, "profiles", "desktop.toml")); !os.IsNotExist(err) {
		t.Errorf("profiles/desktop.toml is still there: %v", err)
	}
	if d := call(t, s, "state", "")["desktop"].(map[string]any); d["name"] != "Star Citizen" {
		t.Errorf("state desktop after the delete: %v", d)
	}
}

// TestDisplayPadShowsTheDefaultProfile: the DisplayPad's buttons under
// "desktop" are the default profile's, and a game profile without buttons of
// its own shows the default profile's, not Desktop's.
func TestDisplayPadShowsTheDefaultProfile(t *testing.T) {
	s, _ := padService(t)
	dir := s.d.Dir
	saver := func(profile, buttons string) {
		t.Helper()
		m := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"`+profile+`"}`)
		res := call(t, s, "saveDeviceProfile", `{"device":"displaypad","profile":"`+profile+`","version":"`+m["version"].(string)+`","buttons":[`+buttons+`]}`)
		if res["ok"] != true {
			t.Fatalf("save: %v", res)
		}
	}
	saver("desktop", `{"page":1,"position":0,"title":"Map","steps":[{"keys":["M"]}]}`)
	rewrite(t, dir)
	m := call(t, s, "setDefaultProfile", argsOf(t, map[string]any{"id": "profiles/sc.toml", "version": versionOf(t, dir, "profiles/sc.toml")}))
	if m["ok"] != true {
		t.Fatalf("setDefaultProfile: %v", m)
	}
	if m := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"desktop"}`); m["file"] != "devices/displaypad/profiles/sc.toml" {
		t.Fatalf("the default profile's buttons: %v", m)
	}
	if m := call(t, s, "deviceProfile", `{"device":"displaypad","profile":"profiles/desktop.toml"}`); m["file"] != "devices/displaypad/profiles/desktop.toml" || len(m["buttons"].([]any)) != 1 {
		t.Fatalf("Desktop's buttons: %v", m)
	}
	// Desktop has buttons of its own; the default profile and a new game
	// profile have none.
	if g := call(t, s, "gameProfile", `{"id":"profiles/desktop.toml"}`); g["displaypad"] != "own" {
		t.Errorf("Desktop: %v", g["displaypad"])
	}
	if g := call(t, s, "gameProfile", `{"id":""}`); g["displaypad"] != "desktop-none" {
		t.Errorf("a new game profile: %v", g["displaypad"])
	}
	saver("desktop", `{"page":1,"position":3,"title":"Gear","steps":[{"keys":["N"]}]}`)
	if g := call(t, s, "gameProfile", `{"id":""}`); g["displaypad"] != "desktop" {
		t.Errorf("a new game profile, the default profile with buttons: %v", g["displaypad"])
	}
	if g := call(t, s, "gameProfile", `{"id":"desktop"}`); g["displaypad"] != nil {
		t.Errorf("the default profile: %v", g["displaypad"])
	}
}
