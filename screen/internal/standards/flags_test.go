// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"strings"
	"testing"
)

func TestTakeLeavesRoomUnderALimit(t *testing.T) {
	got := take(nil, []Finding{size("at.js", 600), size("near.js", 591), size("small.js", 590)}, "Just under", "2026-12-24")
	if len(got) != 2 || got[0].Place != "at.js" || got[0].Number != 650 || got[1].Place != "near.js" || got[1].Number != 650 {
		t.Errorf("got %v", got)
	}
}

func TestTakeRaisesAgainWithOneNote(t *testing.T) {
	e := entry("a.js", 700)
	e.Reason = "Not split yet. Raised from 650 to 700: The notice"
	got := take([]Exception{e}, []Finding{size("a.js", 760)}, "The switch", "2026-12-24")
	if len(got) != 1 || got[0].Reason != "Not split yet. Raised from 700 to 800: The switch" {
		t.Errorf("got %v", got)
	}
}

func TestTakeAddsNoForbiddenPattern(t *testing.T) {
	f := Finding{Rule: 15, Place: "a.js", What: "innerHTML", Number: 2, Times: true}
	if got := take(nil, []Finding{f}, "merge", "2026-12-24"); len(got) != 0 {
		t.Errorf("added %v", got)
	}
	kept := Exception{Rule: 15, Place: "a.js", What: "innerHTML", Number: 1, Reason: "x", Date: "2026-12-01"}
	if got := take([]Exception{kept}, []Finding{f}, "merge", "2026-12-24"); !sameEntries(got, []Exception{kept}) {
		t.Errorf("raised %v", got)
	}
}

func count(rule int, place, what string, n float64) Finding {
	return Finding{Rule: rule, Place: place, What: what, Number: n, Times: true, Says: "x", Fix: "y"}
}

func counted(rule int, place, what string, n float64) Exception {
	return Exception{Rule: rule, Place: place, What: what, Number: n, Reason: "Not moved yet", Date: "2026-12-01"}
}

func TestEntriesFollowWhatMoved(t *testing.T) {
	long := func(place, name string, lines float64) Finding {
		return Finding{Rule: 3, Place: place, What: "function " + name, Number: lines, Limit: 300, Step: 50}
	}
	was := func(place, name string, lines float64) Exception {
		e := entry(place, lines)
		e.What = "function " + name
		return e
	}
	app := func(n float64) Exception { return counted(4, "app.js", "device kb7", n) }
	for name, c := range map[string]struct {
		entries  []Exception
		findings []Finding
		want     []Exception
	}{
		"a file renamed":       {[]Exception{entry("a/move.go", 700)}, []Finding{size("a/moving.go", 640)}, []Exception{entry("a/moving.go", 650)}},
		"it grew too":          {[]Exception{entry("a/move.go", 700)}, []Finding{size("a/moving.go", 701)}, []Exception{entry("a/move.go", 700)}},
		"the old one is there": {[]Exception{entry("a.go", 700)}, []Finding{size("a.go", 100), size("b.go", 650)}, []Exception{entry("a.go", 700)}},
		"a folder renamed": {
			[]Exception{entry("a/x.go", 700), entry("a/y.go", 800)}, []Finding{size("b/x.go", 650), size("b/y.go", 640)},
			[]Exception{entry("b/x.go", 700), entry("b/y.go", 650)},
		},
		"which one is unclear": {[]Exception{entry("a.go", 700), entry("b.go", 700)}, []Finding{size("c.go", 650)}, []Exception{entry("a.go", 700), entry("b.go", 700)}},
		"a function moved":     {[]Exception{was("app.js", "create", 700)}, []Finding{long("page.js", "create", 650)}, []Exception{was("page.js", "create", 700)}},
		"a function renamed":   {[]Exception{was("app.js", "create", 700)}, []Finding{long("app.js", "make", 650)}, []Exception{was("app.js", "make", 700)}},
		"another in its place": {[]Exception{was("app.js", "create", 700)}, []Finding{long("page.js", "make", 650)}, []Exception{was("app.js", "create", 700)}},
		"a part of the names": {
			[]Exception{app(48)}, []Finding{count(4, "app.js", "device kb7", 40), count(4, "list.js", "device kb7", 8)},
			[]Exception{app(40), counted(4, "list.js", "device kb7", 8)},
		},
		"to one with an entry": {
			[]Exception{app(48), counted(4, "games.js", "device kb7", 3)}, []Finding{count(4, "app.js", "device kb7", 43), count(4, "games.js", "device kb7", 8)},
			[]Exception{app(43), counted(4, "games.js", "device kb7", 8)},
		},
		"more than there was":   {[]Exception{app(48)}, []Finding{count(4, "app.js", "device kb7", 40), count(4, "list.js", "device kb7", 9)}, []Exception{app(48)}},
		"another device":        {[]Exception{app(48)}, []Finding{count(4, "app.js", "device g703", 1)}, []Exception{app(48)}},
		"a class renamed":       {[]Exception{counted(12, "app.css", "width of .a", 1)}, []Finding{count(12, "app.css", "width of .b", 1)}, []Exception{counted(12, "app.css", "width of .b", 1)}},
		"a class that is there": {[]Exception{counted(12, "app.css", "width of .a", 2)}, []Finding{count(12, "app.css", "width of .a", 1), count(12, "app.css", "width of .b", 1)}, []Exception{counted(12, "app.css", "width of .a", 2)}},
	} {
		got, from := moved(c.entries, c.findings)
		if !sameEntries(got, c.want) {
			t.Errorf("%s:\n got %v\nwant %v", name, got, c.want)
		}
		if changed := !sameEntries(c.entries, c.want); changed != (len(from) > 0) {
			t.Errorf("%s: moved from %v", name, from)
		}
	}
}

func TestTheMessageSaysItMayHaveMoved(t *testing.T) {
	got := worse([]Exception{entry("a/move.go", 700)}, []Finding{size("a/moving.go", 640)})
	expect(t, got, `a/moving.go: 640 lines, and 600 is the most (rule 3). Split it by subject. If this is "lines" of a/move.go, moved or renamed, run the check with -moved.`)
}

func TestTheMessageNamesEveryPlace(t *testing.T) {
	c := newCounter(4)
	a, b := source(t, "internal/x/a.go", "package x\n"), source(t, "internal/x/b.go", "package x\n")
	for _, at := range []struct {
		f    *file
		line int
	}{{a, 3}, {a, 9}, {b, 5}} {
		c.add(at.f, at.line, "device kb7", "x names the device kb7", "Ask.")
	}
	got := worse([]Exception{counted(4, "internal/x", "device kb7", 2)}, c.findings)
	expect(t, got, "internal/x: x names the device kb7 3 times, and its entry in standards.toml allows 2 (rule 4). Ask. All places: a.go:3,9 b.go:5.")
}

func TestChangesOfDataFiles(t *testing.T) {
	old := Data{File: "a.go", Reason: "A table", Date: "2026-12-01"}
	got := dataChanges([]Data{old}, []Data{old, {File: "app.css", Reason: "data", Date: "2026-12-24"}})
	expect(t, got, "new data file, without a limit to its size: app.css (2026-12-24: data)")
}

func TestChangesOfLayers(t *testing.T) {
	now := strings.NewReplacer(
		"**Core** (uses Base, Shared): control, store", "**Core** (uses everything): control",
		"layout, light", "layout, light, store, fresh",
		"**Device ids**: kb7, g703", "**Device ids**: kb7",
		"folder, cmd/tool\n", "folder, cmd/tool, control\n",
		"G703**: mouse, modules/logitech", "G703**: mouse",
		"KB7**: run, modules/kb7", "KB7**: run, modules/kb7, modules/logitech",
	).Replace(testLayers)
	expect(t, layerChanges(layersIn(t, testLayers), layersIn(t, testLayers)))
	expect(t, layerChanges(layersIn(t, testLayers), layersIn(t, now)),
		"layers.md: Core may now use everything",
		"layers.md: fresh is new in Shared",
		"layers.md: modules/logitech went from Device, G703 to Device, KB7",
		"layers.md: store went from Core to Shared",
		"layers.md: control may now name every device",
		"layers.md: g703 is no longer a device id")
}
