// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestCallThatGetsNoAnswer, TestCallThatTakesLong, TestAnswerAfterCommanderWasSilent,
		TestCommanderAnswersAgainAtStartup, TestCommanderAnswersAgainOnAGameProfile, TestCommanderAnswersAgainWithUnsavedChanges, TestCommanderAnswersAgainForAnotherTab,
		TestCommanderAnswersAgainWithUnsavedChangesOfTheMouse, TestCommanderAnswersAgainForAPicture,
		TestStateAfterCommanderWasSilent, TestOlderStateAfterCommanderWasSilent,
	)
}

const noSign = "Commander isn't responding."

func TestCallThatGetsNoAnswer(t *testing.T) {
	each(t, map[string]struct {
		page, call string
		begin      func(*page)
		errors     []string
	}{
		"Duplicate": {aGame, "duplicateGameProfile", clicking(duplicate), []string{noSign, "Could not duplicate. " + noSign}},
		"Restore":   {"new", "loadGameProfile", clicking(keptGame), []string{noSign, "Could not restore. " + noSign}},
		"Delete":    {aGame, "deleteGameProfile", clicking(".gacts .danger", dialogGo), []string{noSign, "Could not delete. " + noSign}},
		"Save": {aGame, "saveGameProfile", func(p *page) {
			p.write("#gp-short", "ST")
			clicking(saveButton)(p)
		}, []string{noSign, "Could not save. " + noSign}},
	}, func(t *testing.T, c struct {
		page, call string
		begin      func(*page)
		errors     []string
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, "")
		p.next(c.call, object{"wait": true})
		p.next("alive", object{"wait": true})
		if c.call == "saveGameProfile" {
			p.next("saveEnd", object{"wait": true})
			p.next("alive", object{"wait": true})
		}
		c.begin(p)
		same(t, "asked at first", p.asked("alive"), []string{})
		p.forward(35 * time.Second)
		got := p.seen()
		same(t, "the errors", got.Errors, c.errors)
		same(t, "the status", got.Dot+", "+got.Status, "dot bad, Commander not responding")
		same(t, "what is busy", got.Busy, []string{})
		same(t, "the dialog", got.dialog(), "")
		c.begin(p)
		p.forward(time.Second)
		same(t, "the errors after another try", p.seen().Errors, []string{})
	})
}

func TestCallThatTakesLong(t *testing.T) {
	p := open(t, screen{})
	p.visitTab(aGame, "")
	p.next("duplicateGameProfile", object{"wait": true})
	clicking(duplicate)(p)
	p.forward(5 * time.Minute)
	same(t, "the buttons", p.say(".gacts"), "Make this the default profile / Duplicating / Delete")
	same(t, "the errors", p.seen().Errors, []string{})
	p.release("duplicateGameProfile", 1)
	p.fromNow()
	p.forward(5 * time.Minute)
	same(t, "the page", p.seen().Page, theCopy)
	same(t, "asked when nothing waits", p.asked("alive"), []string{})
}

func TestCommanderAnswersAgainAtStartup(t *testing.T) {
	p := open(t, screen{plans: map[string]object{
		"state":    {"wait": true},
		"settings": {"wait": true},
		"alive":    {"wait": true},
	}})
	p.forward(26 * time.Second)
	same(t, "while Commander is silent", p.seen().Dot, "dot bad")
	p.fromNow()
	p.release("alive", 1)
	p.forward(time.Second)
	same(t, "the state read again", p.asked("state"), []string{"state"})
	same(t, "the settings read again", p.asked("settings"), []string{"settings"})
	same(t, "the open page", p.seen().Page, "kb7")
	same(t, "the errors", p.seen().Errors, []string{})
	p.release("state", 1)
	p.release("settings", 1)
}

func TestCommanderAnswersAgainOnAGameProfile(t *testing.T) {
	p := open(t, screen{})
	p.next("gameProfile", object{"wait": true})
	p.next("alive", object{"wait": true})
	p.visitTab(aGame, "")
	p.forward(26 * time.Second)
	if len(p.seen().Errors) < 2 {
		t.Fatal("the game profile did not time out")
	}
	p.release("gameProfile", 1)
	p.forward(time.Second)
	same(t, "the page", p.seen().Page, aGame)
	same(t, "the errors after the late answer", p.seen().Errors, []string{})
}

func TestCommanderAnswersAgainWithUnsavedChanges(t *testing.T) {
	p := open(t, screen{})
	p.visitTab(aGame, "")
	p.write("#gp-short", "ST")
	p.next("gameProfile", object{"wait": true})
	p.next("alive", object{"wait": true})
	p.js(`window.dispatchEvent(new Event("focus"))`, nil)
	p.forward(26 * time.Second)
	same(t, "while Commander is silent", p.seen().Dot, "dot bad")
	p.release("alive", 1)
	p.forward(time.Second)
	same(t, "the page", p.seen().Page, aGame)
	same(t, "the errors", p.seen().Errors, []string{})
	same(t, "the short name", p.value("#gp-short"), "ST")
	p.release("gameProfile", 1)
}

func (p *page) silent(call string, begin func(*page)) {
	p.t.Helper()
	p.next(call, object{"wait": true})
	p.next("alive", object{"wait": true})
	begin(p)
	p.forward(26 * time.Second)
	same(p.t, "while Commander is silent", p.seen().Dot, "dot bad")
}

func TestCommanderAnswersAgainForAnotherTab(t *testing.T) {
	p := open(t, screen{})
	p.silent("deviceLight", (*page).wake)
	p.release("alive", 1)
	p.forward(time.Second)
	same(t, "the tab", p.seen().Tab, "buttons")
	clicking(keyed("tab:lighting"))(p)
	same(t, "the errors on Lighting", p.seen().Errors, []string{})
}

func TestCommanderAnswersAgainWithUnsavedChangesOfTheMouse(t *testing.T) {
	alongside(t)
	for _, on := range focusPages {
		if on.page != "g703" {
			continue
		}
		t.Run(on.tab, func(t *testing.T) {
			p := open(t, screen{})
			p.visitTab(on.page, on.tab)
			p.silent("mouse", func(p *page) {
				p.wake()
				on.change(p)
			})
			same(t, "the errors while Commander is silent", p.seen().Errors, []string{noSign, "Could not read the G703. " + noSign})
			bar := p.seen().Bar
			p.release("alive", 1)
			p.forward(time.Second)
			same(t, "the errors", p.seen().Errors, []string{})
			same(t, "the bar", p.seen().Bar, bar)
			if bar == "" {
				t.Error("nothing was unsaved")
			}
			p.fromNow()
			p.wake()
			same(t, "what is read with unsaved changes and no error", p.asked("mouse"), []string{})
			p.release("mouse", 1)
		})
	}
}

func TestCommanderAnswersAgainForAPicture(t *testing.T) {
	const notDrawn = "Could not draw this button. " + noSign
	each(t, map[string]struct {
		before, during func(*page)
		where          string
	}{
		"on the page":  {func(*page) {}, clicking(keyed("bpage:2")), "#main"},
		"in the popup": {(*page).lightsX, func(p *page) { p.write(popupText, "Y") }, popup},
	}, func(t *testing.T, c struct {
		before, during func(*page)
		where          string
	}) {
		p := open(t, screen{})
		c.before(p)
		p.silent("renderButton", c.during)
		if says := p.say(c.where); !strings.Contains(says, notDrawn) {
			t.Fatalf("while Commander is silent: %s", says)
		}
		p.release("alive", 1)
		p.forward(time.Second)
		if says := p.say(c.where); strings.Contains(says, notDrawn) {
			t.Errorf("after that: %s", says)
		}
		p.release("renderButton", 1)
	})
}

func TestStateAfterCommanderWasSilent(t *testing.T) {
	p := open(t, screen{})
	p.silent("mouse", func(p *page) { p.visitTab("g703", "") })
	p.fromNow()
	p.become("running")
	p.forward(time.Second)
	same(t, "what is read again", p.asked("state", "mouse", "settings", "update"), []string{"state", `mouse {"device":"g703"}`})
	same(t, "the errors", p.seen().Errors, []string{})
	p.fromNow()
	p.forward(time.Minute)
	same(t, "what is read after that", p.asked("state", "mouse", "settings", "update"), []string{})
}

func TestOlderStateAfterCommanderWasSilent(t *testing.T) {
	p := open(t, screen{})
	p.silent("gameProfile", func(p *page) { p.visitTab(aGame, "") })
	p.next("state", object{"wait": true, "early": true})
	p.release("alive", 1)
	p.become("nothing connected")
	now := p.seen()
	p.release("state", 1)
	p.forward(time.Second)
	same(t, "the page", p.seen().Page, aGame)
	same(t, "the errors", p.seen().Errors, []string{})
	same(t, "the status", p.seen().Dot+", "+p.seen().Status, now.Dot+", "+now.Status)
}

func TestAnswerAfterCommanderWasSilent(t *testing.T) {
	p := open(t, screen{})
	p.visitTab(aGame, "")
	p.next("duplicateGameProfile", object{"wait": true})
	p.next("alive", object{"wait": true})
	clicking(duplicate)(p)
	p.forward(26 * time.Second)
	same(t, "the errors", p.seen().Errors, []string{noSign, "Could not duplicate. " + noSign})
	p.release("duplicateGameProfile", 1)
	p.forward(time.Second)
	same(t, "the page after the late answer", p.seen().Page, aGame)
	same(t, "the status after the late answer", p.seen().Dot, "dot ok")
	same(t, "the errors after the late answer", p.seen().Errors, []string{"Could not duplicate. " + noSign})
}
