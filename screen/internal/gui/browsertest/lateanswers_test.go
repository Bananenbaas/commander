// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestLateAnswerAboutTheSettings, TestLateAnswerAboutAnUpdate)
}

const (
	sideGrip    = "#side-grip"
	settingsOff = "Could not read the settings. "
	updatesOff  = "Could not check for updates. Try again later."
	theOffer    = "#main .offer"
	theArrowDot = `[data-key="nav:updates"] .offer-dot`
)

func TestLateAnswerAboutTheSettings(t *testing.T) {
	const first, second = "settings: The drive is gone.", "settings: The file is damaged."
	refused := map[string]object{"settings": {"error": first}}
	each(t, map[string]struct {
		s  screen
		do func(*testing.T, *page)
	}{
		"after the page was left": {do: func(t *testing.T, p *page) {
			p.next("settings", object{"wait": true, "change": object{"theme": "light"}})
			p.visitTab("settings", "")
			p.visitTab("g703", "")
			p.release("settings", 1)
			same(t, "the theme", p.shown().Theme, "dark")
		}},
		"while the page shows": {do: func(t *testing.T, p *page) {
			p.next("settings", object{"wait": true, "change": object{"theme": "light"}})
			p.visitTab("settings", "")
			p.release("settings", 1)
			same(t, "the theme", p.shown().Theme, "light")
		}},
		"refused after the page was left": {s: screen{plans: refused}, do: func(t *testing.T, p *page) {
			p.next("settings", object{"wait": true, "error": second})
			p.visitTab("settings", "")
			p.visitTab("g703", "")
			p.release("settings", 1)
			p.next("settings", object{"wait": true})
			p.visitTab("settings", "")
			same(t, "the errors", p.seen().Errors, []string{settingsOff + "The drive is gone."})
			p.release("settings", 1)
			same(t, "the errors once they are read", p.seen().Errors, []string{})
		}},
		"after a save": {do: func(t *testing.T, p *page) {
			p.next("settings", object{"wait": true, "early": true})
			p.visitTab("settings", "Settings:general")
			clicking(keyed("startWithWindows"))(p)
			p.release("settings", 1)
			same(t, "the switch", p.state(keyed("startWithWindows")), "false")
		}},
		"refused after a save": {s: screen{plans: refused}, do: func(t *testing.T, p *page) {
			p.next("settings", object{"wait": true, "error": second})
			p.visitTab("settings", "")
			p.setFocus(sideGrip)
			p.press("End", 0)
			p.forward(time.Second)
			p.release("settings", 1)
			p.silent("mouse", func(p *page) { p.visitTab("g703", "") })
			p.fromNow()
			p.release("alive", 1)
			p.forward(time.Second)
			same(t, "what is read again", p.asked("settings", "update"), []string{})
			p.release("mouse", 1)
		}},
	}, func(t *testing.T, c struct {
		s  screen
		do func(*testing.T, *page)
	}) {
		c.do(t, open(t, c.s))
	})
}

func TestLateAnswerAboutAnUpdate(t *testing.T) {
	const offered = "Commander v0.9.1 is available / Update"
	upToDate := screen{setup: changes(t, "up to date")}
	found := func(p *page, version string) {
		p.t.Helper()
		p.js("standIn.emit(\"update\", "+text(p.t, object{"current": "v0.9.0", "available": version})+")", nil)
		p.forward(0)
	}
	offers := func(t *testing.T, p *page, when string, want bool) {
		t.Helper()
		same(t, "the offer in the foot "+when, p.visible(".foot-update"), want)
		same(t, "the dot at Updates "+when, p.visible(theArrowDot), want)
	}
	each(t, map[string]struct {
		s  screen
		do func(*testing.T, *page)
	}{
		"found on another page": {s: upToDate, do: func(t *testing.T, p *page) {
			offers(t, p, "at first", false)
			found(p, "v0.9.2")
			offers(t, p, "once it is found", true)
		}},
		"after the page was left": {do: func(t *testing.T, p *page) {
			p.next("update", object{"wait": true, "change": object{"available": "v0.9.9"}})
			p.visitTab("updates", "")
			p.visitTab("g703", "")
			p.release("update", 1)
			p.next("update", object{"wait": true})
			p.visitTab("updates", "")
			same(t, "the offer", p.say(theOffer), offered)
			p.release("update", 1)
		}},
		"refused after the page was left": {do: func(t *testing.T, p *page) {
			p.next("update", object{"wait": true, "error": "context canceled"})
			p.visitTab("updates", "")
			p.visitTab("g703", "")
			p.release("update", 1)
			p.next("update", object{"wait": true})
			p.visitTab("updates", "")
			same(t, "the errors", p.seen().Errors, []string{})
			p.release("update", 1)
		}},
		"after another was found": {do: func(t *testing.T, p *page) {
			p.next("update", object{"wait": true})
			p.visitTab("updates", "")
			found(p, "v0.9.2")
			p.release("update", 1)
			same(t, "the offer", p.say(theOffer), "Commander v0.9.2 is available / Update")
		}},
		"refused after another was found": {do: func(t *testing.T, p *page) {
			p.next("update", object{"wait": true, "error": "context canceled"})
			p.visitTab("updates", "")
			found(p, "v0.9.2")
			p.release("update", 1)
			same(t, "the errors", p.seen().Errors, []string{})
		}},
		"found after a refusal": {do: func(t *testing.T, p *page) {
			p.next("update", object{"error": "context canceled"})
			p.visitTab("updates", "")
			same(t, "the errors", p.seen().Errors, []string{updatesOff})
			found(p, "v0.9.2")
			same(t, "the errors once it is found", p.seen().Errors, []string{})
		}},
		"after the install": {do: func(t *testing.T, p *page) {
			p.visitTab("updates", "")
			offers(t, p, "at first", true)
			p.next("installUpdate", object{"wait": true, "change": object{"available": ""}})
			clicking(keyed("installUpdate"))(p)
			p.release("installUpdate", 1)
			offers(t, p, "after it", false)
			same(t, "the offer", p.say(theOffer), "")
		}},
		"refused at the start, with the settings": {s: screen{plans: map[string]object{
			"settings": {"error": "settings: The drive is gone."}, "update": {"error": "context canceled"},
		}}, do: func(t *testing.T, p *page) {
			offers(t, p, "at first", false)
			p.silent("mouse", func(p *page) { p.visitTab("g703", "") })
			p.fromNow()
			p.release("alive", 1)
			p.forward(time.Second)
			same(t, "what is read again", p.asked("settings", "update"), []string{"settings", "update"})
			offers(t, p, "after that", true)
			p.release("mouse", 1)
		}},
	}, func(t *testing.T, c struct {
		s  screen
		do func(*testing.T, *page)
	}) {
		c.do(t, open(t, c.s))
	})
}
