// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func put(t *testing.T, p string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(p), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		rel   string
		want  string
	}{
		{"only new, new form", []string{"media/pictures/x.png"}, "media/pictures/x.png", "media/pictures/x.png"},
		{"only new, old form", []string{"media/pictures/x.png"}, "pictures/x.png", "media/pictures/x.png"},
		{"only old, new form", []string{"pictures/x.png"}, "media/pictures/x.png", "pictures/x.png"},
		{"only old, old form", []string{"pictures/x.png"}, "pictures/x.png", "pictures/x.png"},
		{"both, the old one newer", []string{"media/symbols/x.png", "symbols/x.png"}, "symbols/x.png", "media/symbols/x.png"},
		{"both, new form", []string{"media/symbols/x.png", "symbols/x.png"}, "media/symbols/x.png", "media/symbols/x.png"},
		{"a folder in the new place", []string{"media/pictures/x.png/y.png", "pictures/x.png"}, "pictures/x.png", "pictures/x.png"},
		{"DisplayPad, moved", []string{"media/pictures/x.png"}, "displaypad/x.png", "media/pictures/x.png"},
		{"DisplayPad, in its old place", []string{"displaypad/x.png"}, "displaypad/x.png", "displaypad/x.png"},
		{"DisplayPad, subfolder", []string{"media/pictures/icons/x.png"}, "displaypad/icons/x.png", "media/pictures/icons/x.png"},
		{"background", []string{"media/backgrounds/x.jpg"}, "backgrounds/x.jpg", "media/backgrounds/x.jpg"},
		{"font", []string{"media/fonts/x.ttf"}, "fonts/x.ttf", "media/fonts/x.ttf"},
		{"backslashes", []string{"media/pictures/a/x.png"}, `pictures\a\x.png`, "media/pictures/a/x.png"},
		{"other case", []string{"media/pictures/x.png"}, "Pictures/x.png", "media/pictures/x.png"},
		{"dots", []string{"media/pictures/x.png"}, "./pictures/a/../x.png", "media/pictures/x.png"},
		{"neither", nil, "symbols/x.png", "media/symbols/x.png"},
		{"neither, DisplayPad", nil, "displaypad/x.png", "media/pictures/x.png"},
		{"no folder", []string{"x.png"}, "x.png", "x.png"},
		{"another folder", []string{"own/x.png"}, "own/x.png", "own/x.png"},
		{"outside the folder", []string{"../x.png"}, "../x.png", "../x.png"},
		{"not outside through an old folder", nil, "pictures/../../x.png", "../x.png"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "config")
			at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			for i, rel := range c.files {
				put(t, Path(dir, rel), at.Add(time.Duration(i)*time.Hour))
			}
			if got, want := Find(dir, c.rel), Path(dir, c.want); got != want {
				t.Errorf("Find(%q) = %q, want %q", c.rel, got, want)
			}
		})
	}
}

func TestFindFullPath(t *testing.T) {
	dir := t.TempDir()
	full := filepath.Join(t.TempDir(), "pictures", "x.png")
	put(t, full, time.Now())
	got := Find(dir, full)
	if want := Path(dir, full); got != want {
		t.Errorf("Find(%q) = %q, want %q", full, got, want)
	}
	if _, err := os.Stat(got); err == nil {
		t.Errorf("%q is taken as a file of the folder", full)
	}
}

func TestIsInside(t *testing.T) {
	for rel, want := range map[string]bool{
		"media/symbols/x.png": true, "symbols/x.png": true, `symbols\x.png`: true, "./pictures/a/../x.png": true, "x.png": true, "..x.png": true,
		"../x.png": false, `..\x.png`: false, "symbols/../../x.png": false, `media\..\..\x.png`: false, "/x.png": false, "..": false, "": false,
	} {
		if got := IsInside(rel); got != want {
			t.Errorf("IsInside(%q) = %v, want %v", rel, got, want)
		}
	}
	if full := filepath.Join(t.TempDir(), "x.png"); IsInside(full) {
		t.Errorf("%q counts as a file of the folder", full)
	}
}

func TestOldMedia(t *testing.T) {
	for rel, want := range map[string][]string{
		"media/pictures/x.png":       {"displaypad/x.png", "pictures/x.png"},
		"media/pictures/icons/x.png": {"displaypad/icons/x.png", "pictures/icons/x.png"},
		"media/symbols/x.png":        {"symbols/x.png"},
		"media/fonts/x.ttf":          {"fonts/x.ttf"},
		"pictures/x.png":             nil,
		"x.png":                      nil,
	} {
		got := OldMedia(rel)
		if !slices.Equal(got, want) {
			t.Errorf("OldMedia(%q) = %q, want %q", rel, got, want)
		}
		for _, old := range got {
			if back := NewMedia(old); back != rel {
				t.Errorf("NewMedia(%q) = %q, want %q", old, back, rel)
			}
		}
	}
}

func TestIsOldPath(t *testing.T) {
	for rel, want := range map[string]bool{
		"games/sc.toml":                        true,
		"Games/sc.toml":                        true,
		`games\sc.toml`:                        true,
		"kept/sc/games/sc.toml":                true,
		"kb7/settings.toml":                    true,
		"kb7/.rewrite/ready":                   true,
		"g703/defaults/defaults.toml":          true,
		"displaypad/lock.png":                  true,
		"defaults/p0-buttons.bin":              true,
		"profiles/settings.toml":               true,
		"profiles/sc.toml":                     false,
		"settings.toml":                        false,
		"games":                                false,
		"games.toml":                           false,
		"devices/kb7/settings.toml":            false,
		"devices/kb7/defaults/defaults.toml":   false,
		"media/pictures/x.png":                 false,
		"pictures/x.png":                       false,
		"plugins/settings.toml":                false,
		"backup/games-sc-20261201-120000.toml": false,
		"":                                     false,
	} {
		if got := IsOldPath(rel); got != want {
			t.Errorf("IsOldPath(%q) = %v, want %v", rel, got, want)
		}
	}
}
