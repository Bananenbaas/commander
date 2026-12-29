// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestEverestBeforeAndAfterMigration(t *testing.T) {
	dir := migrationFolder(t, nil)
	light := layout.EverestLighting{Effect: "off", Brightness: 75}
	dock := layout.EverestDockDefault()
	if _, err := SaveEverestDock(dir, dock); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveEverest(dir, "kb7-1.toml", &light); err != nil {
		t.Fatal(err)
	}
	check := func(legacy bool) {
		t.Helper()
		cfg := mustLoad(t, dir)
		_, game := cfg.Choose([]string{"StarCitizen.exe"})
		if cfg.Legacy != legacy || game == nil {
			t.Fatalf("legacy %v, game %+v", cfg.Legacy, game)
		}
		file := layout.PadFileOf(game)
		if got, err := layout.LoadEverest(dir, file); err != nil || got == nil || *got != light {
			t.Errorf("%s: %+v %v", file, got, err)
		}
		if got, err := layout.LoadEverestDock(dir); err != nil || got == nil || *got != dock {
			t.Errorf("dock: %+v %v", got, err)
		}
	}
	check(true)
	rewriteNow(t, dir, 0)
	check(false)
}

func TestCopyWithDamagedEverestLighting(t *testing.T) {
	const rel = "devices/everest/profiles/sc.toml"
	const broken = "[lighting"
	dir := scFolder(t, map[string]string{rel: broken})
	_, want := layout.DecodeEverestFile([]byte(broken))
	before := snapshot(t, dir)
	_, res, err := DuplicateGame(dir, "profiles/sc.toml", CopyOpts{})
	if want == nil || err == nil || !strings.Contains(err.Error(), want.Error()) || res.Written {
		t.Fatalf("%+v %v", res, err)
	}
	if got := snapshot(t, dir); got[rel] != before[rel] || len(got) != len(before) {
		t.Fatal(got)
	}
}

func TestEverestProfileFiles(t *testing.T) {
	const rel = "devices/everest/profiles/sc.toml"
	const data = "[lighting]\neffect = 'off'\n"
	dir := scFolder(t, map[string]string{rel: data})
	copyID, _, err := DuplicateGame(dir, "profiles/sc.toml", CopyOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir)["devices/everest/"+copyID]; got != data {
		t.Errorf("copy: %q", got)
	}
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir); got["backup/deleted/sc/"+rel] != data || got[rel] != "" {
		t.Fatal("lighting was not kept with the profile")
	}
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir)[rel]; got != data {
		t.Errorf("restored: %q", got)
	}
	if _, err := SaveEverest(dir, "../sc.toml", nil); err == nil {
		t.Fatal("accepted a path")
	}
	res, err := SaveEverest(dir, "sc.toml", nil)
	if err != nil || len(res.Backups) == 0 || snapshot(t, dir)[rel] != "" {
		t.Fatalf("remove: %+v %v", res, err)
	}
	if !strings.HasPrefix(res.Backups[0], "backup/changed/") {
		t.Fatal(res.Backups)
	}
}
