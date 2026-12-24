// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func size(place string, lines float64) Finding {
	return Finding{Rule: 3, Place: place, What: "lines", Number: lines, Limit: 600, Step: 50, Says: number(lines) + " lines", Fix: "Split it by subject."}
}

func entry(place string, number float64) Exception {
	return Exception{Rule: 3, Place: place, What: "lines", Number: number, Reason: "Not split yet", Date: "2026-12-01"}
}

func TestCompare(t *testing.T) {
	for name, c := range map[string]struct {
		entries []Exception
		finding Finding
		want    string
	}{
		"at the entry":  {[]Exception{entry("a.js", 700)}, size("a.js", 700), ""},
		"under it":      {[]Exception{entry("a.js", 700)}, size("a.js", 640), ""},
		"over it":       {[]Exception{entry("a.js", 700)}, size("a.js", 701), "a.js: 701 lines, and its entry in standards.toml allows 700 (rule 3). Split it by subject."},
		"without one":   {nil, size("a.js", 601), "a.js: 601 lines, and 600 is the most (rule 3). Split it by subject."},
		"another's":     {[]Exception{entry("b.js", 600)}, size("a.js", 601), "a.js: 601 lines, and 600 is the most (rule 3). Split it by subject."},
		"with the line": {nil, Finding{Rule: 15, Place: "a.js", What: "innerHTML", Number: 1, At: "a.js:7", Times: true, Says: "innerHTML is used", Fix: "Use textContent."}, "a.js:7: innerHTML is used (rule 15). Use textContent."},
		"twice":         {nil, Finding{Rule: 4, Place: "a", What: "device kb7", Number: 2, At: "a/b.go:7", Times: true, Says: "a names the device kb7", Fix: "Ask."}, "a/b.go:7: a names the device kb7 2 times (rule 4). Ask."},
		"once more": {
			[]Exception{{Rule: 4, Place: "a", What: "device kb7", Number: 2}},
			Finding{Rule: 4, Place: "a", What: "device kb7", Number: 3, At: "a/b.go:7", Times: true, Says: "a names the device kb7", Fix: "Ask."},
			"a: a names the device kb7 3 times, and its entry in standards.toml allows 2 (rule 4). Ask.",
		},
		"nothing to say": {nil, Finding{Rule: 3, Place: "a.js", What: "lines", Number: 600, Limit: 600}, ""},
	} {
		got := strings.Join(worse(c.entries, []Finding{c.finding}), "\n")
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, c.want)
		}
	}
}

func TestTightenOnlyLowers(t *testing.T) {
	got := tighten(
		[]Exception{entry("near.js", 650), entry("better.js", 900), entry("worse.js", 700), entry("same.js", 700), entry("gone.js", 700), entry("small.js", 700)},
		[]Finding{size("better.js", 777), size("worse.js", 850), size("same.js", 690), size("small.js", 590), size("near.js", 591), size("new.js", 900)})
	want := []Exception{entry("near.js", 650), entry("better.js", 800), entry("same.js", 700), entry("worse.js", 700)}
	if !sameEntries(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestTakeNamesWhatItRaises(t *testing.T) {
	got := take(
		[]Exception{entry("better.js", 900), entry("worse.js", 700)},
		[]Finding{size("better.js", 777), size("worse.js", 850), size("new.js", 611)}, "Merged the notice", "2026-12-24")
	raised, added := entry("worse.js", 900), entry("new.js", 650)
	raised.Reason, raised.Date = "Not split yet. Raised from 700 to 900: Merged the notice", "2026-12-24"
	added.Reason, added.Date = "Merged the notice", "2026-12-24"
	if want := []Exception{entry("better.js", 800), added, raised}; !sameEntries(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestASmallFixFits(t *testing.T) {
	for n, want := range map[float64]float64{601: 650, 640: 650, 641: 700, 649: 700, 650: 700, 4287: 4300} {
		if got := size("a.js", n).entry(); got != want {
			t.Errorf("an entry for %v lines is %v, want %v", n, got, want)
		}
	}
	if got := (Finding{Number: 3}).entry(); got != 3 {
		t.Errorf("a count is %v, want 3", got)
	}
}

func TestListProblems(t *testing.T) {
	bad := func(change func(*Exception)) List {
		e := entry("a.js", 700)
		change(&e)
		return List{Exceptions: []Exception{e}}
	}
	for want, l := range map[string]List{
		"":                       {Exceptions: []Exception{entry("a.js", 700)}},
		"has no reason":          bad(func(e *Exception) { e.Reason = " " }),
		"has no date":            bad(func(e *Exception) { e.Date = "yesterday" }),
		"has no number above 0":  bad(func(e *Exception) { e.Number = 0 }),
		"has no place":           bad(func(e *Exception) { e.Place = "" }),
		"rule 99 has no check":   bad(func(e *Exception) { e.Rule = 99 }),
		"stands twice":           {Exceptions: []Exception{entry("a.js", 700), entry("a.js", 800)}},
		"data file a.go has no ": {Data: []Data{{File: "a.go", Date: "2026-12-24"}}},
	} {
		got := strings.Join(l.problems(), "\n")
		if want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestTheListKeepsItsForm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "standards.toml")
	short := Exception{Rule: 12, Place: "app.css", What: `--accent on "x"`, Number: 1.93, Reason: "Colors the step numbers", Date: "2026-12-24"}
	l := List{
		Data:       []Data{{File: "a.go", Reason: "A table", Date: "2026-12-24"}},
		Exceptions: []Exception{short, entry("b.js", 700), entry("a.js", 650)},
	}
	if err := l.save(path); err != nil {
		t.Fatal(err)
	}
	got, err := loadList(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Exception{entry("a.js", 650), entry("b.js", 700), short}; !sameEntries(got.Exceptions, want) || len(got.Data) != 1 || got.Data[0] != l.Data[0] {
		t.Errorf("got %v", got)
	}
	first, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(first), "# SPDX-License-Identifier: GPL-2.0-or-later\n") || !strings.Contains(string(first), "number = 650\n") {
		t.Errorf("the file is\n%s", first)
	}
	crlf := strings.ReplaceAll(string(first), "\n", "\r\n")
	if err := os.WriteFile(path, []byte(crlf), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := got.save(path); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(path); string(again) != crlf {
		t.Errorf("a second save changed the file:\n%s", again)
	}
}

func TestAnUnknownKeyIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "standards.toml")
	if err := os.WriteFile(path, []byte("[[exception]]\nrule = 3\nplaace = \"a\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadList(path); err == nil || !strings.Contains(err.Error(), "plaace") {
		t.Errorf("got %v", err)
	}
}

func TestChanges(t *testing.T) {
	raised := entry("raised.js", 900)
	got := changes(
		[]Exception{entry("raised.js", 700), entry("lower.js", 900), entry("gone.js", 700)},
		[]Exception{raised, entry("lower.js", 700), entry("new.js", 650)})
	want := []string{
		"raised from 700 to 900 without a new reason: rule 3, raised.js, lines (2026-12-01: Not split yet)",
		"new, 650: rule 3, new.js, lines (2026-12-01: Not split yet)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}
