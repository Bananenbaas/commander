// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func kb7(n byte) *byte { return &n }

// gameFolder is kept per game profile and has Desktop on profile 0 with
// its KB7 file, and no other game profile.
func gameFolder(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"profiles/desktop.toml":             "[devices]\nkb7 = 0\n",
		"devices/kb7/profiles/desktop.toml": "",
	}
	for k, v := range extra {
		files[k] = v
	}
	return folder(t, files)
}

// fileVersion is the Version of the file rel of dir.
func fileVersion(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return Version(data)
}

func gameOf(t *testing.T, dir, rel string) *layout.GameFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), layout.Header) {
		t.Errorf("%s does not start with the header:\n%s", rel, data)
	}
	g, err := layout.DecodeGameFile(data)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestSaveGameNew(t *testing.T) {
	dir := gameFolder(t, nil)
	file, res, err := SaveGame(dir, "", "", GameEdit{Name: "Star Citizen", Program: "StarCitizen.exe", KB7: kb7(1)})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/star-citizen.toml" {
		t.Fatalf("file = %q", file)
	}
	// On the KB7 it gets a KB7 file, a copy of the default profile's (empty
	// here): a new KB7 profile.
	if res.Change != Apply || res.Migrated || !res.Written || len(res.Backups) != 0 {
		t.Errorf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "devices", "kb7", "profiles", "star-citizen.toml")); err != nil {
		t.Errorf("no KB7 file: %v", err)
	}
	if res.Version != fileVersion(t, dir, file) {
		t.Errorf("Version = %q, want the file's", res.Version)
	}
	if g := gameOf(t, dir, file); g.Name != "Star Citizen" || g.Program != "StarCitizen.exe" || g.Devices["kb7"] != int64(1) {
		t.Errorf("game = %+v", g)
	}
	cfg := mustLoad(t, dir)
	if p, g := cfg.Choose([]string{"StarCitizen.exe"}); p != 1 || g == nil || g.Name != "Star Citizen" {
		t.Errorf("Choose = %d, %+v", p, g)
	}

	// A second game of the same slug gets -2; one without a KB7 profile has none.
	file, _, err = SaveGame(dir, "", "", GameEdit{Name: "Star-Citizen", Program: "Other.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/star-citizen-2.toml" {
		t.Errorf("second file = %q", file)
	}
	if g := gameOf(t, dir, file); g.Devices["kb7"] != nil {
		t.Errorf("game without a profile = %+v", g)
	}
	// Never desktop.toml.
	dir = gameFolder(t, map[string]string{"profiles/desktop.toml": "name = \"Home\"\n[devices]\nkb7 = 0\n"})
	file, _, err = SaveGame(dir, "", "", GameEdit{Name: "DESKTOP", Program: "d.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/desktop-2.toml" {
		t.Errorf("file for a game called DESKTOP = %q", file)
	}
}

func TestSaveGameRenameKeepsFile(t *testing.T) {
	dir := gameFolder(t, map[string]string{"profiles/sc.toml": "name = \"SC\"\nprogram = \"StarCitizen.exe\"\n[devices]\nkb7 = 1\n"})
	file, res, err := SaveGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"),
		GameEdit{Name: "Star Citizen", Program: "StarCitizen.exe", KB7: kb7(2)})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/sc.toml" {
		t.Fatalf("file = %q", file)
	}
	if len(res.Backups) != 1 || !strings.HasPrefix(res.Backups[0], "backup/changed/profiles-sc-") {
		t.Errorf("Backups = %v, want one of the hand-written file", res.Backups)
	}
	if g := gameOf(t, dir, file); g.Name != "Star Citizen" || g.Devices["kb7"] != int64(2) {
		t.Errorf("game = %+v", g)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "profiles"))
	if len(entries) != 2 {
		t.Errorf("profiles/ holds %d files, want sc.toml and the pinned desktop.toml", len(entries))
	}
}

func TestSaveGameClashes(t *testing.T) {
	dir := gameFolder(t, map[string]string{
		"profiles/sc.toml":    "name = \"Star Citizen\"\nprogram = \"StarCitizen.exe\"\n[devices]\nkb7 = 1\n",
		"profiles/elite.toml": "name = \"Elite\"\nprogram = \"elite.exe\"\n[devices]\nkb7 = 2\n",
	})
	before := snapshot(t, dir)
	cases := []struct {
		id   string
		g    GameEdit
		want string
	}{
		{"", GameEdit{Name: "Other", Program: "starcitizen.EXE", KB7: kb7(3)}, "Star Citizen already switches on StarCitizen.exe."},
		{"", GameEdit{Name: "star citizen", Program: "x.exe"}, "Another game profile is called Star Citizen."},
		{"profiles/elite.toml", GameEdit{Name: "Elite", Program: "C:\\Games\\StarCitizen.exe"}, "Star Citizen already switches on StarCitizen.exe."},
		{"profiles/elite.toml", GameEdit{Name: "STAR CITIZEN", Program: "elite.exe"}, "Another game profile is called Star Citizen."},
	}
	for _, c := range cases {
		base := ""
		if c.id != "" {
			base = fileVersion(t, dir, c.id)
		}
		_, res, err := SaveGame(dir, c.id, base, c.g)
		if err == nil || err.Error() != c.want {
			t.Errorf("SaveGame(%q, %+v) = %v, want %q", c.id, c.g, err, c.want)
		}
		if res.Written {
			t.Errorf("SaveGame(%q, %+v) wrote", c.id, c.g)
		}
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("files changed: %v", keys(after))
	}
}

func TestSaveGameRefusesBeforeLoading(t *testing.T) {
	// The folder does not load, so these errors come before any load.
	dir := folder(t, map[string]string{"kb7-0.toml": "profile = 9\n"})
	cases := []struct {
		id   string
		g    GameEdit
		want string
	}{
		{"", GameEdit{Name: " ", Program: "x.exe"}, "Give the game profile a name."},
		{"", GameEdit{Name: "X"}, "Choose the program that starts it."},
		{"desktop", GameEdit{Name: "Desktop"}, "Desktop needs a KB7 profile."},
		{"desktop", GameEdit{Name: " ", KB7: kb7(0)}, "Give the game profile a name."},
	}
	for _, c := range cases {
		if _, _, err := SaveGame(dir, c.id, "", c.g); err == nil || err.Error() != c.want {
			t.Errorf("SaveGame(%q, %+v) = %v, want %q", c.id, c.g, err, c.want)
		}
	}
}

func TestSaveGameMigratesLayoutGame(t *testing.T) {
	dir := migrationFolder(t, nil)
	file, res, err := SaveGame(dir, "layout:StarCitizen.exe", "",
		GameEdit{Name: "Star Citizen", Program: "StarCitizen.exe", KB7: kb7(1)})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/starcitizen.toml" {
		t.Fatalf("file = %q, want the migrated file", file)
	}
	// The keyboard gets the names of the game profiles now: an Apply.
	if !res.Migrated || res.Change != Apply {
		t.Errorf("result = %+v", res)
	}
	if g := gameOf(t, dir, file); g.Name != "Star Citizen" || g.Program != "StarCitizen.exe" || g.Devices["kb7"] != int64(1) {
		t.Errorf("game = %+v", g)
	}
	cfg := mustLoad(t, dir)
	for _, p := range cfg.Profiles {
		if p.SwitchWhenRunning != "" {
			t.Errorf("%s keeps switch_when_running", filepath.Base(p.File))
		}
	}
	if cfg.Desktop == nil || *cfg.Desktop.KB7 != 0 {
		t.Errorf("Desktop = %+v", cfg.Desktop)
	}
	if len(cfg.Games) != 2 {
		t.Errorf("games = %+v, want Star Citizen and Desktop 2", cfg.Games)
	}
	// The id of the layout game is gone now.
	if _, _, err := SaveGame(dir, "layout:StarCitizen.exe", "", GameEdit{Name: "X", Program: "StarCitizen.exe"}); !errors.Is(err, ErrChanged) {
		t.Errorf("stale layout id: %v, want ErrChanged", err)
	}
}

func TestSaveGameNewMigrates(t *testing.T) {
	dir := migrationFolder(t, nil)
	file, res, err := SaveGame(dir, "", "", GameEdit{Name: "StarCitizen", Program: "sc2.exe"})
	if err == nil || err.Error() != "Another game profile is called StarCitizen." {
		t.Fatalf("SaveGame = %q, %+v, %v", file, res, err)
	}
	file, res, err = SaveGame(dir, "", "", GameEdit{Name: "Star Citizen", Program: "sc2.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/star-citizen.toml" || !res.Migrated {
		t.Errorf("file %q, result %+v", file, res)
	}
	if len(mustLoad(t, dir).Games) != 3 {
		t.Error("want the two migrated games and the new one")
	}
}

func TestSaveDesktop(t *testing.T) {
	dir := folder(t, map[string]string{"devices/kb7/profiles/desktop.toml": ""})
	file, res, err := SaveGame(dir, "desktop", "", GameEdit{Name: "Desktop", KB7: kb7(1)})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/desktop.toml" || res.Change != Apply {
		t.Fatalf("file %q, result %+v", file, res)
	}
	if g := gameOf(t, dir, file); g.Program != "" || g.Devices["kb7"] != int64(1) {
		t.Errorf("desktop = %+v", g)
	}
	cfg := mustLoad(t, dir)
	if p, _ := cfg.Choose(nil); p != 1 {
		t.Errorf("desktop profile = %d, want 1", p)
	}
	// With the file there, base must be its version.
	if _, _, err := SaveGame(dir, "desktop", "", GameEdit{Name: "Desktop", KB7: kb7(0)}); !errors.Is(err, ErrChanged) {
		t.Errorf("empty base with a desktop file: %v, want ErrChanged", err)
	}
	if _, _, err := SaveGame(dir, "desktop", res.Version, GameEdit{Name: "Desktop", KB7: kb7(0)}); err != nil {
		t.Fatal(err)
	}
	if p, _ := mustLoad(t, dir).Choose(nil); p != 0 {
		t.Errorf("desktop profile = %d, want 0", p)
	}
}

func TestRenameDesktop(t *testing.T) {
	hand := "name = \"Desktop\"\norder = 3\n\n[devices]\nkb7 = 1\nother = \"kept\"\n"
	dir := gameFolder(t, map[string]string{"profiles/desktop.toml": hand})
	file, res, err := SaveGame(dir, "desktop", fileVersion(t, dir, "profiles/desktop.toml"), GameEdit{Name: " Home ", KB7: kb7(1)})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/desktop.toml" || res.Change != Apply {
		t.Fatalf("file %q, result %+v", file, res)
	}
	// The name changes; every other field of the file stays.
	g := gameOf(t, dir, file)
	want := &layout.GameFile{Name: "Home", Order: 3, Devices: map[string]any{"kb7": int64(1), "other": "kept"}}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("desktop.toml = %+v, want %+v", g, want)
	}
	// Renamed, Desktop is still what shows when no game runs.
	cfg := mustLoad(t, dir)
	if cfg.Desktop == nil || cfg.Desktop.Name != "Home" {
		t.Fatalf("Desktop = %+v", cfg.Desktop)
	}
	if p, g := cfg.Choose(nil); p != 1 || g != nil {
		t.Errorf("Choose(nil) = %d, %+v, want Desktop's 1", p, g)
	}
	// Its file keeps its id: a later save by "desktop" finds it.
	if _, _, err := SaveGame(dir, "desktop", res.Version, GameEdit{Name: "Home", KB7: kb7(0)}); err != nil {
		t.Errorf("second save: %v", err)
	}
}

func TestDesktopNameRefusals(t *testing.T) {
	dir := gameFolder(t, map[string]string{
		"profiles/desktop.toml": "name = \"Home\"\n[devices]\nkb7 = 0\n",
		"profiles/sc.toml":      "name = \"Star Citizen\"\nprogram = \"StarCitizen.exe\"\n[devices]\nkb7 = 1\n",
	})
	before := snapshot(t, dir)
	desk, sc := fileVersion(t, dir, "profiles/desktop.toml"), fileVersion(t, dir, "profiles/sc.toml")
	cases := []struct {
		id, base string
		g        GameEdit
		want     string
	}{
		{"desktop", desk, GameEdit{Name: "", KB7: kb7(0)}, "Give the game profile a name."},
		{"desktop", desk, GameEdit{Name: "  ", KB7: kb7(0)}, "Give the game profile a name."},
		{"desktop", desk, GameEdit{Name: "star citizen", KB7: kb7(0)}, "Another game profile is called Star Citizen."},
		{"profiles/desktop.toml", desk, GameEdit{Name: "STAR CITIZEN", KB7: kb7(0)}, "Another game profile is called Star Citizen."},
		{"profiles/sc.toml", sc, GameEdit{Name: "home", Program: "StarCitizen.exe", KB7: kb7(1)}, "Another game profile is called Home."},
		{"", "", GameEdit{Name: "HOME", Program: "x.exe"}, "Another game profile is called Home."},
	}
	for _, c := range cases {
		_, res, err := SaveGame(dir, c.id, c.base, c.g)
		var fe *GameFieldError
		if !errors.As(err, &fe) || fe.Field != "name" || fe.Msg != c.want {
			t.Errorf("SaveGame(%q, %+v) = %v, want a name refusal %q", c.id, c.g, err, c.want)
		}
		if res.Written {
			t.Errorf("SaveGame(%q, %+v) wrote", c.id, c.g)
		}
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("files changed: %v", keys(after))
	}

	// Without a file of its own, Desktop is called Desktop, and no game
	// profile can take that name.
	dir = folder(t, map[string]string{"profiles/sc.toml": "name = \"Star Citizen\"\nprogram = \"StarCitizen.exe\"\n[devices]\nkb7 = 1\n"})
	if cfg := mustLoad(t, dir); cfg.Desktop != nil {
		t.Fatalf("Desktop has a file: %+v", cfg.Desktop)
	}
	if _, _, err := SaveGame(dir, "", "", GameEdit{Name: "desktop", Program: "x.exe"}); err == nil || err.Error() != "Another game profile is called Desktop." {
		t.Errorf("a game called desktop: %v", err)
	}
}

func TestDesktopFileWithoutName(t *testing.T) {
	dir := gameFolder(t, map[string]string{"profiles/desktop.toml": "[devices]\nkb7 = 1\n"})
	cfg := mustLoad(t, dir)
	if cfg.Desktop == nil || cfg.Desktop.Name != "Desktop" {
		t.Fatalf("Desktop = %+v, want the name Desktop", cfg.Desktop)
	}
	if p, g := cfg.Choose(nil); p != 1 || g != nil {
		t.Errorf("Choose(nil) = %d, %+v", p, g)
	}
}

func TestSaveGameStaleBase(t *testing.T) {
	dir := gameFolder(t, map[string]string{"profiles/sc.toml": "name = \"SC\"\nprogram = \"StarCitizen.exe\"\n[devices]\nkb7 = 1\n"})
	before := snapshot(t, dir)
	if _, _, err := SaveGame(dir, "profiles/sc.toml", "0000000000000000", GameEdit{Name: "SC", Program: "StarCitizen.exe"}); !errors.Is(err, ErrChanged) {
		t.Errorf("SaveGame: %v, want ErrChanged", err)
	}
	if _, _, err := SaveGame(dir, "profiles/gone.toml", "0000000000000000", GameEdit{Name: "SC", Program: "x.exe"}); !errors.Is(err, ErrChanged) {
		t.Errorf("SaveGame of a missing file: %v, want ErrChanged", err)
	}
	if _, err := DeleteGame(dir, "profiles/sc.toml", "0000000000000000", DeleteOpts{Files: true}); !errors.Is(err, ErrChanged) {
		t.Errorf("DeleteGame: %v, want ErrChanged", err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("files changed: %v", keys(after))
	}
}

func TestDeleteGame(t *testing.T) {
	hand := "# mine\nname = \"SC\"\nprogram = \"StarCitizen.exe\"\n[devices]\nkb7 = 1\n"
	dir := gameFolder(t, map[string]string{"profiles/sc.toml": hand})
	res, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{Files: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Reload || !res.Written || len(res.Backups) != 1 {
		t.Fatalf("result = %+v", res)
	}
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(res.Backups[0]))); err != nil || string(b) != hand {
		t.Errorf("backup does not hold the original (%v)", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "profiles", "sc.toml")); !os.IsNotExist(err) {
		t.Errorf("profiles/sc.toml still there (%v)", err)
	}
	if len(mustLoad(t, dir).Games) != 0 {
		t.Error("the game still loads")
	}

	// A file Commander wrote is removed without a backup.
	file, saved, err := SaveGame(dir, "", "", GameEdit{Name: "Elite", Program: "elite.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if res, err = DeleteGame(dir, file, saved.Version, DeleteOpts{Files: true}); err != nil {
		t.Fatal(err)
	}
	if len(res.Backups) != 0 {
		t.Errorf("Backups = %v, want none", res.Backups)
	}
}

func TestDeleteDesktop(t *testing.T) {
	dir := gameFolder(t, map[string]string{"profiles/desktop.toml": "[devices]\nkb7 = 0\n"})
	for _, id := range []string{"desktop", "profiles/desktop.toml"} {
		if _, err := DeleteGame(dir, id, fileVersion(t, dir, "profiles/desktop.toml"), DeleteOpts{Files: true}); err == nil || err.Error() != "Desktop can't be deleted." {
			t.Errorf("DeleteGame(%q) = %v", id, err)
		}
	}
}

func TestDeleteLayoutGame(t *testing.T) {
	dir := migrationFolder(t, nil)
	res, err := DeleteGame(dir, "layout:StarCitizen.exe", "", DeleteOpts{Files: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Migrated || res.Change != Apply {
		t.Errorf("result = %+v", res)
	}
	cfg := mustLoad(t, dir)
	if p, _ := cfg.Choose([]string{"StarCitizen.exe"}); p != 0 {
		t.Errorf("StarCitizen.exe still switches to %d", p)
	}
	if len(cfg.Games) != 1 || cfg.Games[0].Program != "Desktop.exe" {
		t.Errorf("games = %+v", cfg.Games)
	}
	if _, err := os.Stat(filepath.Join(dir, "profiles", "starcitizen.toml")); !os.IsNotExist(err) {
		t.Errorf("profiles/starcitizen.toml was written (%v)", err)
	}
}

func TestSaveDesktopByFile(t *testing.T) {
	dir := gameFolder(t, map[string]string{"profiles/desktop.toml": "[devices]\nkb7 = 0\n"})
	file, res, err := SaveGame(dir, "profiles/desktop.toml", fileVersion(t, dir, "profiles/desktop.toml"), GameEdit{Name: "Desktop", KB7: kb7(1)})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/desktop.toml" || res.Change != Apply {
		t.Fatalf("file %q, result %+v", file, res)
	}
	if p, _ := mustLoad(t, dir).Choose(nil); p != 1 {
		t.Errorf("desktop profile = %d, want 1", p)
	}
	if _, _, err := SaveGame(dir, "profiles/desktop.toml", res.Version, GameEdit{Name: "Desktop"}); err == nil || err.Error() != "Desktop needs a KB7 profile." {
		t.Errorf("Desktop without a profile by its file: %v", err)
	}
}

func TestGameChangesKeepDesktop(t *testing.T) {
	// Profile 0 is a game's, so Desktop is 1 until the game goes.
	dir := folder(t, map[string]string{
		"kb7-0.toml":       "profile = 0\n",
		"kb7-1.toml":       "profile = 1\n",
		"profiles/sc.toml": "name = \"SC\"\nprogram = \"StarCitizen.exe\"\n[devices]\nkb7 = 0\n",
	})
	if p, _ := mustLoad(t, dir).Choose(nil); p != 1 {
		t.Fatalf("desktop profile before = %d, want 1", p)
	}
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{Files: true}); err != nil {
		t.Fatal(err)
	}
	if g := gameOf(t, dir, "profiles/desktop.toml"); g.Devices["kb7"] != int64(1) {
		t.Errorf("desktop.toml = %+v, want kb7 1", g)
	}
	if p, _ := mustLoad(t, dir).Choose(nil); p != 1 {
		t.Errorf("deleting a game moved Desktop to %d", p)
	}
}

func TestSaveGameNewSlotMakesLayout(t *testing.T) {
	dir := gameFolder(t, nil)
	file, res, err := SaveGame(dir, "", "", GameEdit{Name: "DayZ \u00e9dition with a very long name", Program: "DayZ_x64.exe", KB7: kb7(3)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply || !res.Written {
		t.Errorf("result = %+v, want an Apply", res)
	}
	cfg, err := layout.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	// The keyboard gets the name cut to what it shows.
	if p := profileOf(cfg, 3); p == nil || p.Name != "DayZ dition with a" || len(p.Buttons) != 0 {
		t.Errorf("profile = %+v", p)
	}
	if len(cfg.Profiles) != 2 || len(cfg.Games) != 1 || *cfg.Games[0].KB7 != 3 {
		t.Errorf("profiles %d, games %+v", len(cfg.Profiles), cfg.Games)
	}
	if cfg.DesktopProfile() != 0 {
		t.Errorf("Desktop moved to %d", cfg.DesktopProfile())
	}
	// A second game on the slot is refused: a KB7 profile belongs to one
	// game profile. One that is not on the KB7 only reloads.
	if _, _, err = SaveGame(dir, "", "", GameEdit{Name: "Other", Program: "other.exe", KB7: kb7(3)}); err == nil || !strings.HasPrefix(err.Error(), "DayZ") {
		t.Errorf("second game on the slot: %v", err)
	}
	_, res, err = SaveGame(dir, "", "", GameEdit{Name: "Other", Program: "other.exe"})
	if err != nil || res.Change != Reload {
		t.Errorf("second game: %+v, %v", res, err)
	}
	if g := gameOf(t, dir, file); g.Order != 1 {
		t.Errorf("first game's order = %d, want 1", g.Order)
	}
}

func TestSaveGameKeepsTheOrderOfMaking(t *testing.T) {
	dir := gameFolder(t, nil)
	for _, n := range []string{"Zeta", "Alpha", "Mid"} {
		if _, _, err := SaveGame(dir, "", "", GameEdit{Name: n, Program: n + ".exe"}); err != nil {
			t.Fatal(err)
		}
	}
	// Saving a game again keeps its place.
	if _, _, err := SaveGame(dir, "profiles/zeta.toml", fileVersion(t, dir, "profiles/zeta.toml"), GameEdit{Name: "Zeta", Program: "Zeta.exe"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := layout.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, g := range cfg.Games {
		got = append(got, g.Name)
	}
	if want := []string{"Zeta", "Alpha", "Mid"}; !reflect.DeepEqual(got, want) {
		t.Errorf("games = %q, want %q", got, want)
	}
}

func TestSaveGameShortName(t *testing.T) {
	dir := gameFolder(t, map[string]string{
		"profiles/sc.toml":             "name = \"Star Citizen\"\nprogram = \"sc.exe\"\n[devices]\nkb7 = 1\n",
		"devices/kb7/profiles/sc.toml": "",
	})
	keyboard := func() string {
		t.Helper()
		p := profileOf(mustLoad(t, dir), 1)
		if p == nil {
			t.Fatal("no profile 1")
		}
		return p.Name
	}
	// The name only: the keyboard gets the name.
	if got := keyboard(); got != "Star Citizen" {
		t.Errorf("name only: %q", got)
	}
	save := func(e GameEdit) (Result, error) {
		t.Helper()
		e.Program, e.KB7 = "sc.exe", kb7(1)
		_, res, err := SaveGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), e)
		return res, err
	}
	// With a short name: the keyboard gets the short name.
	if res, err := save(GameEdit{Name: "Star Citizen", ShortName: " SC "}); err != nil || res.Change != Apply {
		t.Fatalf("short name: %+v, %v", res, err)
	}
	if got := keyboard(); got != "SC" {
		t.Errorf("short name: %q", got)
	}
	if g := gameOf(t, dir, "profiles/sc.toml"); g.ShortName != "SC" {
		t.Errorf("file = %+v", g)
	}
	// Cleared: the name again.
	if _, err := save(GameEdit{Name: "Star Citizen"}); err != nil {
		t.Fatal(err)
	}
	if got := keyboard(); got != "Star Citizen" {
		t.Errorf("short name cleared: %q", got)
	}
	// A name the keyboard cannot show is not refused: it is cut to fit.
	if _, err := save(GameEdit{Name: "Star Citizen \u00e9dition with a long name"}); err != nil {
		t.Fatal(err)
	}
	if got := keyboard(); got != "Star Citizen dition" {
		t.Errorf("long name: %q", got)
	}
	// A short name the keyboard cannot show is refused at its field.
	before := snapshot(t, dir)
	for short, want := range map[string]string{
		"Twenty characters ok": "A name on the keyboard is at most 19 characters.",
		"\u00c9lite":           "The keyboard can only show plain letters, digits and symbols (no accents or emoji).",
	} {
		_, err := save(GameEdit{Name: "Star Citizen", ShortName: short})
		var fe *GameFieldError
		if !errors.As(err, &fe) || fe.Field != "shortName" || fe.Msg != want {
			t.Errorf("short name %q: %v, want %q", short, err, want)
		}
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
		t.Error("a refused short name changed the folder")
	}
}

func TestSaveGameApplyOnlyOnKB7(t *testing.T) {
	dir := gameFolder(t, map[string]string{
		"profiles/sc.toml":             "name = \"Star Citizen\"\nprogram = \"sc.exe\"\n[devices]\nkb7 = 1\n",
		"devices/kb7/profiles/sc.toml": "",
		"profiles/off.toml":            "name = \"Off\"\nprogram = \"off.exe\"\n",
	})
	cases := []struct {
		id   string
		e    GameEdit
		want Change
	}{
		{"profiles/sc.toml", GameEdit{Name: "Squadron", Program: "sc.exe", KB7: kb7(1)}, Apply},
		{"profiles/sc.toml", GameEdit{Name: "Squadron", ShortName: "SQ", Program: "sc.exe", KB7: kb7(1)}, Apply},
		{"profiles/off.toml", GameEdit{Name: "Elsewhere", Program: "off.exe"}, Reload},
		{"profiles/off.toml", GameEdit{Name: "Elsewhere", ShortName: "E", Program: "off.exe"}, Reload},
		// Only the program changes: nothing on the keyboard.
		{"profiles/sc.toml", GameEdit{Name: "Squadron", ShortName: "SQ", Program: "sc2.exe", KB7: kb7(1)}, Reload},
	}
	for _, c := range cases {
		_, res, err := SaveGame(dir, c.id, fileVersion(t, dir, c.id), c.e)
		if err != nil || res.Change != c.want {
			t.Errorf("%s %+v: %+v, %v; want %v", c.id, c.e, res, err, c.want)
		}
	}
}

func TestRenameKeepsSteps(t *testing.T) {
	dir := gameFolder(t, map[string]string{
		"profiles/sc.toml":                         "name = \"Star Citizen\"\nprogram = \"sc.exe\"\n[devices]\nkb7 = 1\n",
		"devices/kb7/profiles/sc.toml":             "",
		"devices/kb7/profiles/desktop.toml":        "[[button]]\npage = 1\nposition = 0\naction = [\"game star citizen\", \"A\"]\n[[button]]\npage = 1\nposition = 1\naction = [\"game Elite\"]\n",
		"devices/displaypad/profiles/desktop.toml": "[[button]]\nposition = 0\naction = [\"game Star Citizen\"]\n",
	})
	// An old file that names the game profile by its name works as it is.
	cfg := mustLoad(t, dir)
	if p := profileOf(cfg, 0); p == nil || len(p.Buttons) != 2 {
		t.Fatalf("profile 0 = %+v", p)
	}
	_, res, err := SaveGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), GameEdit{Name: "Squadron", Program: "sc.exe", KB7: kb7(1)})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply {
		t.Errorf("result = %+v", res)
	}
	kb7, err := os.ReadFile(filepath.Join(dir, "devices", "kb7", "profiles", "desktop.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(kb7), `"game Squadron", "A"`) || !strings.Contains(string(kb7), `"game Elite"`) {
		t.Errorf("KB7 file:\n%s", kb7)
	}
	pad, err := os.ReadFile(filepath.Join(dir, "devices", "displaypad", "profiles", "desktop.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pad), `"game Squadron"`) {
		t.Errorf("DisplayPad file:\n%s", pad)
	}

	// With both devices switched off their files are left as they are.
	_, _, err = SaveGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), GameEdit{Name: "Star Citizen", Program: "sc.exe", KB7: kb7Of(1), NoLayout: true, NoPad: true})
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "devices", "kb7", "profiles", "desktop.toml")); string(after) != string(kb7) {
		t.Errorf("the KB7 file changed while the KB7 is off:\n%s", after)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "devices", "displaypad", "profiles", "desktop.toml")); string(after) != string(pad) {
		t.Errorf("the DisplayPad file changed while it is off:\n%s", after)
	}
}

func kb7Of(n byte) *byte { return &n }
