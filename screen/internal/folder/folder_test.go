// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"path/filepath"
	"testing"
)

func TestDevicePaths(t *testing.T) {
	for _, c := range []struct{ name, got, want string }{
		{"KB7 folder", KB7.Dir(), "devices/kb7"},
		{"KB7 settings", KB7.Settings(), "devices/kb7/settings.toml"},
		{"KB7 profiles", KB7.Profiles(), "devices/kb7/profiles"},
		{"KB7 defaults", KB7.Defaults(), "devices/kb7/defaults"},
		{"G703 folder", G703.Dir(), "devices/g703"},
		{"G703 defaults", G703.Defaults(), "devices/g703/defaults"},
		{"DisplayPad folder", DisplayPad.Dir(), "devices/displaypad"},
		{"DisplayPad settings", DisplayPad.Settings(), "devices/displaypad/settings.toml"},
		{"DisplayPad profiles", DisplayPad.Profiles(), "devices/displaypad/profiles"},
		{"motherboard folder", Motherboard.Dir(), "devices/motherboard"},
		{"motherboard settings", Motherboard.Settings(), "devices/motherboard/settings.toml"},
		{"settings", SettingsFile, "settings.toml"},
		{"game profiles", Profiles, "profiles"},
		{"Desktop", DesktopFile, "profiles/desktop.toml"},
		{"pictures", Pictures, "media/pictures"},
		{"symbols", Symbols, "media/symbols"},
		{"backgrounds", Backgrounds, "media/backgrounds"},
		{"fonts", Fonts, "media/fonts"},
		{"plugins", Plugins, "plugins"},
		{"changed files", Changed, "backup/changed"},
		{"deleted game profiles", Deleted, "backup/deleted"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}
	dir := t.TempDir()
	if got, want := Path(dir, KB7.Settings()), filepath.Join(dir, "devices", "kb7", "settings.toml"); got != want {
		t.Errorf("Path: %q, want %q", got, want)
	}
}
