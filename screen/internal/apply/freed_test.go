// SPDX-License-Identifier: GPL-2.0-or-later

package apply_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

// TestFreedPlacesInAFolder: in a configuration folder, a game profile taken
// off the KB7 and one deleted from Commander each leave their place with the
// factory name after the next apply, as the store saves them.
func TestFreedPlacesInAFolder(t *testing.T) {
	dir := t.TempDir()
	button := "[[button]]\npage = 1\nposition = 3\ntitle = \"Mail\"\naction = [\"M\"]\n"
	files := map[string]string{
		"profiles/desktop.toml":             "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
		"profiles/sc.toml":                  "name = \"SC\"\nprogram = \"StarCitizen.exe\"\norder = 1\n[devices]\nkb7 = 1\n",
		"profiles/dayz.toml":                "name = \"DayZ\"\nprogram = \"DayZ.exe\"\norder = 2\n[devices]\nkb7 = 2\n",
		"devices/kb7/profiles/desktop.toml": button,
		"devices/kb7/profiles/sc.toml":      button,
		"devices/kb7/profiles/dayz.toml":    button,
	}
	for rel, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func() *layout.Config {
		t.Helper()
		cfg, err := layout.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	version := func(rel string) string {
		t.Helper()
		data, err := store.GameData(dir, rel, true)
		if err != nil {
			t.Fatal(err)
		}
		return store.Version(data)
	}

	f := apply.NewFake(t)
	l := &ledger.Ledger{}
	applyNow := func() apply.Report {
		t.Helper()
		rep, err := apply.Apply(context.Background(), f, load(), l, false, func(string) bool { return false }, nil)
		if err != nil {
			t.Fatalf("Apply: %v", err)
		}
		return rep
	}
	applyNow()
	if got := apply.FakeNames(f); got != [5]string{"Desktop", "SC", "DayZ", "DEFAULT 04", "DEFAULT 05"} {
		t.Fatalf("names %q", got)
	}

	res, err := store.DeleteGame(dir, "profiles/dayz.toml", version("profiles/dayz.toml"), store.DeleteOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != store.Apply {
		t.Errorf("the delete asks for %v, want an Apply", res.Change)
	}
	rep := applyNow()
	if got := apply.FakeNames(f); got != [5]string{"Desktop", "SC", "DEFAULT 03", "DEFAULT 04", "DEFAULT 05"} {
		t.Errorf("names after the delete %q", got)
	}
	if len(rep.Restored) != 1 || rep.Restored[0].Profile != 2 {
		t.Errorf("Restored = %v after the delete", rep.Restored)
	}

	_, res, err = store.SaveGame(dir, "profiles/sc.toml", version("profiles/sc.toml"), store.GameEdit{Name: "SC", Program: "StarCitizen.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != store.Apply {
		t.Errorf("the take off asks for %v, want an Apply", res.Change)
	}
	applyNow()
	if got := apply.FakeNames(f); got != [5]string{"Desktop", "DEFAULT 02", "DEFAULT 03", "DEFAULT 04", "DEFAULT 05"} {
		t.Errorf("names after the take off %q", got)
	}
}
