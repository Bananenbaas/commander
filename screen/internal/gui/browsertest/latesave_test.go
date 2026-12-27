// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestSaveAnsweredLate, TestChangeMadeBeforeTheLateAnswer, TestSaveAgainBeforeTheLateAnswer, TestSaveAgainWithoutAnotherChange, TestLateRefusalOfASave, TestLateRefusalOfTheMouseKeepsALaterChange,
		TestDiscardBeforeTheLateAnswer, TestLateAnswerForTheButtonInThePopup, TestLateAnswerForTheDefaultProfile, TestLateAnswerForASetting,
	)
}

const silentSave = "Could not save. " + noSign

type savedPage struct {
	page, tab, call string
	change, another func(*page)
}

var savedPages = map[string]savedPage{
	"game profile":           {aGame, "", "saveGameProfile", func(p *page) { p.write("#gp-short", "ST") }, func(p *page) { p.write("#gp-short", "AR") }},
	"new game profile":       {"new", "", "saveGameProfile", func(p *page) { p.write("#gp-name", "Night Race 2") }, func(p *page) { p.write("#gp-short", "NR") }},
	"KB7, Buttons":           {"kb7", "buttons", "saveDeviceProfile", func(p *page) { p.deleteAt(1) }, func(p *page) { p.deleteAt(2) }},
	"KB7, Lighting":          {"kb7", "lighting", "saveDeviceLight", nudging("#main .lbright .brange, #main .brange"), nudging("#main .lbright .brange, #main .brange")},
	"KB7, Screen":            {"kb7", "screen", "saveScreen", nudging("#main select"), nudging("#main select")},
	"G703, Buttons":          {"g703", "g703:buttons", "saveMouse", clicking(".mpbtncard .seg button:nth-child(4)"), clicking(".mpbtncard .seg button:nth-child(3)")},
	"G703, Lighting":         {"g703", "g703:lighting", "saveMouse", nudging("#main .brange"), nudging("#main .brange")},
	"G703, Sensitivity":      {"g703", "g703:pointer", "saveMouse", clicking(keyed("mp:default:0")), clicking(keyed("mp:default:2"))},
	"DisplayPad, Buttons":    {"displaypad", "displaypad:buttons", "saveDeviceProfile", func(p *page) { p.deleteAt(1) }, func(p *page) { p.deleteAt(2) }},
	"DisplayPad, Screen":     {"displaypad", "displaypad:screen", "saveDisplayPad", nudging(keyed("displaypad:brightness")), nudging(keyed("displaypad:brightness"))},
	"motherboard":            {"motherboard", "motherboard:lighting", "saveMotherboard", nudging("#main .brange"), nudging("#main .brange")},
	"motherboard, two parts": {"motherboard", "motherboard:lighting", "saveMotherboard", nudging("#main .brange"), clicking(keyed("motherboard:effect:cycle"))},
}

func nudging(selector string) func(*page) {
	return func(p *page) { p.nudge(selector) }
}

func (p *page) givesUpOn(call string, begin func(*page)) {
	p.t.Helper()
	p.next(call, object{"wait": true})
	p.next("alive", object{"wait": true})
	p.next("saveEnd", object{"wait": true})
	p.next("alive", object{"wait": true})
	begin(p)
	p.forward(time.Minute)
	same(p.t, "while Commander is silent", p.seen().Dot, "dot bad")
}

func (p *page) answersAll(call string) {
	p.t.Helper()
	p.release(call, 1)
	p.release("saveEnd", 1)
	p.release("alive", 2)
	p.forward(time.Second)
}

func (c savedPage) savedInSilence(t *testing.T) *page {
	t.Helper()
	p := open(t, screen{})
	p.visitTab(c.page, c.tab)
	c.change(p)
	p.forward(time.Second)
	p.givesUpOn(c.call, clicking(saveButton))
	same(t, "the errors while Commander is silent", p.seen().Errors, []string{noSign, silentSave})
	if p.seen().Bar == "" {
		t.Fatal("nothing waits for a save")
	}
	return p
}

func TestSaveAnsweredLate(t *testing.T) {
	each(t, savedPages, func(t *testing.T, c savedPage) {
		p := c.savedInSilence(t)
		p.answersAll(c.call)
		same(t, "the errors after the answer", p.seen().Errors, []string{})
		p.bar("after the answer", "")
		p.fromNow()
		p.wake()
		p.forward(time.Minute)
		same(t, "the errors a minute later", p.seen().Errors, []string{})
		p.bar("a minute later", "")
		if c.page == "new" {
			same(t, "the page", p.seen().Page, "game:profiles/night-race-2.toml")
		}
	})
}

func TestChangeMadeBeforeTheLateAnswer(t *testing.T) {
	each(t, savedPages, func(t *testing.T, c savedPage) {
		p := c.savedInSilence(t)
		c.another(p)
		p.forward(time.Second)
		p.answersAll(c.call)
		same(t, "the errors after the answer", p.seen().Errors, []string{})
		if p.seen().Bar == "" {
			t.Fatal("the change made after the save counts as saved")
		}
		if said := p.say("#main"); strings.Contains(said, "outside Commander") {
			t.Errorf("the page says %q", said)
		}
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the number of saves", len(p.asked(c.call)), 1)
		p.bar("after the next save", "")
		same(t, "the errors after the next save", p.seen().Errors, []string{})
	})
}

func TestSaveAgainBeforeTheLateAnswer(t *testing.T) {
	each(t, savedPages, func(t *testing.T, c savedPage) {
		p := c.savedInSilence(t)
		c.another(p)
		p.next("alive", object{"wait": true})
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "what is sent before the answer", p.asked(c.call), []string{})
		p.release(c.call, 1)
		p.release("saveEnd", 1)
		p.forward(time.Second)
		same(t, "the number of saves after the answer", len(p.asked(c.call)), 1)
		p.bar("in the end", "")
		same(t, "the errors", p.seen().Errors, []string{})
	})
}

func TestSaveAgainWithoutAnotherChange(t *testing.T) {
	const off = `document.querySelectorAll("#main :disabled, #main [aria-disabled='true']").length`
	each(t, savedPages, func(t *testing.T, c savedPage) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		c.change(p)
		p.forward(time.Second)
		var before, after int
		p.js(off, &before)
		p.givesUpOn(c.call, clicking(saveButton))
		p.next("alive", object{"wait": true})
		p.fromNow()
		clicking(saveButton)(p)
		p.release(c.call, 1)
		p.release("saveEnd", 1)
		p.forward(time.Second)
		same(t, "what is sent again", p.asked(c.call), []string{})
		p.bar("in the end", "")
		same(t, "the errors", p.seen().Errors, []string{})
		same(t, "what is busy", p.seen().Busy, []string{})
		if p.js(off, &after); after > before {
			t.Errorf("%d controls can't be used, before the save %d", after, before)
		}
	})
}

func TestLateRefusalOfASave(t *testing.T) {
	each(t, savedPages, func(t *testing.T, c savedPage) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		c.change(p)
		p.forward(time.Second)
		p.next(c.call, object{"wait": true, "error": c.call + ": something broke"})
		p.next("alive", object{"wait": true})
		p.next("saveEnd", object{"wait": true})
		p.next("alive", object{"wait": true})
		clicking(saveButton)(p)
		p.forward(time.Minute)
		bar := p.seen().Bar
		p.answersAll(c.call)
		same(t, "the errors", p.seen().Errors, []string{"Could not save. Something broke."})
		p.bar("after the refusal", bar)
	})
}

func TestLateRefusalOfTheMouseKeepsALaterChange(t *testing.T) {
	c := savedPages["G703, Sensitivity"]
	p := open(t, screen{})
	p.visitTab(c.page, c.tab)
	c.change(p)
	p.next("saveMouse", object{"wait": true, "file": "saveMouse.refused", "change": object{"refused": "changed", "error": ""}})
	p.next("alive", object{"wait": true})
	clicking(saveButton)(p)
	p.forward(time.Minute)
	c.another(p)
	p.release("saveMouse", 1)
	p.forward(time.Second)
	if p.seen().Bar == "" {
		t.Error("the later change is gone")
	}
	same(t, "the errors", p.seen().Errors, []string{"The G703 was changed outside Commander since you opened this page. Select Save to keep your version, or Discard to load the outside changes."})
}

func TestDiscardBeforeTheLateAnswer(t *testing.T) {
	each(t, savedPages, func(t *testing.T, c savedPage) {
		p := c.savedInSilence(t)
		clicking(saveDiscard)(p)
		page := p.seen().Page
		p.answersAll(c.call)
		same(t, "the errors", p.seen().Errors, []string{})
		p.bar("after the answer", "")
		same(t, "the page", p.seen().Page, page)
	})
}

func TestLateAnswerForTheButtonInThePopup(t *testing.T) {
	alongside(t)
	silentPopup := func(t *testing.T) *page {
		p := open(t, screen{})
		p.lightsX()
		p.givesUpOn("saveDeviceProfile", clicking(popupSave))
		same(t, "the foot", p.footSays(), silentSave)
		return p
	}
	t.Run("that is still open", func(t *testing.T) {
		p := silentPopup(t)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.popupOpen("after the answer", false)
		same(t, "the errors", p.seen().Errors, []string{})
		p.bar("after the answer", "")
		if titles := p.titlesShown(); !strings.HasPrefix(titles, "LightsX ") {
			t.Errorf("the buttons are %s", titles)
		}
	})
	t.Run("while another button waits for the save bar", func(t *testing.T) {
		p := open(t, screen{})
		p.deleteAt(1)
		p.lightsX()
		p.givesUpOn("saveDeviceProfile", clicking(popupSave))
		clicking(popupCancel)(p)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		same(t, "the errors", p.seen().Errors, []string{})
		p.bar("after the answer", undoWaits)
		if titles := p.titlesShown(); !strings.HasPrefix(titles, "LightsX - Map ") {
			t.Errorf("the buttons are %s", titles)
		}
	})
	t.Run("that was changed again", func(t *testing.T) {
		p := silentPopup(t)
		p.write(popupText, "Y")
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.popupOpen("after the answer", true)
		same(t, "the foot after the answer", p.footSays(), "")
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the number of saves", len(p.saves()), 1)
		p.popupOpen("after the next save", false)
		same(t, "the errors", p.seen().Errors, []string{})
	})
	t.Run("that was canceled", func(t *testing.T) {
		p := silentPopup(t)
		clicking(popupCancel)(p)
		p.bar("after Cancel", "")
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		same(t, "the errors", p.seen().Errors, []string{})
		p.bar("after the answer", "")
		if titles := p.titlesShown(); !strings.HasPrefix(titles, "LightsX ") {
			t.Errorf("the buttons are %s", titles)
		}
	})
	t.Run("saved again before the answer", func(t *testing.T) {
		p := silentPopup(t)
		p.write(popupText, "Y")
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "what is sent before the answer", len(p.saves()), 0)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		same(t, "the number of saves", len(p.saves()), 1)
		p.popupOpen("in the end", false)
		same(t, "the errors", p.seen().Errors, []string{})
	})
}

func TestLateAnswerForTheDefaultProfile(t *testing.T) {
	p := open(t, screen{})
	p.visitTab(aGame, "")
	p.silent("setDefaultProfile", clicking(".gacts .bsmall:not(.danger)", dialogGo))
	same(t, "the errors while Commander is silent", p.seen().Errors, []string{noSign, silentSave})
	p.release("setDefaultProfile", 1)
	p.forward(time.Second)
	same(t, "the page", p.seen().Page, "desktop")
	same(t, "the errors", p.seen().Errors, []string{})
}

func TestLateAnswerForASetting(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:general")
	was := p.attribute(keyed("checkUpdates"), "aria-checked")
	p.silent("saveSettings", clicking(keyed("checkUpdates")))
	same(t, "the errors while Commander is silent", p.seen().Errors, []string{noSign, silentSave})
	p.release("saveSettings", 1)
	p.forward(time.Second)
	same(t, "the errors", p.seen().Errors, []string{})
	if now := p.attribute(keyed("checkUpdates"), "aria-checked"); now == was {
		t.Errorf("the setting still says %s", now)
	}
}
