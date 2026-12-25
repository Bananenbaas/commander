// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

const notSent = "Could not send the changes to your devices yet. Commander tries again within a minute."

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
		if got := p.seen().Errors; len(got) != 1 || !strings.HasPrefix(got[0], "Could not duplicate.") {
			t.Errorf("the errors are %q", got)
		}
	})
}

func TestAnsweredAfterAnotherProfileIsShown(t *testing.T) {
	const makeDefault = ".gacts .bsmall:not(.danger)"
	each(t, map[string]struct {
		call, busy  string
		start, away func(*page)
	}{
		"the default profile": {"setDefaultProfile", "", func(p *page) {
			p.visitTab(aGame, "")
			clicking(makeDefault, dialogGo)(p)
		}, clicking(keyed("nav:game:profiles/deep-dive.toml"))},
		"a symbol": {"importPicture", "Choosing", func(p *page) {
			clicking(oldButton)(p)
			p.next("__pickPicture", object{"change": object{"path": `C:\Example\example.png`}})
			p.js(`Array.from(document.querySelectorAll(".bdock button")).filter(function (b) { return b.textContent === "Choose symbol"; })[0].click()`, nil)
			p.forward(time.Second)
		}, clicking(keyed("profile:0"), oldButton)},
	}, func(t *testing.T, c struct {
		call, busy  string
		start, away func(*page)
	}) {
		p := open(t, screen{oldButtons: c.call == "importPicture"})
		p.next(c.call, object{"wait": true, "error": "busy"})
		c.start(p)
		c.away(p)
		if !strings.Contains(p.say("#main"), c.busy) {
			t.Fatalf("no button says %s before the answer", c.busy)
		}
		p.release(c.call, 1)
		p.forward(time.Second)
		same(t, "what is busy after the answer", p.seen().Busy, []string{})
		if c.busy != "" && strings.Contains(p.say("#main"), c.busy) {
			t.Errorf("a button still says %s", c.busy)
		}
	})
}
func TestStateWhileAButtonIsSent(t *testing.T) {
	each(t, map[string]struct{ page, how string }{
		"copy on the DisplayPad": {"displaypad", copyTo},
		"move on the DisplayPad": {"displaypad", moveTo},
		"copy on the KB7":        {"kb7", copyTo},
	}, func(t *testing.T, c struct{ page, how string }) {
		p := open(t, screen{oldButtons: true})
		if c.page != "kb7" {
			p.visitTab(c.page, "")
		}
		p.click(oldButton)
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
		p := open(t, screen{oldButtons: true})
		p.click(oldButton)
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

func TestWorkDialogWhileRecording(t *testing.T) {
	p := open(t, screen{oldButtons: true})
	clicking(oldButton, recordKeys)(p)
	before := p.say(".bsteps")
	p.failSave("not saved")
	p.dialog("while recording", notSaved)
	p.press("Escape", 0)
	p.forward(time.Second)
	p.dialog("after Escape", "")
	same(t, "the button's steps", p.say(".bsteps"), before)
	same(t, "the button after Escape", p.say(recordKeys), "Record keys")
}

func TestFailuresAreSaid(t *testing.T) {
	const reason = "The system cannot find the file specified."
	each(t, map[string]struct {
		call, error string
		do          func(*page)
		where, want string
	}{
		"Help":         {"openHelp", "openHelp: " + reason, clicking(keyed("nav:help")), "#nav > .note.error", "Could not open the help page. " + reason},
		"project page": {"openProject", "openProject: " + reason, clicking("#foot button"), ".side > .note.error", "Could not open Commander's page on GitHub. " + reason},
		"service help": {"serviceHelp", "serviceHelp: " + reason, clicking(keyed("nav:displaypad"), keyed("displaypad:service:help")), ".mpservice .error", "Could not open the help page. / " + reason},
		"plugins":      {"plugins", "busy", clicking(keyed("nav:settings"), keyed("tab:Settings:plugins")), "#main .section > .note.error", "Could not check for new plugins. Busy."},
		"end of a save": {"saveEnd", "busy", func(p *page) {
			p.editShortName("ST")
			clicking(saveButton)(p)
		}, ".restsaved.error", notSent},
		"end of the save before leaving": {"saveEnd", "busy", func(p *page) {
			p.editShortName("ST")
			clicking(keyed("nav:updates"), saveButton)(p)
			same(p.t, "the page after the save", p.seen().Page, "updates")
		}, ".restsaved.error", notSent},
	}, func(t *testing.T, c struct {
		call, error string
		do          func(*page)
		where, want string
	}) {
		p := open(t, screen{})
		p.next(c.call, object{"error": c.error})
		p.fromNow()
		c.do(p)
		if len(p.asked(c.call)) == 0 {
			t.Fatalf("%s was not called", c.call)
		}
		same(t, "what the window says", p.say(c.where), c.want)
	})
}

func TestEndOfASaveThatFailsIsOver(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	p.next("saveEnd", object{"error": "busy"})
	clicking(saveButton)(p)
	same(t, "the line after the save", p.say(".restsaved.error"), notSent)
	p.become("saved")
	p.forward(time.Second)
	same(t, "the line once the KB7 has the save", p.say(".restsaved"), "Saved to the KB7. 3 pictures sent, 9 unchanged.")
	same(t, "the errors then", p.seen().Errors, []string{})
}

func TestNothingToSendAtTheEndOfASave(t *testing.T) {
	each(t, map[string]func(*page){
		"the start failed too": func(p *page) {
			p.next("saveBegin", object{"error": "busy"})
			p.editShortName("ST")
		},
		"the save was refused": func(p *page) {
			p.next("saveGameProfile", object{"file": "save.failed"})
			p.editShortName("ST")
		},
		"a save on the G703": func(p *page) {
			p.visitTab("g703", "g703:pointer")
			clicking(keyed("mp:default:2"))(p)
		},
	}, func(t *testing.T, edit func(*page)) {
		p := open(t, screen{})
		p.next("saveEnd", object{"error": "busy"})
		edit(p)
		clicking(saveButton)(p)
		if len(p.asked("saveEnd")) != 1 {
			t.Fatal("the save did not end")
		}
		same(t, "the line after the save", p.say(".restsaved"), "")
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

func TestEndOfASaveThatFailsIsSaidForAMinute(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	p.next("saveEnd", object{"error": "busy"})
	clicking(saveButton)(p)
	p.forward(58 * time.Second)
	same(t, "the line within the minute", p.say(".restsaved.error"), notSent)
	p.forward(2 * time.Second)
	same(t, "the line after the minute", p.say(".restsaved"), "")
}
