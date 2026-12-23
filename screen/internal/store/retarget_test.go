// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"strings"
	"testing"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

func TestRetarget(t *testing.T) {
	to := func(key, value string) string {
		if key == "default" {
			return strings.Replace(value, "games/", "profiles/", 1)
		}
		return paths.NewMedia(value)
	}
	for _, c := range []struct{ name, in, want string }{
		{"double quotes", "symbol = \"symbols/x.png\"\n", "symbol = \"media/symbols/x.png\"\n"},
		{"single quotes", "picture = 'pictures/x.png'\n", "picture = \"media/pictures/x.png\"\n"},
		{"backslashes in single quotes", "symbol = 'symbols\\a\\x.png'\n", "symbol = \"media/symbols/a/x.png\"\n"},
		{"backslashes in double quotes", "symbol = \"symbols\\\\x.png\"\n", "symbol = \"media/symbols/x.png\"\n"},
		{"font", "font = \"fonts/x.ttf\"\n", "font = \"media/fonts/x.ttf\"\n"},
		{"lock picture", "lock_picture = \"displaypad/x.png\"\n", "lock_picture = \"media/pictures/x.png\"\n"},
		{"default", "default = \"games/sc.toml\"\n", "default = \"profiles/sc.toml\"\n"},
		{"spacing", "\tsymbol\t=   \"symbols/x.png\"  \n\n\n", "\tsymbol\t=   \"media/symbols/x.png\"  \n\n\n"},
		{"comment on the line", "symbol = \"symbols/x.png\" # my \"symbol\"\n", "symbol = \"media/symbols/x.png\" # my \"symbol\"\n"},
		{"comments alone", "# Mine.\n\nsymbol = \"symbols/x.png\"\n# The end.\n", "# Mine.\n\nsymbol = \"media/symbols/x.png\"\n# The end.\n"},
		{"a key that is commented out", "# symbol = \"symbols/x.png\"\ntitle = \"A\"\n", "# symbol = \"media/symbols/x.png\"\ntitle = \"A\"\n"},
		{"CRLF", "# Mine.\r\nsymbol = \"symbols/x.png\"\r\ntitle = \"A\"\r\n", "# Mine.\r\nsymbol = \"media/symbols/x.png\"\r\ntitle = \"A\"\r\n"},
		{"no newline at the end", "title = \"A\"\nsymbol = 'symbols/x.png'", "title = \"A\"\nsymbol = \"media/symbols/x.png\""},
		{"byte order mark", "\ufeffsymbol = \"symbols/x.png\"\n", "\ufeffsymbol = \"media/symbols/x.png\"\n"},
		{"inline tables", "button = [{page = 1, symbol = \"symbols/x.png\"},{picture='pictures/y.png',page = 2}]\n",
			"button = [{page = 1, symbol = \"media/symbols/x.png\"},{picture=\"media/pictures/y.png\",page = 2}]\n"},
		{"tables", "[[button]]\nsymbol = \"symbols/x.png\"\n\n[[button]]\npicture = \"pictures/y.png\"\nat = [1, 2.5, 2026-12-01]\n",
			"[[button]]\nsymbol = \"media/symbols/x.png\"\n\n[[button]]\npicture = \"media/pictures/y.png\"\nat = [1, 2.5, 2026-12-01]\n"},
		{"accent", "picture = \"pictures/caf\u00e9.png\"\n", "picture = \"media/pictures/caf\u00e9.png\"\n"},
		{"a title with a path in it", "title = 'a symbol = \"symbols/x.png\"'\nsymbol = \"symbols/y.png\"\n", ""},
		{"a path in a multi-line string", "title = \"\"\"\nsymbol = \"symbols/x.png\"\n\"\"\"\n", ""},
		{"a multi-line path", "symbol = \"\"\"symbols/x.png\"\"\"\n", ""},
		{"broken", "symbol = \"symbols/x.png\"\ntitle =\n", ""},
		{"a quoted key", "\"symbol\" = \"symbols/x.png\"\n", ""},
		{"another key", "my_symbol = \"symbols/x.png\"\ntitle = \"symbols/x.png\"\n", ""},
		{"nothing to change", "# Mine.\r\nfont = 'Orbitron'\nsymbol = 'media/symbols/x.png'\n", ""},
		{"empty", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := c.want
			if want == "" {
				want = c.in
			}
			if got := string(retarget([]byte(c.in), to)); got != want {
				t.Errorf("got  %q\nwant %q", got, want)
			}
		})
	}
}
