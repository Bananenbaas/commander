// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCleanText(t *testing.T) {
	for name, w := range map[string]struct{ in, want string }{
		"plain":                             {"  Landing gear ", "Landing gear"},
		"control characters":                {"a\x00b\x1b[31m\u0085c", "ab[31mc"},
		"marks that turn the direction":     {"\u202eetis eht nepO\u202c", "etis eht nepO"},
		"isolates and embeddings":           {"\u2066a\u2067b\u2068c\u2069\u200e\u200f\u061c\u202ad\u202b", "abcd"},
		"a zero width space":                {"\u200b", ""},
		"only invisible characters":         {"\u2060\ufeff\u2800\u3164\u115f\uffa0\u00ad\u180e\u200d\u2028", ""},
		"invisible ones between letters":    {"E\u200bj\u2060e\ufeffct", "Eject"},
		"many accents on one letter":        {"E" + strings.Repeat("\u0301", 40) + "ject", "E\u0301\u0301ject"},
		"accents with something in between": {"E\u0301\u0302\u200d\u0303\u200b\u0304ject", "E\u0301\u0302\u200dject"},
		"an accent without a letter":        {"\u0301\u20ddOpen \u0301it", "Open it"},
		"Vietnamese, letter by letter":      {"Tie\u0302\u0301ng", "Tie\u0302\u0301ng"},
		"Hebrew":                            {"\u05e9\u05dc\u05d5\u05dd", "\u05e9\u05dc\u05d5\u05dd"},
		"Persian with its joiner":           {"\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645"},
		"a family":                          {"\U0001F468\u200d\U0001F469\u200d\U0001F467 \u2764\ufe0f", "\U0001F468\u200d\U0001F469\u200d\U0001F467 \u2764\ufe0f"},
		"joiners on their own":              {"a \u200d\u200c b\u200d\u200d", "a  b"},
		"broken UTF-8":                      {"a\xffb", "ab"},
	} {
		if got := cleanText(w.in, 64); got != w.want {
			t.Errorf("%s: %+q became %+q, want %+q", name, w.in, got, w.want)
		}
	}
	if got := cleanText(strings.Repeat("\u200b", 70)+"abc\u200dd", 4); got != "abc" {
		t.Errorf("cut at 4: %+q", got)
	}
}

func TestInvisibleNameInAHello(t *testing.T) {
	f, err := readFields(json.RawMessage("{\"id\":\"eject\",\"name\":\"\u200b\",\"group\":\"\u202e\",\"warning\":\"\u202e.gnihton seod sihT\"}"))
	if err != nil {
		t.Fatal(err)
	}
	n := reader{m: New(Options{Dir: t.TempDir()}), p: &plug{man: Manifest{ID: "x"}}, kind: kindAction, id: "eject", f: f}.entry("eject")
	if n.Name != "eject" || n.Group != "" || n.Warning != ".gnihton seod sihT" {
		t.Errorf("the entry is %+q, %+q, %+q", n.Name, n.Group, n.Warning)
	}
}
