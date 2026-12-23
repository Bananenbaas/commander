// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

func TestDefaultsGoInTheFolderOfTheDevice(t *testing.T) {
	for _, c := range []struct {
		name   string
		device folder.Device
		file   string
		save   func(dir string) error
	}{
		{"the KB7's default settings", folder.KB7, "defaults.toml", func(dir string) error {
			return defaults.Save(dir, defaults.Builtin(), defaults.Info{Taken: time.Now(), Version: "test", Kind: defaults.KindFactory})
		}},
		{"the KB7's rest", folder.KB7, "rest", func(dir string) error {
			return defaults.SetRest(dir, defaults.RestAsIs)
		}},
		{"the G703's default settings", folder.G703, "defaults.toml", func(dir string) error {
			sector := make([]byte, g703.SectorSize)
			return mouse.SaveDefaults(dir, mouse.Snapshot{Directory: sector, Sectors: map[uint16][]byte{1: sector}},
				mouse.Info{Taken: time.Now(), Version: "test", Source: mouse.SourceMouse})
		}},
	} {
		dir := t.TempDir()
		if err := c.save(dir); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "devices", string(c.device), "defaults", c.file)); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestOnlyItsOwnFolderMakesTheKB7Known(t *testing.T) {
	for device, want := range map[folder.Device]bool{folder.KB7: true, folder.G703: false, folder.DisplayPad: false} {
		dir := t.TempDir()
		if err := os.MkdirAll(folder.Path(dir, device.Dir()), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := kb7Files(dir); got != want {
			t.Errorf("a folder with only %s: %v, want %v", device.Dir(), got, want)
		}
	}
}

func TestSettingsDoNotMakeTheKB7Known(t *testing.T) {
	for name, want := range map[string]bool{folder.SettingsFile: false, "kb7-sc.toml": true} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("default = \"profiles/sc.toml\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := kb7Files(dir); got != want {
			t.Errorf("a folder with only %s: %v, want %v", name, got, want)
		}
	}
}
