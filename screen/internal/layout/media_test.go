// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type mediaPaths struct{ symbol, picture, font, key, lock string }

func TestMediaPathsOfBothForms(t *testing.T) {
	font, err := os.ReadFile(filepath.Join("..", "picture", "fonts", "Rajdhani-SemiBold.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	now := mediaPaths{"media/symbols/s.png", "media/pictures/p.png", "media/fonts/f.ttf", "media/pictures/k.png", "media/pictures/lock.png"}
	old := mediaPaths{"symbols/s.png", "pictures/p.png", "fonts/f.ttf", "displaypad/k.png", "displaypad/lock.png"}
	for _, c := range []struct {
		name          string
		there, inFile mediaPaths
	}{
		{"new files, new form", now, now},
		{"new files, old form", now, old},
		{"old files, old form", old, old},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := padFolder(t, map[string]string{
				"a.toml": fmt.Sprintf("profile = 0\n[[button]]\npage = 1\nposition = 0\nsymbol = %q\naction = [\"A\"]\n"+
					"[[button]]\npage = 1\nposition = 1\ntitle = \"T\"\nfont = %q\npicture = %q\naction = [\"A\"]\n",
					c.inFile.symbol, c.inFile.font, c.inFile.picture),
				"devices/displaypad/profiles/desktop.toml": fmt.Sprintf("[[button]]\nposition = 0\npicture = %q\naction = [\"A\"]\n", c.inFile.key),
				"devices/displaypad/settings.toml":         fmt.Sprintf("lock_picture = %q\n", c.inFile.lock),
				c.there.symbol:                             "s",
				c.there.picture:                            "p",
				c.there.font:                               string(font),
				c.there.key:                                "k",
				c.there.lock:                               "l",
			})
			cfg, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			pad, err := LoadPad(dir, nil)
			if err != nil {
				t.Fatal(err)
			}
			bs := cfg.Profiles[0].Buttons
			for _, f := range []struct{ what, got, want string }{
				{"symbol", bs[0].Symbol, c.there.symbol},
				{"picture", bs[1].Picture, c.there.picture},
				{"font", bs[1].Font, c.there.font},
				{"DisplayPad picture", pad.Buttons["desktop.toml"][0].Picture, c.there.key},
				{"lock picture", pad.LockPicture, c.there.lock},
			} {
				if want := filepath.Join(dir, filepath.FromSlash(f.want)); f.got != want {
					t.Errorf("%s: %q, want %q", f.what, f.got, want)
				}
			}
		})
	}
}
