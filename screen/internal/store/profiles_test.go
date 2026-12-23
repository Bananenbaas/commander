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

// profileFolder is a folder kept per game profile: Desktop on 0 with a
// button, Star Citizen on 1.
func profileFolder(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"profiles/desktop.toml":             "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
		"profiles/sc.toml":                  "name = \"Star Citizen\"\nprogram = \"sc.exe\"\norder = 1\n[devices]\nkb7 = 1\n",
		"devices/kb7/profiles/desktop.toml": "[[button]]\npage = 1\nposition = 0\ntitle = \"A\"\naction = [\"A\"]\n",
		"devices/kb7/profiles/sc.toml":      "",
	}
	for k, v := range extra {
		files[k] = v
	}
	return folder(t, files)
}

func TestDuplicateProfile(t *testing.T) {
	dir := profileFolder(t, nil)
	n, res, err := DuplicateProfile(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || res.Change != Apply || !res.Written || res.Migrated {
		t.Fatalf("n = %d, result = %+v", n, res)
	}
	// The copy belongs to a new game profile without a program.
	g := gameOf(t, dir, "profiles/desktop-copy.toml")
	if g.Name != "Desktop copy" || g.Program != "" || g.Devices["kb7"] != int64(2) {
		t.Fatalf("game = %+v", g)
	}
	data, err := os.ReadFile(filepath.Join(dir, "devices", "kb7", "profiles", "desktop-copy.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != Version(data) {
		t.Errorf("Version = %q", res.Version)
	}
	cfg := mustLoad(t, dir)
	if p := profileOf(cfg, 2); p == nil || p.Name != "Desktop copy" || len(p.Buttons) != 1 || p.Buttons[0].Title != "A" {
		t.Errorf("copy = %+v", p)
	}
	// The next copy gets a name of its own.
	if n, _, err = DuplicateProfile(dir, 0); err != nil || n != 3 {
		t.Fatalf("n = %d, err = %v", n, err)
	}
	if p := profileOf(mustLoad(t, dir), 3); p == nil || p.Name != "Desktop copy 2" {
		t.Errorf("second copy = %+v", p)
	}
}

func TestDuplicateProfileRefuses(t *testing.T) {
	dir := profileFolder(t, nil)
	for want := byte(2); want <= 4; want++ {
		if n, _, err := DuplicateProfile(dir, 1); err != nil || n != want {
			t.Fatalf("n = %d, err = %v, want %d", n, err, want)
		}
	}
	before := snapshot(t, dir)
	if _, _, err := DuplicateProfile(dir, 0); err == nil || err.Error() != fiveProfiles {
		t.Fatalf("err = %v", err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Error("a refused duplicate changed the folder")
	}
	dir = profileFolder(t, nil)
	if _, _, err := DuplicateProfile(dir, 2); err == nil || err.Error() != "There is no layout for profile 3." {
		t.Errorf("missing slot: %v", err)
	}
}

func TestDeleteProfile(t *testing.T) {
	// A KB7 profile of a game profile without a program goes with it.
	dir := profileFolder(t, map[string]string{
		"profiles/spare.toml":             "name = \"Spare\"\norder = 2\n[devices]\nkb7 = 2\n",
		"devices/kb7/profiles/spare.toml": "",
	})
	_, data, err := LayoutFile(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	res, err := DeleteProfile(dir, 2, Version(data), DeleteOpts{Files: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply || !res.Written || len(res.Backups) != 2 {
		t.Fatalf("result = %+v", res)
	}
	for _, rel := range []string{"profiles/spare.toml", "devices/kb7/profiles/spare.toml"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Errorf("%s still there (%v)", rel, err)
		}
	}
	cfg := mustLoad(t, dir)
	if len(cfg.Profiles) != 2 || len(cfg.Games) != 1 {
		t.Errorf("profiles = %+v, games = %+v", cfg.Profiles, cfg.Games)
	}
}

func TestDeleteProfileInUse(t *testing.T) {
	cases := []struct {
		files map[string]string
		slot  byte
		want  string
	}{
		{nil, 1, "Star Citizen uses this profile; choose another profile there first."},
		{nil, 0, "Desktop uses this profile; choose another profile there first."},
		// A renamed Desktop is named by its name.
		{map[string]string{"profiles/desktop.toml": "name = \"Home\"\n[devices]\nkb7 = 0\n"}, 0,
			"Home uses this profile; choose another profile there first."},
	}
	for _, c := range cases {
		dir := profileFolder(t, c.files)
		before := snapshot(t, dir)
		_, data, err := LayoutFile(dir, c.slot)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DeleteProfile(dir, c.slot, Version(data), DeleteOpts{Files: true}); err == nil || err.Error() != c.want {
			t.Errorf("err = %v, want %q", err, c.want)
		}
		if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
			t.Error("a refused delete changed the folder")
		}
	}
}

func TestDeleteProfileRefuses(t *testing.T) {
	dir := folder(t, map[string]string{
		"profiles/desktop.toml":             "[devices]\nkb7 = 0\n",
		"devices/kb7/profiles/desktop.toml": "",
	})
	base := fileVersion(t, dir, "devices/kb7/profiles/desktop.toml")
	if _, err := DeleteProfile(dir, 0, "0000000000000000", DeleteOpts{Files: true}); !errors.Is(err, ErrChanged) {
		t.Errorf("stale base: %v", err)
	}
	if _, err := DeleteProfile(dir, 1, base, DeleteOpts{Files: true}); err == nil || err.Error() != "There is no layout for profile 2." {
		t.Errorf("missing slot: %v", err)
	}
	if _, err := DeleteProfile(dir, 0, base, DeleteOpts{Files: true}); err == nil || err.Error() != "The last profile can't be deleted." {
		t.Errorf("last profile: %v", err)
	}
}

func TestNewProfile(t *testing.T) {
	dir := profileFolder(t, nil)
	n, res, err := NewProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || res.Change != Apply || !res.Written {
		t.Errorf("slot %d, result %+v", n, res)
	}
	if g := gameOf(t, dir, "profiles/profile-3.toml"); g.Name != "Profile 3" || g.Program != "" || g.Devices["kb7"] != int64(2) {
		t.Errorf("game = %+v", g)
	}
	for want := byte(3); want <= 4; want++ {
		if n, _, err := NewProfile(dir); err != nil || n != want {
			t.Fatalf("slot %d, %v; want %d", n, err, want)
		}
	}
	if _, _, err := NewProfile(dir); !errors.Is(err, ErrProfilesFull) || err.Error() != fiveProfiles {
		t.Errorf("sixth profile: %v", err)
	}
	cfg := mustLoad(t, dir)
	if len(cfg.Profiles) != 5 || cfg.DesktopProfile() != 0 {
		t.Errorf("profiles %d, desktop %d", len(cfg.Profiles), cfg.DesktopProfile())
	}
}

// The first profile of a new, empty configuration folder, as the installer
// leaves it: Desktop's.
func TestNewProfileInAnEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	n, res, err := NewProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 || res.Change != Apply || !res.Written {
		t.Errorf("slot %d, result %+v", n, res)
	}
	cfg, err := layout.Load(dir)
	if err != nil || len(cfg.Profiles) != 1 || cfg.Profiles[0].Number != 0 || cfg.Desktop == nil {
		t.Fatalf("after the first profile: %+v, %v", cfg, err)
	}
	if !strings.HasSuffix(filepath.ToSlash(cfg.Profiles[0].File), "devices/kb7/profiles/desktop.toml") || len(cfg.Games) != 0 {
		t.Errorf("profile %+v, games %+v", cfg.Profiles[0], cfg.Games)
	}
}

func TestProfileCallsRewriteFirst(t *testing.T) {
	// A KB7 profile call on a folder with its layouts in the root rewrites
	// it first.
	dir := folder(t, map[string]string{
		"desk.toml":             "profile = 0\nname = \"Desk\"\n",
		"profiles/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
	})
	n, res, err := NewProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	// The hand-written files of before are in backup/changed/.
	if n != 1 || len(res.Backups) != 2 {
		t.Fatalf("n = %d, result %+v", n, res)
	}
	cfg := mustLoad(t, dir)
	if cfg.Legacy || cfg.Desktop.ShortName != "Desk" || profileOf(cfg, 0).Name != "Desk" || profileOf(cfg, 1).Name != "Profile 2" {
		t.Fatalf("after: %+v %+v", cfg.Desktop, cfg.Profiles)
	}
}
