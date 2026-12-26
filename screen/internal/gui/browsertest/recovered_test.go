// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestSaveAgainBeforeALateAnswerAboutAChangeOutside, TestChangeOutsideFoundWhileTyping, TestOlderAnswerForAPictureDrawnAgain,
		TestCommanderAnswersAgainForAPictureOfTheOtherDevice, TestUnsavedChangesOfTheMouseWhileGHubHasIt,
	)
}

func TestSaveAgainBeforeALateAnswerAboutAChangeOutside(t *testing.T) {
	theirs := object{"change": object{"version": "theirs"}}
	each(t, map[string]struct {
		page, read string
		answer     object
	}{
		"game profile":        {"game profile", "gameProfile", object{"file": "save.changed"}},
		"KB7, Buttons":        {"KB7, Buttons", "deviceProfile", object{"file": "save.changed"}},
		"KB7, Lighting":       {"KB7, Lighting", "deviceLight", object{"file": "save.changed"}},
		"DisplayPad, Buttons": {"DisplayPad, Buttons", "deviceProfile", object{"file": "save.changed"}},
		"G703, Sensitivity":   {"G703, Sensitivity", "mouse", object{"file": "saveMouse.refused", "change": object{"refused": "changed", "error": ""}}},
	}, func(t *testing.T, c struct {
		page, read string
		answer     object
	}) {
		on := savedPages[c.page]
		p := open(t, screen{})
		p.visitTab(on.page, on.tab)
		on.change(p)
		p.forward(time.Second)
		p.next(on.call, with(c.answer, "wait", true))
		p.next("saveEnd", object{"wait": true})
		for range 3 {
			p.next("alive", object{"wait": true})
			p.next(c.read, theirs)
		}
		clicking(saveButton)(p)
		p.forward(time.Minute)
		on.another(p)
		p.fromNow()
		clicking(saveButton)(p)
		p.release(on.call, 1)
		p.release("saveEnd", 1)
		p.forward(time.Second)
		same(t, "what is saved over the change from outside", p.asked(on.call), []string{})
		if said := p.say("#main"); !strings.Contains(said, "changed outside Commander since you opened") {
			t.Errorf("the page says %q", said)
		}
		if p.seen().Bar == "" {
			t.Error("nothing waits for a save")
		}
		clicking(saveButton)(p)
		same(t, "the number of saves after a choice", len(p.asked(on.call)), 1)
		p.bar("in the end", "")
	})
}

func TestChangeOutsideFoundWhileTyping(t *testing.T) {
	p := open(t, screen{})
	p.visitTab(aGame, "")
	p.next("gameProfile", object{"wait": true, "change": object{"version": "theirs", "name": "Theirs"}})
	p.wake()
	p.write("#gp-short", "ST")
	p.release("gameProfile", 1)
	p.forward(time.Second)
	if said := p.say("#main"); !strings.Contains(said, "This game profile was changed outside Commander since you opened it.") {
		t.Errorf("the page says %q", said)
	}
}

func TestOlderAnswerForAPictureDrawnAgain(t *testing.T) {
	failing := object{"error": "renderButton: the picture can't be read"}
	p := open(t, screen{plans: map[string]object{"renderButton": failing}})
	same(t, "the place", p.say(keyed("place:0")), "!")
	p.next("renderButton", with(failing, "after", 5000))
	p.wake()
	p.wake()
	same(t, "the errors after the newer answer", p.seen().Errors, []string{})
	p.forward(time.Minute)
	same(t, "the errors after the older answer", p.seen().Errors, []string{})
	same(t, "the picture", p.pictureOf("place:0"), true)
}

func TestCommanderAnswersAgainForAPictureOfTheOtherDevice(t *testing.T) {
	const broken = `document.querySelectorAll("dialog.bmap .bplace.broken").length`
	var before, after int
	p := open(t, screen{})
	clicking(copyButton)(p)
	p.silent("renderButton", func(p *page) { p.pick(targetDevice, 1) })
	p.js(broken, &before)
	same(t, "the pictures that failed", before, 1)
	p.release("alive", 1)
	p.forward(time.Second)
	p.js(broken, &after)
	same(t, "the pictures that failed after that", after, 0)
	p.fromNow()
	p.forward(time.Minute)
	same(t, "the pictures asked later", p.asked("renderButton"), []string{})
	p.release("renderButton", 1)
}

func TestUnsavedChangesOfTheMouseWhileGHubHasIt(t *testing.T) {
	c := savedPages["G703, Sensitivity"]
	p := open(t, screen{})
	p.visitTab(c.page, c.tab)
	p.silent("mouse", func(p *page) {
		p.wake()
		c.change(p)
	})
	bar := p.seen().Bar
	if bar == "" {
		t.Fatal("nothing is unsaved")
	}
	p.next("mouse", object{"change": object{"inCharge": "ghub", "profile": nil}})
	p.release("alive", 1)
	p.forward(time.Second)
	p.bar("while G HUB has the mouse", bar)
	if said := p.say("#main"); !strings.Contains(said, "G HUB") {
		t.Errorf("the page says %q", said)
	}
	p.wake()
	if said := p.say("#main"); strings.Contains(said, "G HUB") {
		t.Errorf("the page still says %q", said)
	}
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the number of saves", len(p.asked("saveMouse")), 1)
	p.bar("after the save", "")
	p.release("mouse", 1)
}
