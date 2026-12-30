// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestCallsOfEveryPage, TestRecordingEndsWithThePage, TestRedrawWaitsForADragOnEveryPage, TestEditOfAKB7Profile,
		TestMixerAsksOnlyWhileItIsSeen, TestQuestionGoesWithItsPage, TestSaveOfTwoPagesAtOnce,
	)
}

func (p *page) reads() string {
	p.t.Helper()
	var out []string
	for _, c := range p.calls()[p.from:] {
		var args map[string]any
		if json.Unmarshal(c.Args, &args) != nil || strings.HasPrefix(c.Call, "__") || c.Call == "renderButton" || args["values"] != nil {
			continue
		}
		name := c.Call
		for _, key := range []string{"device", "profile", "id"} {
			if v, ok := args[key]; ok {
				name += " " + strings.TrimSuffix(strings.TrimPrefix(text(p.t, v), `"`), `"`)
			}
		}
		out = append(out, name)
	}
	p.fromNow()
	return strings.Join(out, ", ")
}

func TestCallsOfEveryPage(t *testing.T) {
	const (
		kb7    = "deviceProfile kb7 1, deviceLight kb7 1"
		mouse  = "service g703, mouse g703"
		pad    = "service displaypad, deviceProfile displaypad profiles/space-trader.toml"
		board  = "service motherboard"
		settle = 100 * time.Millisecond
	)
	and := func(more string) string { return kb7 + ", " + more }
	type calls struct{ visit, tab, state, away, focus, again, back string }
	device := func(own string) calls {
		return calls{state: and(own), away: and(own), focus: and(own), again: "state, " + and(own)}
	}
	padTab := device(pad)
	padTab.visit = "deviceProfile displaypad profiles/space-trader.toml, service displaypad"
	mouseTab := calls{visit: mouse, state: kb7, away: and(mouse), focus: and(mouse), again: "state, " + and(mouse), back: mouse}
	settings := calls{visit: "settings, plugins", state: kb7, away: kb7, focus: kb7, again: "state, " + kb7, back: "settings, plugins"}
	kb7Tab := calls{state: kb7, away: kb7, focus: kb7, again: "state, " + kb7}
	withTab := func(c calls, tab, back string) calls {
		c.tab, c.back = tab, back
		return c
	}
	defaults := calls{tab: "defaults kb7", state: and("defaults kb7"), away: and("defaults kb7"), focus: and("defaults kb7"), again: "state, " + and("defaults kb7"), back: "defaults kb7"}
	boardTab := device(board)
	boardTab.visit, boardTab.back = board, board
	mixer := withTab(kb7Tab, "mixer", "mixer")
	mixer.again = ""
	want := map[string]calls{
		"desktop":                         {"gameProfile desktop", "", and("gameProfile desktop"), and("gameProfile desktop"), and("gameProfile desktop"), "state, " + and("gameProfile desktop"), ""},
		"game:profiles/space-trader.toml": {"gameProfile profiles/space-trader.toml, runningPrograms", "", and("gameProfile profiles/space-trader.toml"), and("gameProfile profiles/space-trader.toml"), and("gameProfile profiles/space-trader.toml"), "state, " + and("gameProfile profiles/space-trader.toml, runningPrograms"), ""},
		"new":                             {"gameProfile , runningPrograms, keptGameProfiles", "", and("gameProfile "), and("gameProfile "), and("gameProfile "), "state, " + and("gameProfile , runningPrograms, keptGameProfiles"), ""},
		"buttons":                         kb7Tab,
		"lighting":                        withTab(kb7Tab, "lightFrames", ""),
		"mixer":                           mixer,
		"screen":                          kb7Tab,
		"advanced":                        defaults,
		"g703:buttons":                    mouseTab,
		"g703:lighting":                   mouseTab,
		"g703:pointer":                    mouseTab,
		"g703:advanced":                   mouseTab,
		"displaypad:buttons":              padTab,
		"displaypad:screen":               withTab(padTab, "renderLockPicture", ""),
		"displaypad:advanced":             padTab,
		"motherboard:lighting":            boardTab,
		"Settings:general":                settings,
		"Settings:devices":                settings,
		"Settings:games":                  settings,
		"Settings:plugins":                settings,
		"Settings:files":                  settings,
		"updates":                         {"update", "", kb7, kb7, kb7, "state, " + kb7, "update"},
	}
	cases := map[string]place{}
	for _, at := range window {
		for _, tab := range at.tabs {
			cases[tab] = place{at.page, []string{tab}}
		}
		if _, listed := want[at.page]; listed {
			cases[at.page] = at
		}
	}
	same(t, "the pages and tabs that are looked at", len(cases), len(want))
	each(t, cases, func(t *testing.T, at place) {
		name := at.page
		p := open(t, screen{})
		p.fromNow()
		p.visitTab(at.page, "")
		var got calls
		got.visit = p.reads()
		if at.tabs != nil {
			name = at.tabs[0]
			clicking(keyed("tab:" + name))(p)
			got.tab = p.reads()
		}
		after := func(what func()) string {
			what()
			p.forward(settle)
			return p.reads()
		}
		unchanged := map[bool]string{true: "mixer"}[name == "mixer"]
		same(t, "after a state that changes nothing", after(func() { p.become(calm) }), unchanged)
		got.state = after(func() { p.become("away") })
		got.away = after(func() { p.become("nothing connected") })
		p.become(calm)
		p.forward(time.Second)
		p.fromNow()
		got.focus = after(func() { p.js(`window.dispatchEvent(new Event("focus")), 0`, nil) })
		if name != "mixer" {
			p.silent("openHelp", clicking(keyed("nav:help")))
			p.fromNow()
			got.again = after(func() { p.release("alive", 1) })
			p.release("openHelp", 1)
		}
		p.visitTab(map[bool]string{true: "new", false: "motherboard"}[at.page == "motherboard"], "")
		p.fromNow()
		p.visitTab(at.page, "")
		got.back = p.reads()
		for what, v := range byName(map[string][2]string{
			"on the visit": {got.visit, want[name].visit}, "on the tab": {got.tab, want[name].tab}, "after another state": {got.state, want[name].state},
			"after the devices went away": {got.away, want[name].away}, "after the focus": {got.focus, want[name].focus},
			"after a silence": {got.again, want[name].again}, "on the next visit": {got.back, want[name].back},
		}) {
			same(t, "the calls "+what, v[0], v[1])
		}
	})
}

const kb7Record = "#main .bcaps ~ .bsmall[aria-pressed]"

func TestRecordingEndsWithThePage(t *testing.T) {
	each(t, map[string]struct {
		page, tab, start, record string
		first                    []string
		leave                    string
	}{
		"the G703, another page": {"g703", "g703:buttons", "Record", `[data-key="mp:record:3"]`, []string{keyed("mp:part:b3"), keyed("mp:choice:3:key")}, "nav:desktop"},
		"the KB7, another page":  {"kb7", "lighting", "Record key", kb7Record, []string{".lpart:nth-child(4) .lpart-name"}, "nav:desktop"},
		"the KB7, another tab":   {"kb7", "lighting", "Record key", kb7Record, []string{".lpart:nth-child(4) .lpart-name"}, "tab:buttons"},
	}, func(t *testing.T, c struct {
		page, tab, start, record string
		first                    []string
		leave                    string
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		clicking(append(c.first, c.record)...)(p)
		if p.say(c.record) == c.start {
			t.Fatal("nothing records")
		}
		bar := p.seen().Bar
		clicking(keyed(c.leave))(p)
		p.chord("KeyQ")
		p.forward(time.Second)
		if strings.HasPrefix(c.leave, "nav:") {
			p.visitTab(c.page, "")
		}
		clicking(keyed("tab:" + c.tab))(p)
		same(t, "the button afterward", p.say(c.record), c.start)
		same(t, "what is unsaved", p.seen().Bar, bar)
	})
}
func TestRedrawWaitsForADragOnEveryPage(t *testing.T) {
	cases := map[string]place{}
	for _, at := range window {
		cases[at.page] = at
	}
	each(t, cases, func(t *testing.T, at place) {
		p := open(t, screen{})
		p.visitTab(at.page, "")
		for start, end := range byName(map[string]string{"dragstart": "dragend", "previewdragstart": "previewdragend"}) {
			event := func(name string) {
				p.js(`document.dispatchEvent(new Event("`+name+`")), 0`, nil)
				p.forward(0)
			}
			before := p.say("#main")
			event(start)
			p.become("away")
			p.forward(time.Second)
			same(t, "the status during "+start, p.seen().Status, goesOn)
			same(t, "the page during "+start, p.say("#main"), before)
			event(end)
			same(t, "the status after "+end, p.seen().Status, "KB7 not connected")
			p.become(calm)
			p.forward(time.Second)
			same(t, "the page once the KB7 is back", p.say("#main"), before)
		}
	})
}

func TestEditOfAKB7Profile(t *testing.T) {
	const edit = "#main .gdevice .bsmall:nth-of-type(2)"
	each(t, map[string]struct {
		game, place string
		before      func(*page)
	}{
		"from another tab":               {"game:profiles/deep-dive.toml", "profile:2", func(p *page) { p.visitTab("kb7", "lighting") }},
		"from another profile":           {aGame, "profile:1", func(p *page) { p.visitTab("kb7", "mixer"); clicking(chip(1))(p) }},
		"while a free place is chosen":   {"game:profiles/deep-dive.toml", "profile:2", func(p *page) { p.visitTab("kb7", "buttons"); clicking(chip(5))(p) }},
		"after a new profile of the KB7": {"desktop", "profile:0", func(p *page) { p.visitTab("kb7", "buttons"); p.addProfile() }},
	}, func(t *testing.T, c struct {
		game, place string
		before      func(*page)
	}) {
		p := open(t, screen{})
		c.before(p)
		p.visitTab(c.game, "")
		clicking(edit)(p)
		got := p.seen()
		same(t, "the page", got.Page+" "+got.Tab, "kb7 buttons")
		same(t, "the profile", p.shownProfile(), c.place)
		same(t, "the errors", got.Errors, []string{})
	})
	t.Run("with unsaved changes", func(t *testing.T) {
		p := open(t, screen{})
		p.editShortName("ST")
		clicking(edit)(p)
		p.bar("after Edit", leavingGame)
		same(t, "the page after Edit", p.seen().Page, aGame)
		clicking(saveKeep, edit, saveDiscard)(p)
		same(t, "the page after Discard", p.seen().Page+" "+p.shownProfile(), "kb7 profile:1")
		p.bar("after Discard", "")
	})
}

func TestMixerAsksOnlyWhileItIsSeen(t *testing.T) {
	p := open(t, screen{})
	turn := func(to string) {
		p.js(`Object.defineProperty(document, "visibilityState", { value: "`+to+`", configurable: true }), document.dispatchEvent(new Event("visibilitychange")), 0`, nil)
		p.forward(0)
	}
	asks := func(when string, want bool) {
		p.fromNow()
		p.forward(3 * time.Second)
		same(t, "asks "+when, len(p.asked("mixer")) > 0, want)
	}
	p.visitTab("kb7", "mixer")
	asks("on its tab", true)
	turn("hidden")
	asks("while the window is hidden", false)
	turn("visible")
	asks("when the window shows again", true)
	clicking(keyed("tab:screen"))(p)
	asks("on another tab", false)
	turn("visible")
	asks("on another tab when the window shows again", false)
	clicking(keyed("tab:mixer"), keyed("nav:desktop"))(p)
	asks("on another page", false)
	turn("visible")
	asks("on another page when the window shows again", false)
	p.visitTab("kb7", "")
	asks("back on its page", true)
	p.become("without KB7")
	asks("while the KB7 is switched off", false)
}

func TestQuestionGoesWithItsPage(t *testing.T) {
	each(t, map[string]struct{ page, tab, ask string }{
		"the KB7":  {"kb7", "advanced", ".sact .danger"},
		"the G703": {"g703", "g703:advanced", keyed("mp:restore")},
	}, func(t *testing.T, c struct{ page, tab, ask string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		clicking(c.ask)(p)
		if p.seen().dialog() == "" {
			t.Fatal("no question is open")
		}
		p.become("all off")
		p.forward(time.Second)
		p.dialog("without its page", "")
		same(t, "the page", p.seen().Page+" "+p.seen().Tab, "settings Settings:devices")
	})
}

func TestSaveOfTwoPagesAtOnce(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:screen")
	savedPages["DisplayPad, Screen"].change(p)
	p.forward(time.Second)
	p.become("without pad")
	p.forward(time.Second)
	p.deleteAt(1)
	p.become(calm)
	p.forward(time.Second)
	p.bar("with both changed", "You have unsaved changes in Buttons and DisplayPad. / Undo / Save / Discard")
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the calls", p.savesAsked(), "saveBegin saveDeviceProfile saveDisplayPad saveEnd")
	p.bar("after the save", "")
	same(t, "the page", p.seen().Page, "kb7")
}
