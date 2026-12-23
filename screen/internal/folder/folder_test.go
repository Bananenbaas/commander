// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"path/filepath"
	"testing"
)

func TestDevicePaths(t *testing.T) {
	for _, c := range []struct{ name, got, want string }{
		{"KB7 folder", KB7.Dir(), "kb7"},
		{"KB7 settings", KB7.Settings(), "kb7/settings.toml"},
		{"KB7 profiles", KB7.Profiles(), "kb7/profiles"},
		{"KB7 defaults", KB7.Defaults(), "defaults"},
		{"G703 folder", G703.Dir(), "g703"},
		{"G703 defaults", G703.Defaults(), "g703/defaults"},
		{"DisplayPad folder", DisplayPad.Dir(), "displaypad"},
		{"DisplayPad settings", DisplayPad.Settings(), "displaypad/settings.toml"},
		{"settings", SettingsFile, "profiles/settings.toml"},
		{"game profiles", Profiles, "games"},
		{"Desktop", DesktopFile, "games/desktop.toml"},
		{"pictures", Pictures, "media/pictures"},
		{"symbols", Symbols, "media/symbols"},
		{"backgrounds", Backgrounds, "media/backgrounds"},
		{"fonts", Fonts, "media/fonts"},
		{"plugins", Plugins, "plugins"},
		{"changed files", Changed, "backup"},
		{"deleted game profiles", Deleted, "kept"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}
	dir := t.TempDir()
	if got, want := Path(dir, KB7.Settings()), filepath.Join(dir, "kb7", "settings.toml"); got != want {
		t.Errorf("Path: %q, want %q", got, want)
	}
}
