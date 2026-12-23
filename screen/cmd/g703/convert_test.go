// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func oldGames(t *testing.T) (dir, game string) {
	t.Helper()
	dir = t.TempDir()
	game = filepath.Join(dir, "games", "desktop.toml")
	if err := os.Mkdir(filepath.Dir(game), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(game, []byte("name = \"Desktop\"\n[devices]\nkb7 = 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, game
}

func TestImportDefaultsConvertsAnOldFolder(t *testing.T) {
	config, game := oldGames(t)
	backup := filepath.Join(testdata, "sector-0001.bin")
	code, _, errOut := run(t, todaysMouse(t), "import-defaults", config, backup)
	if code != 0 || !strings.Contains(errOut, "configuration folder: converted to the new layout, 1 files") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(config, "profiles", "desktop.toml")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(game); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the old game file: %v", err)
	}
	saved, _, err := mouse.LoadDefaults(config)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Rename(filepath.Join(config, "devices", "g703"), filepath.Join(config, "g703")); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, todaysMouse(t), "import-defaults", config, backup)
	if code != 1 || out != "" || !strings.Contains(errOut, "converted to the new layout") {
		t.Fatalf("beside default settings in the old place: exit %d, %q, %q", code, out, errOut)
	}
	again, _, err := mouse.LoadDefaults(config)
	if err != nil || !bytes.Equal(again.Sectors[1], saved.Sectors[1]) || !bytes.Equal(again.Directory, saved.Directory) {
		t.Errorf("the default settings changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(config, "g703")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the old folder: %v", err)
	}
}

func TestImportDefaultsRefusesAnOldFolderInUse(t *testing.T) {
	config, game := oldGames(t)
	release, err := runlock.Acquire(config)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var out, errOut bytes.Buffer
	open := func() (*hidpp.Device, error) { t.Fatal("opened"); return nil, nil }
	code := realMain([]string{"import-defaults", config, filepath.Join(testdata, "sector-0001.bin")}, &out, &errOut, open, names)
	if want := "g703: " + supervisor.ErrFolderRuns.Error() + "\n"; code != 1 || out.Len() != 0 || errOut.String() != want {
		t.Errorf("exit %d, %q, %q; want 1 and %q", code, out.String(), errOut.String(), want)
	}
	entries, err := os.ReadDir(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "games" && e.Name() != runlock.FileName {
			t.Errorf("%s was written", e.Name())
		}
	}
	if _, err := os.Stat(game); err != nil {
		t.Error(err)
	}
}
