// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const defaultButton = "[[button]]\npage = 1\nposition = 0\ntitle = \"Go\"\naction = [\"F1\"]\n"

// defaultFolder is kept per game profile: Desktop on profile 0 with a button,
// Star Citizen on profile 1 with a program, Notes without a program and not
// on the KB7.
func defaultFolder(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"profiles/desktop.toml":             "[devices]\nkb7 = 0\n",
		"profiles/sc.toml":                  "name = \"Star Citizen\"\nprogram = \"StarCitizen.exe\"\norder = 1\n[devices]\nkb7 = 1\n",
		"profiles/notes.toml":               "name = \"Notes\"\norder = 2\n",
		"devices/kb7/profiles/desktop.toml": defaultButton,
		"devices/kb7/profiles/sc.toml":      strings.ReplaceAll(defaultButton, "Go", "SC"),
	}
	for k, v := range extra {
		files[k] = v
	}
	return folder(t, files)
}

func defaultOf(t *testing.T, dir string) *layout.Game {
	t.Helper()
	cfg := mustLoad(t, dir)
	if cfg.Desktop == nil {
		t.Fatal("no default profile")
	}
	return cfg.Desktop
}

// TestSetDefault: the chosen game profile becomes the default profile and loses
// its program; Desktop becomes an ordinary game profile. The choice is in
// settings.toml, and the change is a Reload.
func TestSetDefault(t *testing.T) {
	dir := defaultFolder(t, nil)
	res, err := SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Reload || !res.Written {
		t.Errorf("result = %+v", res)
	}
	if res.Version != fileVersion(t, dir, "profiles/sc.toml") {
		t.Errorf("Version = %q, want the game file's", res.Version)
	}
	data, err := os.ReadFile(filepath.Join(dir, "settings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if f, err := layout.DecodeProfilesFile(data); err != nil || f.Default != "profiles/sc.toml" || !strings.HasPrefix(string(data), layout.Header) {
		t.Fatalf("settings.toml = %q, %v", data, err)
	}
	if g := gameOf(t, dir, "profiles/sc.toml"); g.Program != "" || g.Name != "Star Citizen" || g.Devices["kb7"] != int64(1) || g.Order != 1 {
		t.Errorf("default's file = %+v", g)
	}
	cfg := mustLoad(t, dir)
	if cfg.Desktop.Name != "Star Citizen" || cfg.DesktopProfile() != 1 {
		t.Fatalf("default = %+v", cfg.Desktop)
	}
	if len(cfg.Games) != 2 || cfg.Games[0].Name != "Desktop" || cfg.Games[0].Program != "" {
		t.Fatalf("games = %+v", cfg.Games)
	}
	// What the program ends on, and what shows when no game runs.
	if p, g := cfg.Choose(nil); p != 1 || g != nil {
		t.Errorf("Choose(nil) = %d, %+v", p, g)
	}

	// Again: nothing to do.
	res, err = SetDefault(dir, "desktop", "", false)
	if err != nil || res.Written || res.Change != NoChange {
		t.Errorf("default again = %+v, %v", res, err)
	}
	res, err = SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false)
	if err != nil || res.Written {
		t.Errorf("default by its file again = %+v, %v", res, err)
	}

	// Back to Desktop: Star Citizen is an ordinary game profile without a
	// program, and Desktop the default profile.
	if _, err := SetDefault(dir, "profiles/desktop.toml", fileVersion(t, dir, "profiles/desktop.toml"), false); err != nil {
		t.Fatal(err)
	}
	if m := defaultOf(t, dir); m.Name != "Desktop" {
		t.Errorf("default = %+v", m)
	}
}

// TestSetDefaultRefusals: a stale version, a game profile that is not on the
// KB7 and a new game profile are refused, and nothing is written.
func TestSetDefaultRefusals(t *testing.T) {
	dir := defaultFolder(t, nil)
	if _, err := SetDefault(dir, "profiles/sc.toml", "stale", false); !errors.Is(err, ErrChanged) {
		t.Errorf("stale: %v", err)
	}
	if _, err := SetDefault(dir, "profiles/notes.toml", fileVersion(t, dir, "profiles/notes.toml"), false); err == nil {
		t.Error("a game profile without a KB7 profile became the default profile")
	}
	if _, err := SetDefault(dir, "", "", false); err == nil {
		t.Error("a new game profile became the default profile")
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.toml")); !os.IsNotExist(err) {
		t.Errorf("profiles/ was written: %v", err)
	}
}

// TestDefaultCannotBeDeleted: the default profile cannot be deleted, by "desktop"
// or by its file, and the refusal names it; the default profile of before can,
// once another is the default profile.
func TestDefaultCannotBeDeleted(t *testing.T) {
	dir := defaultFolder(t, nil)
	if _, err := DeleteGame(dir, "desktop", "", DeleteOpts{Files: true}); err == nil || err.Error() != "Desktop can't be deleted." {
		t.Errorf("delete Desktop: %v", err)
	}
	if _, err := SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteGame(dir, "desktop", "", DeleteOpts{Files: true}); err == nil || err.Error() != "Star Citizen can't be deleted." {
		t.Errorf("delete the default profile: %v", err)
	}
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{Files: true}); err == nil || err.Error() != "Star Citizen can't be deleted." {
		t.Errorf("delete the default profile by its file: %v", err)
	}
	res, err := DeleteGame(dir, "profiles/desktop.toml", fileVersion(t, dir, "profiles/desktop.toml"), DeleteOpts{Files: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply {
		t.Errorf("result = %+v", res)
	}
	for _, rel := range []string{"profiles/desktop.toml", "devices/kb7/profiles/desktop.toml"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", rel, err)
		}
	}
	cfg := mustLoad(t, dir)
	if cfg.Desktop == nil || cfg.Desktop.Name != "Star Citizen" || len(cfg.Games) != 1 {
		t.Fatalf("default %+v games %+v", cfg.Desktop, cfg.Games)
	}
	// A later save pins no new Desktop: the folder has its default profile.
	if _, _, err := SaveGame(dir, "profiles/notes.toml", fileVersion(t, dir, "profiles/notes.toml"), GameEdit{Name: "Notes 2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "profiles", "desktop.toml")); !os.IsNotExist(err) {
		t.Errorf("Desktop came back: %v", err)
	}
	// The old default profile's place may take a program.
}

// TestOldDefaultTakesAProgram: once another game profile is the default profile,
// Desktop is saved like any other game profile, with a program.
func TestOldDefaultTakesAProgram(t *testing.T) {
	dir := defaultFolder(t, nil)
	if _, err := SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveGame(dir, "profiles/desktop.toml", fileVersion(t, dir, "profiles/desktop.toml"), GameEdit{Name: "Desktop", Program: "Home.exe", KB7: kb7(0)}); err != nil {
		t.Fatal(err)
	}
	if g := gameOf(t, dir, "profiles/desktop.toml"); g.Program != "Home.exe" {
		t.Errorf("Desktop = %+v", g)
	}
	cfg := mustLoad(t, dir)
	if p, g := cfg.Choose([]string{"Home.exe"}); p != 0 || g == nil || g.Name != "Desktop" {
		t.Errorf("Choose = %d, %+v", p, g)
	}
	// The default profile still refuses a program, in its own name.
	_, _, err := SaveGame(dir, "desktop", fileVersion(t, dir, "profiles/sc.toml"), GameEdit{Name: "Star Citizen", Program: "x.exe", KB7: kb7(1)})
	if err == nil || err.Error() != "Star Citizen has no program." {
		t.Errorf("program on the default profile: %v", err)
	}
	_, _, err = SaveGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), GameEdit{Name: "Star Citizen"})
	if err == nil || err.Error() != "Star Citizen needs a KB7 profile." {
		t.Errorf("default profile off the KB7: %v", err)
	}
	// Saved by "desktop", the default profile keeps its file.
	file, _, err := SaveGame(dir, "desktop", fileVersion(t, dir, "profiles/sc.toml"), GameEdit{Name: "SC", KB7: kb7(1)})
	if err != nil || file != "profiles/sc.toml" {
		t.Fatalf("save default = %q, %v", file, err)
	}
	if m := defaultOf(t, dir); m.Name != "SC" {
		t.Errorf("default = %+v", m)
	}
}

// TestNewGameCopiesDefault: a new game profile on the KB7 starts as a copy of
// the default profile's KB7 settings, also when another game profile is the
// default profile; one that is not on the KB7 gets no KB7 file.
func TestNewGameCopiesDefault(t *testing.T) {
	dir := defaultFolder(t, nil)
	file, res, err := SaveGame(dir, "", "", GameEdit{Name: "DayZ", Program: "DayZ_x64.exe", KB7: kb7(2)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply {
		t.Errorf("result = %+v", res)
	}
	cfg := mustLoad(t, dir)
	p := profileOf(cfg, 2)
	if p == nil || len(p.Buttons) != 1 || p.Buttons[0].Title != "Go" {
		t.Fatalf("new profile = %+v (file %s)", p, file)
	}

	if _, err := SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveGame(dir, "", "", GameEdit{Name: "Elite", Program: "Elite.exe", KB7: kb7(3)}); err != nil {
		t.Fatal(err)
	}
	if p := profileOf(mustLoad(t, dir), 3); p == nil || len(p.Buttons) != 1 || p.Buttons[0].Title != "SC" {
		t.Fatalf("copy of the default profile = %+v", p)
	}
	// New on the KB7's page copies the default profile too.
	n, _, err := NewProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := profileOf(mustLoad(t, dir), n); n != 4 || p == nil || len(p.Buttons) != 1 || p.Buttons[0].Title != "SC" {
		t.Fatalf("New = %d, %+v", n, p)
	}
}

// TestSetDefaultRewritesALegacyFolder: in a folder with layouts in its root the
// choice is the first save: the folder is rewritten first, and the choice
// names the rewritten game file.
func TestSetDefaultRewritesALegacyFolder(t *testing.T) {
	dir := folder(t, map[string]string{
		"desktop.toml":     "profile = 0\nname = \"Desktop\"\n",
		"sc.toml":          "profile = 1\nname = \"SC\"\n" + defaultButton,
		"profiles/sc.toml": "name = \"SC\"\nprogram = \"SC.exe\"\n[devices]\nkb7 = 1\n",
	})
	if _, err := SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false); err != nil {
		t.Fatal(err)
	}
	cfg := mustLoad(t, dir)
	if cfg.Legacy || cfg.Desktop == nil || cfg.Desktop.Name != "SC" || cfg.DesktopProfile() != 1 {
		t.Fatalf("legacy %v default %+v", cfg.Legacy, cfg.Desktop)
	}
	if len(cfg.Games) != 1 || cfg.Games[0].Name != "Desktop" || cfg.Games[0].KB7 == nil || *cfg.Games[0].KB7 != 0 {
		t.Fatalf("games %+v", cfg.Games)
	}
}
