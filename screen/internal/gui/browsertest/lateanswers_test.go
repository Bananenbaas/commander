// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestLateAnswerAboutTheSettings, TestLateAnswerAboutAnUpdate,
		TestTwoVisitsToSettings, TestTwoVisitsToUpdates, TestSettingsReadBeforeTheLogFolderChanged)
}

const (
	sideGrip    = "#side-grip"
	settingsOff = "Could not read the settings. "
	updatesOff  = "Could not check for updates. Try again later."
	theOffer    = "#main .offer"
	theArrowDot = `[data-key="nav:updates"] .offer-dot`
)

type visitAnswers struct {
	first, second object
	newerFirst    bool
}

func (a visitAnswers) give(p *page, name, call string, check func(bool)) {
	p.t.Helper()
	p.next(call, with(a.first, "wait", true))
	p.visitTab(name, "")
	p.visitTab("g703", "")
	p.next(call, with(a.second, "after", 1500))
	p.visitTab(name, "")
	if a.newerFirst {
		p.forward(time.Second)
		check(true)
		p.release(call, 1)
	} else {
		p.release(call, 1)
		check(false)
		p.forward(time.Second)
	}
	check(true)
}

func TestTwoVisitsToSettings(t *testing.T) {
	const start = "settings: The drive is gone."
	old := object{"change": object{"theme": "light"}}
	fresh := object{"change": object{"theme": "dark"}}
	firstError := object{"error": "settings: The first read failed."}
	secondError := object{"error": "settings: The second read failed."}
	each(t, map[string]visitAnswers{
		"both read in order":              {old, fresh, false},
		"both read in reverse order":      {old, fresh, true},
		"first refused before the second": {firstError, fresh, false},
		"first refused after the second":  {firstError, fresh, true},
		"second refused after the first":  {old, secondError, false},
		"second refused before the first": {old, secondError, true},
		"both refused in order":           {firstError, secondError, false},
		"both refused in reverse order":   {firstError, secondError, true},
	}, func(t *testing.T, a visitAnswers) {
		p := open(t, screen{plans: map[string]object{"settings": {"error": start}}})
		a.give(p, "settings", "settings", func(secondAnswered bool) {
			if !secondAnswered {
				same(t, "while the second read waits", p.seen().Errors, []string{settingsOff + "The drive is gone."})
			} else if a.second["error"] != nil {
				same(t, "the second refusal", p.seen().Errors, []string{settingsOff + "The second read failed."})
			} else {
				same(t, "the errors", p.seen().Errors, []string{})
				same(t, "the theme", p.shown().Theme, "dark")
			}
		})
	})
}

func TestTwoVisitsToUpdates(t *testing.T) {
	old := object{"change": object{"available": "v0.9.2"}}
	fresh := object{"change": object{"available": "v0.9.3"}}
	refused := object{"error": "context canceled"}
	each(t, map[string]visitAnswers{
		"both read in order":              {old, fresh, false},
		"both read in reverse order":      {old, fresh, true},
		"first refused before the second": {refused, fresh, false},
		"first refused after the second":  {refused, fresh, true},
		"second refused after the first":  {old, refused, false},
		"second refused before the first": {old, refused, true},
		"both refused in order":           {refused, refused, false},
		"both refused in reverse order":   {refused, refused, true},
	}, func(t *testing.T, a visitAnswers) {
		p := open(t, screen{})
		a.give(p, "updates", "update", func(secondAnswered bool) {
			version := "v0.9.1"
			errors := []string{}
			if secondAnswered {
				if a.second["error"] != nil {
					errors = []string{updatesOff}
				} else {
					version = "v0.9.3"
				}
			}
			same(t, "the offer", p.say(theOffer), "Commander "+version+" is available / Update")
			same(t, "the errors", p.seen().Errors, errors)
		})
	})
}

func TestSettingsReadBeforeTheLogFolderChanged(t *testing.T) {
	const path = otherFolder + `\commander.log`
	type pending struct {
		answer object
		retry  bool
	}
	read := object{"wait": true, "early": true}
	refused := object{"wait": true, "error": "settings: The drive is gone."}
	each(t, map[string]pending{
		"read":                     {read, false},
		"refused":                  {refused, false},
		"after a failed full read": {read, true},
	}, func(t *testing.T, c pending) {
		p := open(t, screen{})
		want := []string{}
		if c.retry {
			p.next("settings", object{"error": "settings: The file is damaged."})
			p.visitTab("settings", "")
			p.visitTab("g703", "")
			want = []string{"settings"}
		}
		p.next("settings", c.answer)
		p.visitTab("settings", "Settings:files")
		p.next("changeLogFolder", object{"file": "path", "change": object{"logPath": path}})
		picking("changeLog", nil)(p)
		const log = `#main .row:has([data-key="openLog"]) .path`
		same(t, "the log after the change", p.say(log), path)
		p.release("settings", 1)
		same(t, "the log after the read", p.say(log), path)
		p.silent("mouse", func(p *page) { p.visitTab("g703", "") })
		p.fromNow()
		p.release("alive", 1)
		p.forward(time.Second)
		same(t, "what is read again", p.asked("settings"), want)
		p.release("mouse", 1)
	})
}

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
		"after a silence, with a visit that is over": {s: screen{plans: refused}, do: func(t *testing.T, p *page) {
			light := object{"wait": true, "change": object{"theme": "light"}}
			p.next("settings", light)
			p.silent("mouse", func(p *page) { p.visitTab("g703", "") })
			p.release("alive", 1)
			p.forward(time.Second)
			p.release("mouse", 1)
			p.next("settings", light)
			p.visitTab("settings", "")
			p.visitTab("g703", "")
			p.release("settings", 2)
			same(t, "the theme", p.shown().Theme, "light")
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
		"at the start, with a visit that is over": {s: screen{plans: map[string]object{
			"update": {"wait": true},
		}}, do: func(t *testing.T, p *page) {
			offers(t, p, "at first", false)
			p.next("update", object{"wait": true})
			p.visitTab("updates", "")
			p.visitTab("g703", "")
			p.release("update", 2)
			offers(t, p, "after both", true)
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
