// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestCallThatGetsNoAnswer, TestCallThatTakesLong, TestAnswerAfterCommanderWasSilent)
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
