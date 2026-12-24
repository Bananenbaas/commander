// SPDX-License-Identifier: GPL-2.0-or-later

package sentence

import "testing"

func TestOne(t *testing.T) {
	for in, want := range map[string]string{
		"":                             "",
		" : ":                          "",
		"the file is gone":             "The file is gone.",
		" the file is gone.\n":         "The file is gone.",
		"the reason follows:":          "The reason follows.",
		"is it there?":                 "Is it there?",
		"stop it!":                     "Stop it!",
		"access: denied":               "Access: denied.",
		"écran noir":                   "Écran noir.",
		"iCUE is running":              "iCUE is running.",
		"kb7.toml is gone":             "kb7.toml is gone.",
		"title_x must be 0 to 1":       "title_x must be 0 to 1.",
		`c:\games\sc.toml is gone`:     `c:\games\sc.toml is gone.`,
		"profiles/sc.toml: bad name":   "profiles/sc.toml: bad name.",
		"3 pictures are left":          "3 pictures are left.",
		`"sc" is not a game profile`:   `"sc" is not a game profile.`,
		"Windows refused it":           "Windows refused it.",
		"media/pictures/a.png is gone": "media/pictures/a.png is gone.",
	} {
		if got := One(in); got != want {
			t.Errorf("One(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJoin(t *testing.T) {
	for _, c := range []struct{ lead, reason, want string }{
		{"Could not save", "", "Could not save."},
		{"Could not save.", "", "Could not save."},
		{"Could not save", "the disk is full", "Could not save. The disk is full."},
		{" Saved! ", "sc.toml is new", "Saved! sc.toml is new."},
		{"Try again?", " : ", "Try again?"},
	} {
		if got := Join(c.lead, c.reason); got != c.want {
			t.Errorf("Join(%q, %q) = %q, want %q", c.lead, c.reason, got, c.want)
		}
	}
}
