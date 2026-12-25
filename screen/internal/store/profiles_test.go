// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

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
	dir := folder(t, map[string]string{
		"desk.toml":             "profile = 0\nname = \"Desk\"\n",
		"profiles/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
	})
	n, res, err := NewProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(res.Backups) != 2 {
		t.Fatalf("n = %d, result %+v", n, res)
	}
	cfg := mustLoad(t, dir)
	if cfg.Legacy || cfg.Desktop.ShortName != "Desk" || profileOf(cfg, 0).Name != "Desk" || profileOf(cfg, 1).Name != "Profile 2" {
		t.Fatalf("after: %+v %+v", cfg.Desktop, cfg.Profiles)
	}
}
