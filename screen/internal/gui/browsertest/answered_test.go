// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

const notSent = "Could not send the changes to your devices yet. Commander tries again within a minute."

func TestAnsweredAfterAnotherProfileIsShown(t *testing.T) {
	p := open(t, screen{})
	p.next("setDefaultProfile", object{"wait": true, "error": "busy"})
	p.visitTab(aGame, "")
	clicking(".gacts .bsmall:not(.danger)", dialogGo, keyed("nav:game:profiles/deep-dive.toml"))(p)
	p.release("setDefaultProfile", 1)
	p.forward(time.Second)
	same(t, "what is busy after the answer", p.seen().Busy, []string{})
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
