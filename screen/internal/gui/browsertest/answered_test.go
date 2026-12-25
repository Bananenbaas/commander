// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

const recordKeys = ".bsteps ~ .row > button:nth-of-type(2)"

func TestDuplicateFailsAfterAnotherProfileIsShown(t *testing.T) {
	each(t, map[string]object{
		"refused": {"wait": true, "file": "save.failed"},
		"error":   {"wait": true, "error": "busy"},
	}, func(t *testing.T, plan object) {
		const duplicate = ".pacts .btn"
		p := open(t, screen{})
		p.click(keyed("tab:profile"))
		p.forward(time.Second)
		p.next("duplicateProfile", plan)
		p.click(duplicate)
		p.forward(time.Second)
		p.click(keyed("profile:2"))
		p.forward(time.Second)
		p.release("duplicateProfile", 1)
		p.forward(time.Minute)
		same(t, "the button after the error", p.say(duplicate), "Duplicate")
		same(t, "what is busy after the error", p.seen().Busy, []string{})
	})
}

func TestStateWhileAButtonIsSent(t *testing.T) {
	each(t, map[string]struct{ page, how string }{
		"copy on the DisplayPad": {"displaypad", copyTo},
		"move on the DisplayPad": {"displaypad", moveTo},
		"copy on the KB7":        {"kb7", copyTo},
	}, func(t *testing.T, c struct{ page, how string }) {
		p := open(t, screen{})
		if c.page != "kb7" {
			p.visitTab(c.page, "")
		}
		p.click(aButton)
		p.forward(time.Second)
		p.click(c.how)
		p.forward(time.Second)
		p.focus("when the question opens", "bp-dlg-device")
		p.become("saved")
		p.forward(time.Second)
		p.focus("after a state", "bp-dlg-device")
		var modal bool
		if p.js(`!!document.querySelector("dialog[open]:modal")`, &modal); !modal {
			t.Error("the question no longer holds the page after a state")
		}
		p.press("Tab", 0)
		p.focus("after Tab", "bp-dlg-game")
	})
}

func TestKeysInAQuestionWhileRecording(t *testing.T) {
	each(t, map[string]struct {
		how     string
		records bool
	}{
		"copy":                {copyTo, true},
		"move":                {moveTo, true},
		"copy, not recording": {copyTo, false},
	}, func(t *testing.T, c struct {
		how     string
		records bool
	}) {
		const steps = ".bsteps"
		p := open(t, screen{})
		p.click(aButton)
		p.forward(time.Second)
		if c.records {
			p.click(recordKeys)
			p.forward(time.Second)
			same(t, "the button while recording", p.say(recordKeys), "Stop")
		}
		before := p.say(steps)
		p.click(c.how)
		p.forward(time.Second)
		p.press("Tab", 0)
		p.focus("after Tab", "bp-dlg-game")
		p.press("Escape", 0)
		p.forward(time.Second)
		p.dialog("after Escape", "")
		same(t, "the button's steps", p.say(steps), before)
		p.bar("after Escape", "")
	})
}

func TestFailuresAreSaid(t *testing.T) {
	const reason = "The system cannot find the file specified."
	each(t, map[string]struct {
		call, error string
		do          func(*page)
	}{
		"Help":         {"openHelp", "openHelp: " + reason, clicking(keyed("nav:help"))},
		"project page": {"openProject", "openProject: " + reason, clicking("#foot button")},
		"service help": {"serviceHelp", "serviceHelp: " + reason, clicking(keyed("nav:displaypad"), keyed("displaypad:service:help"))},
		"plugins":      {"plugins", "busy", clicking(keyed("nav:settings"), keyed("tab:Settings:plugins"))},
		"end of a save": {"saveEnd", "busy", func(p *page) {
			p.editShortName("ST")
			clicking(saveButton)(p)
		}},
	}, func(t *testing.T, c struct {
		call, error string
		do          func(*page)
	}) {
		p := open(t, screen{})
		p.next(c.call, object{"error": c.error})
		p.fromNow()
		c.do(p)
		if len(p.asked(c.call)) == 0 {
			t.Fatalf("%s was not called", c.call)
		}
		if !strings.Contains(p.say("body"), "Could not") {
			t.Errorf("%s failed with %q, and the window says nothing about it", c.call, c.error)
		}
	})
}

func TestSaveWhoseStartFails(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	p.next("saveBegin", object{"error": "busy"})
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "the calls", p.savesAsked(), "saveBegin saveGameProfile saveEnd")
	p.bar("after the save", "")
	same(t, "the name after the save", p.value("#gp-short"), "ST")
}
