// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tree writes files (paths relative to a new folder, slashes) and returns
// the folder.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const buttonTOML = `
[[button]]
page = 1
position = 0
title = "Go"
action = ["F1"]
`

// byProfile is a folder in the form of settings by profile.
func byProfile(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"profiles/desktop.toml":             "name = \"Desktop5\"\nshort_name = \"Desktop\"\n[devices]\nkb7 = 0\n",
		"profiles/sc.toml":                  "name = \"StarCitizen\"\nprogram = \"StarCitizen.exe\"\norder = 1\n[devices]\nkb7 = 1\n",
		"profiles/notes.toml":               "name = \"Notes\"\norder = 2\n[devices]\nkb7 = 3\n",
		"devices/kb7/profiles/desktop.toml": buttonTOML,
		"devices/kb7/profiles/sc.toml":      buttonTOML,
		"devices/kb7/profiles/notes.toml":   "",
	}
	for k, v := range extra {
		files[k] = v
	}
	return tree(t, files)
}

func TestLoadByProfile(t *testing.T) {
	dir := byProfile(t, nil)
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Legacy {
		t.Fatal("a folder with devices/kb7/profiles is not legacy")
	}
	if len(c.Profiles) != 3 {
		t.Fatalf("profiles: %+v", c.Profiles)
	}
	want := []struct {
		n    byte
		name string
		file string
	}{{0, "Desktop", "desktop.toml"}, {1, "StarCitizen", "sc.toml"}, {3, "Notes", "notes.toml"}}
	for i, w := range want {
		p := c.Profiles[i]
		if p.Number != w.n || p.Name != w.name || p.File != filepath.Join(c.Dir, "devices", "kb7", "profiles", w.file) {
			t.Errorf("profile %d: %+v, want %+v", i, p, w)
		}
	}
	if len(c.Profiles[0].Buttons) != 1 || len(c.Profiles[2].Buttons) != 0 {
		t.Fatalf("buttons: %+v", c.Profiles)
	}
	if c.Desktop == nil || c.Desktop.ShortName != "Desktop" || c.Desktop.Name != "Desktop5" {
		t.Fatalf("desktop: %+v", c.Desktop)
	}
	// A game profile without a program is an ordinary game profile, not
	// Desktop, and has a DisplayPad file of its own.
	if len(c.Games) != 2 || c.Games[1].Name != "Notes" || c.Games[1].Program != "" {
		t.Fatalf("games: %+v", c.Games)
	}
	if got := PadFileOf(&c.Games[1]); got != "notes.toml" {
		t.Fatalf("PadFileOf(Notes) = %q", got)
	}
	if got := PadFileOf(c.Desktop); got != PadDesktopFile {
		t.Fatalf("PadFileOf(Desktop) = %q", got)
	}
	// A game without a program is never chosen by the running programs.
	if p, g := c.Choose([]string{""}); g != nil || p != 0 {
		t.Fatalf("Choose: %d %+v", p, g)
	}
}

func TestLoadByProfileWithoutAFile(t *testing.T) {
	// A game profile on the KB7 without a file there has no profile, as a
	// slot without a layout.
	dir := byProfile(t, nil)
	if err := os.Remove(filepath.Join(dir, "devices", "kb7", "profiles", "notes.toml")); err != nil {
		t.Fatal(err)
	}
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Profiles) != 2 {
		t.Fatalf("profiles: %+v", c.Profiles)
	}
}

func TestLoadByProfileKeepsFilesOffTheKB7(t *testing.T) {
	// A game profile that is not on the KB7 keeps its file, which is
	// checked but not used, and so is a file of no game profile.
	dir := byProfile(t, map[string]string{
		"profiles/notes.toml":            "name = \"Notes\"\norder = 2\n",
		"devices/kb7/profiles/gone.toml": buttonTOML,
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Profiles) != 2 {
		t.Fatalf("profiles: %+v", c.Profiles)
	}
	bad := byProfile(t, map[string]string{
		"profiles/notes.toml":             "name = \"Notes\"\norder = 2\n",
		"devices/kb7/profiles/notes.toml": "[[button]]\npage = 9\nposition = 0\naction = [\"F1\"]\n",
	})
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), "devices/kb7/profiles/notes.toml: page 9 position 0") {
		t.Fatalf("a broken kept file: %v", err)
	}
}

func TestLoadByProfileErrors(t *testing.T) {
	tests := []struct {
		name  string
		extra map[string]string
		want  string
	}{
		{"two on one place", map[string]string{"profiles/notes.toml": "name = \"Notes\"\n[devices]\nkb7 = 1\n"},
			"profiles/notes.toml and profiles/sc.toml are both on KB7 profile 1"},
		{"a number in the file", map[string]string{"devices/kb7/profiles/sc.toml": "profile = 1\n"},
			"devices/kb7/profiles/sc.toml: unknown key(s): profile"},
		{"a name in the file", map[string]string{"devices/kb7/profiles/sc.toml": "name = \"SC\"\n"},
			"devices/kb7/profiles/sc.toml: unknown key(s): name"},
		{"a layout in the folder itself", map[string]string{"extra.toml": "profile = 4\n"},
			"extra.toml: the KB7's buttons and lighting are kept in devices/kb7/profiles/ now"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(byProfile(t, tt.extra))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestLoadByProfileLeftovers(t *testing.T) {
	// A layout that a rewrite has still to move to backup/changed/ is passed
	// over.
	dir := byProfile(t, map[string]string{
		"desktop.toml": "profile = 0\nname = \"Old\"\n",
		LeftoversFile:  "desktop.toml\n",
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Legacy || len(c.Profiles) != 3 || c.Profiles[0].Name != "Desktop" {
		t.Fatalf("loaded %+v", c.Profiles)
	}
}

func TestLoadWithProfileFiles(t *testing.T) {
	// The files given decide the form: a layout given as removed and a KB7
	// file of a game profile given load as the rewritten folder would.
	dir := tree(t, map[string]string{
		"desktop.toml":          "profile = 0\nname = \"Desk\"\n",
		"profiles/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
	})
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Legacy || c.Profiles[0].Name != "Desk" {
		t.Fatalf("before: %+v", c)
	}
	c, err = LoadWith(dir, map[string][]byte{
		"desktop.toml":                      nil,
		"profiles/desktop.toml":             []byte("name = \"Desktop\"\nshort_name = \"Desk\"\n[devices]\nkb7 = 0\n"),
		"devices/kb7/profiles/desktop.toml": []byte(buttonTOML),
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Legacy || len(c.Profiles) != 1 || c.Profiles[0].Name != "Desk" || len(c.Profiles[0].Buttons) != 1 {
		t.Fatalf("after: %+v", c.Profiles)
	}
}

func TestKeyboardName(t *testing.T) {
	tests := []struct {
		g    Game
		want string
	}{
		{Game{Name: "StarCitizen"}, "StarCitizen"},
		{Game{Name: "StarCitizen", ShortName: "SC"}, "SC"},
		{Game{Name: "Desktop5", ShortName: ""}, "Desktop5"},
		// A name the KB7 cannot keep as it is: what it can show of it.
		{Game{Name: "Elite Dangerous Odyssey Horizons"}, "Elite Dangerous Ody"},
		{Game{Name: " Café Racer "}, "Caf Racer"},
		{Game{Name: "日本"}, ""},
	}
	for _, tt := range tests {
		if got := KeyboardName(&tt.g); got != tt.want {
			t.Errorf("KeyboardName(%+v) = %q, want %q", tt.g, got, tt.want)
		}
	}
	if KeyboardName(nil) != "" {
		t.Error("KeyboardName(nil)")
	}
}

func TestKB7FileOf(t *testing.T) {
	if got := KB7FileOf(&Game{File: filepath.Join("x", "profiles", "StarCitizen.toml")}); got != "devices/kb7/profiles/starcitizen.toml" {
		t.Fatalf("KB7FileOf = %q", got)
	}
	if got := KB7FileOf(nil); got != "devices/kb7/profiles/desktop.toml" {
		t.Fatalf("KB7FileOf(nil) = %q", got)
	}
}
