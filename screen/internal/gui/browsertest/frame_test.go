// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"os"
	"path/filepath"
	"testing"
)

func init() {
	comparedTests = append(comparedTests, TestThemeFollowsWindows, TestThemeChosenInSettings, TestWindowGrowsToShowEverything, TestListThatIsCutShowsWholeOnHover, TestFilesDroppedOnTheWindow)
}

func (p *page) windowsTurns(theme string) {
	p.t.Helper()
	p.js(`window.testTurned = new Promise(function (done) { matchMedia("(prefers-color-scheme: dark)").addEventListener("change", done, { once: true }); }), 0`, nil)
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "prefers-reduced-motion", "value": "reduce"}, {"name": "prefers-color-scheme", "value": theme}}})
	p.js(`testTurned.then(function () { return 0; })`, nil)
	p.forward(0)
}

func (p *page) hasTheme(when, theme string, told ...string) {
	p.t.Helper()
	same(p.t, "the theme "+when, p.shown().Theme, theme)
	same(p.t, "what the frame of the window heard "+when, p.asked("__theme"), told)
	p.fromNow()
}

func TestThemeFollowsWindows(t *testing.T) {
	p := open(t, screen{theme: "system"})
	first, other := "dark", "light"
	if p.shown().Theme == "light" {
		first, other = other, first
	}
	p.hasTheme("at the start", first, `__theme "`+first+`"`)
	p.windowsTurns(other)
	p.hasTheme("after a change in Windows", other, `__theme "`+other+`"`)
	p.windowsTurns(first)
	p.hasTheme("after Windows changed back", first, `__theme "`+first+`"`)
}

func TestThemeChosenInSettings(t *testing.T) {
	p := open(t, screen{theme: "dark"})
	told := []string{`__theme "dark"`}
	if !p.windowsIsDark() {
		told = []string{`__theme "light"`, `__theme "dark"`}
	}
	p.hasTheme("at the start", "dark", told...)
	p.visitTab("settings", "Settings:general")
	clicking(keyed("theme:light"))(p)
	p.hasTheme("after Light", "light", `__theme "light"`)
	clicking(keyed("nav:desktop"))(p)
	p.hasTheme("on another page", "light")
	if p.windowsIsDark() {
		p.windowsTurns("light")
	}
	p.windowsTurns("dark")
	p.hasTheme("after Windows turned dark", "light")
	p.visitTab("settings", "Settings:general")
	clicking(keyed("theme:system"))(p)
	p.hasTheme("after Follow Windows", "dark", `__theme "dark"`)
}

func (p *page) windowsIsDark() bool {
	p.t.Helper()
	var is bool
	p.js(`matchMedia("(prefers-color-scheme: dark)").matches`, &is)
	return is
}

func (p *page) hidden() (page, sidebar int) {
	p.t.Helper()
	var out [2]int
	p.js(`["main", "nav"].map(function (id) { var n = document.getElementById(id); return n.scrollHeight - n.clientHeight; })`, &out)
	return out[0], out[1]
}

func (p *page) heightAsked() int {
	p.t.Helper()
	last := 0
	for _, c := range p.calls()[p.from:] {
		if c.Call == "__height" {
			p.js(string(c.Args), &last)
		}
	}
	p.fromNow()
	return last
}

func TestWindowGrowsToShowEverything(t *testing.T) {
	each(t, map[string]struct {
		page   string
		height int
	}{
		"a long page":                        {"new", 600},
		"a long sidebar beside a short page": {"updates", 400},
	}, func(t *testing.T, c struct {
		page   string
		height int
	}) {
		p := open(t, screen{width: 1150, height: 1400})
		p.visitTab(c.page, "")
		same(t, "the height asked while everything fits", p.heightAsked(), 0)
		p.resize(1150, c.height)
		page, sidebar := p.hidden()
		asked := p.heightAsked()
		same(t, "the height asked in a low window", asked, c.height+max(page, sidebar))
		p.resize(1150, asked)
		page, sidebar = p.hidden()
		same(t, "what is out of sight in the window that grew", max(page, sidebar), 0)
		same(t, "the height asked by then", p.heightAsked(), 0)
	})
}

func TestListThatIsCutShowsWholeOnHover(t *testing.T) {
	const long = "TheGameWithTheLongestNameOfThemAllThatStillStartsFromTheDesktopOfThisComputerWithoutAnyHelp.exe"
	p := open(t, screen{width: 900, height: 760, setup: object{"runningPrograms": object{"programs": []string{"Browser.exe", long}}}})
	p.visitTab("new", "")
	for _, c := range []struct{ program, says string }{{"Browser.exe", ""}, {long, long}, {"Browser.exe", ""}} {
		p.js(`(function (n) { n.value = `+text(t, c.program)+`; n.dispatchEvent(new Event("change")); }(document.getElementById("gp-program")))`, nil)
		p.pointAway()
		p.hover("#gp-program")
		var title string
		p.js(`document.getElementById("gp-program").title`, &title)
		same(t, "the text on hover of "+c.program, title, c.says)
	}
}

func (p *page) dragOver(selector string, data object) []string {
	p.t.Helper()
	at := p.middle(selector)
	for _, kind := range []string{"dragEnter", "dragOver", "dragCancel"} {
		p.do("Input.dispatchDragEvent", object{"type": kind, "x": at.X, "y": at.Y, "data": data})
	}
	p.forward(0)
	var seen []string
	p.js("Array.from(new Set(testDrags.splice(0)))", &seen)
	return seen
}

func TestFilesDroppedOnTheWindow(t *testing.T) {
	file := filepath.Join(t.TempDir(), "dropped.txt")
	if err := os.WriteFile(file, []byte("dropped"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := object{"items": []object{}, "files": []string{file}, "dragOperationsMask": 1}
	words := object{"items": []object{{"mimeType": "text/plain", "data": "words"}}, "dragOperationsMask": 1}
	p := open(t, screen{})
	p.js(`window.testDrags = [], window.addEventListener("dragover", function (e) { testDrags.push(e.defaultPrevented ? "refused, " + e.dataTransfer.dropEffect : "left alone"); })`, nil)
	for _, on := range []string{"#main", "#nav", keyed("place:3")} {
		same(t, "files over "+on, p.dragOver(on, files), []string{"refused, none"})
		same(t, "words over "+on, p.dragOver(on, words), []string{"left alone"})
	}
	var opens bool
	p.js(`(function () {
		var d = new DataTransfer();
		d.items.add(new File(["dropped"], "dropped.txt"));
		return document.getElementById("main").dispatchEvent(new DragEvent("drop", { dataTransfer: d, bubbles: true, cancelable: true }));
	}())`, &opens)
	same(t, "the browser opens a dropped file", opens, false)
}
