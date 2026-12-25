// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestClosingTheWindowWithThePopupOpen, TestClosingTheWindowWithThePopupUnchanged, TestClosingTheWindowWithMoreThanThePopup, TestClosingTheWindowWithAPopupThatDoesNotSave,
		TestClosingTheWindowWhileThePopupSaves, TestClosingTheWindowWhileThePopupWaits, TestKeysInTheQuestionOfThePopup, TestWhatTheWindowIsToldOfThePopup,
		TestStateWhileThePopupIsOpen, TestThePageGoesAwayWithThePopupOpen, TestThePageGoesAwayDuringASave, TestOutsideChangeBeforeThePageGoesAway,
		TestLeaveThePopupWhileItWaits, TestOneSaveAfterTheWait, TestWorkDialogOverThePopup, TestWorkDialogAfterASaveOfThePopup,
		TestPickedInThePopupForAMovedButton, TestQuestionWhileRecordingInThePopup, TestWorkDialogWhileRecordingInThePopup, TestFocusAfterTheButtonBeforeTheSaveBarIsGone,
		TestLayoutOfTheQuestionInThePopup,
	)
}

const (
	popupFoot   = ".bpop-foot"
	kb7Closing  = "You have unsaved changes in Buttons. Save or discard them to continue. / Save / Discard / Keep editing"
	padClosing  = "You have unsaved changes in Buttons. Save or discard them to continue. / Save / Discard / Keep editing"
	afterChange = "Cancel / Save"
	kb7Locked   = "deviceProfile: the file is used by another program"
	notReadable = "Could not read Space Trader. The file is used by another program."
)

type closingOn struct{ page, tab, asks, saved, typed string }

var closingPages = map[string]closingOn{
	"KB7":        {"kb7", "buttons", kb7Closing, lightsSaved, "LightsX"},
	"DisplayPad": {"displaypad", "displaypad:buttons", padClosing, "displaypad profiles/space-trader.toml b1: 1:0 PowerX, 1:1 Shields, 1:2 Engines, 1:3 Fuel, 1:4 Chat, 1:6 Map, 1:11 Desktop", "PowerX"},
}

func (p *page) footAsks(when, want string) {
	p.t.Helper()
	same(p.t, "the foot of the popup "+when, p.say(popupFoot), want)
}

func (p *page) closed(when string, want bool) {
	p.t.Helper()
	calls := []string{}
	if want {
		calls = []string{"__close"}
	}
	same(p.t, "the window closes "+when, p.asked("__close"), calls)
}

func (p *page) fieldsOff() bool {
	p.t.Helper()
	var off bool
	p.js(`document.querySelector(".bpop-mid").inert && document.querySelector(".bpop-top").inert`, &off)
	return off
}

func (p *page) withoutSpaceTrader() {
	p.t.Helper()
	p.js(`chrome.webview.postMessage(JSON.stringify({ id: 1e9, call: "deleteGameProfile", args: { id: "profiles/space-trader.toml", files: true } })), 0`, nil)
	p.forward(time.Second)
}

func (p *page) selected(selector string) []int {
	p.t.Helper()
	var out []int
	p.js(`(function (n) { return [n.selectionStart, n.selectionEnd]; }(document.querySelector(`+text(p.t, selector)+`)))`, &out)
	return out
}

func keying(key string) func(*page) {
	return func(p *page) { p.press(key, 0); p.forward(time.Second) }
}

func TestClosingTheWindowWithThePopupOpen(t *testing.T) {
	for name, on := range closingPages {
		each(t, map[string]struct {
			answer func(*page)
			calls  string
			closes bool
		}{
			name + ", Save":              {clicking(saveButton), "saveBegin saveDeviceProfile saveEnd", true},
			name + ", Ctrl+S":            {func(p *page) { p.press("s", withCtrl); p.forward(time.Second) }, "saveBegin saveDeviceProfile saveEnd", true},
			name + ", Discard":           {clicking(saveDiscard), "", true},
			name + ", Keep editing":      {clicking(saveKeep), "", false},
			name + ", Escape":            {keying("Escape"), "", false},
			name + ", asked once more":   {func(p *page) { p.closeWindow(); p.footAsks("after another click", on.asks); clicking(saveKeep)(p) }, "", false},
			name + ", Save with a state": {func(p *page) { p.become("owed"); p.wake(); p.focus("after a state", "save:all"); keying("Enter")(p) }, "saveBegin saveDeviceProfile saveEnd", true},
		}, func(t *testing.T, c struct {
			answer func(*page)
			calls  string
			closes bool
		}) {
			p := open(t, screen{width: 1150, height: 950})
			p.visitTab(on.page, on.tab)
			p.lightsX()
			p.js(`document.querySelector('[data-key="pop:text"]').setSelectionRange(2, 4)`, nil)
			p.fromNow()
			p.closeWindow()
			p.footAsks("after the click on the close button", on.asks)
			p.focus("after the click on the close button", "save:all")
			same(t, "the rest of the popup is off", p.fieldsOff(), true)
			p.bar("behind the popup", "")
			p.closed("before the answer", false)
			c.answer(p)
			same(t, "the calls that save", p.savesAsked(), c.calls)
			if c.calls != "" {
				same(t, "the saves", p.saves(), []string{on.saved})
			}
			p.closed("after the answer", c.closes)
			p.popupOpen("after the answer", !c.closes)
			p.bar("after the answer", "")
			if c.closes {
				return
			}
			p.footAsks("after the answer", afterChange)
			same(t, "the rest of the popup is off after the answer", p.fieldsOff(), false)
			same(t, "the text", p.value(popupText), on.typed)
			p.focus("after the answer", "pop:text")
			same(t, "the selected letters", p.selected(popupText), []int{2, 4})
			clicking(popupSave)(p)
			same(t, "the saves in the end", p.saves(), []string{on.saved})
			p.popupOpen("in the end", false)
			p.closed("in the end", false)
		})
	}
}

func TestClosingTheWindowWithThePopupUnchanged(t *testing.T) {
	alongside(t)
	t.Run("with nothing waiting", func(t *testing.T) {
		p := open(t, screen{})
		p.fromNow()
		clicking(at(0), changeShows)(p)
		same(t, "what the window is told", p.asked("__unsaved"), []string{})
		p.closeWindow()
		p.closed("at once", true)
	})
	t.Run("with a change that waits on the page", func(t *testing.T) {
		p := open(t, screen{})
		p.deleteAt(1)
		clicking(at(0), changeShows)(p)
		p.fromNow()
		p.closeWindow()
		p.popupOpen("after the click on the close button", false)
		p.bar("after the click on the close button", kb7Closing)
		p.focus("after the click on the close button", "save:all")
		p.closed("before the answer", false)
		p.press("Tab", 0)
		p.press("Tab", 0)
		keying("Enter")(p)
		p.bar("after Keep editing", kb7Waits)
		p.focus("after Keep editing", "change:shows")
		p.closed("after Keep editing", false)
	})
}

func TestClosingTheWindowWithMoreThanThePopup(t *testing.T) {
	const both = "You have unsaved changes in Buttons and Lighting. Save or discard them to continue. / Save / Discard / Keep editing"
	lighting := func(p *page) {
		clicking(keyed("tab:lighting"))(p)
		p.setFocus(brightness)
		p.press("Home", 0)
		p.forward(time.Second)
		clicking(keyed("tab:buttons"))(p)
	}
	each(t, map[string]struct {
		before func(*page)
		asks   string
		answer string
		calls  string
		saves  []string
	}{
		"a deleted button, Save": {func(p *page) { p.deleteAt(1) }, kb7Closing, saveButton, "saveBegin saveDeviceProfile saveDeviceProfile saveEnd",
			[]string{lightsSaved, "kb7 1 s1: 1:0 LightsX, " + otherButtons}},
		"a deleted button, Discard": {func(p *page) { p.deleteAt(1) }, kb7Closing, saveDiscard, "", nil},
		"the lighting, Save":        {lighting, both, saveButton, "saveBegin saveDeviceProfile saveDeviceLight saveEnd", []string{lightsSaved}},
		"the lighting, Discard":     {lighting, both, saveDiscard, "", nil},
	}, func(t *testing.T, c struct {
		before func(*page)
		asks   string
		answer string
		calls  string
		saves  []string
	}) {
		p := open(t, screen{})
		c.before(p)
		p.lightsX()
		p.fromNow()
		p.closeWindow()
		p.footAsks("after the click on the close button", c.asks)
		clicking(c.answer)(p)
		same(t, "the calls that save", p.savesAsked(), c.calls)
		same(t, "the saves", p.saves(), c.saves)
		p.closed("after the answer", true)
		p.bar("after the answer", "")
	})
}

func TestClosingTheWindowWithAPopupThatDoesNotSave(t *testing.T) {
	alongside(t)
	t.Run("as Commander refuses it", func(t *testing.T) {
		p := open(t, screen{})
		p.lightsX()
		p.next("saveDeviceProfile", object{"file": "save.failed"})
		p.fromNow()
		p.closeWindow()
		clicking(saveButton)(p)
		p.closed("after the failed save", false)
		p.popupOpen("after the failed save", true)
		same(t, "the line in the foot", p.footSays(), "Could not save. The drive is full.")
		same(t, "the foot", p.foot(), "Cancel, Save blue")
		same(t, "the text", p.value(popupText), "LightsX")
		p.bar("after the failed save", "")
		clicking(popupSave)(p)
		p.popupOpen("after the next save", false)
		p.closed("after the next save", false)
		p.bar("after the next save", "")
	})
	t.Run("as a field has a problem", func(t *testing.T) {
		p := open(t, screen{})
		p.lightsX()
		clicking(keyed("pop:step:2"))(p)
		p.next("saveDeviceProfile", refusedFor(1, 0, "title", "The text is too long."))
		p.fromNow()
		p.closeWindow()
		clicking(saveButton)(p)
		p.closed("after the refused save", false)
		same(t, "the step with the problem", p.steps()[0], "What this button shows now")
		same(t, "the lines under the fields", p.shownErrors(), []string{"The text is too long."})
		p.focus("after the refused save", "pop:text")
	})
	t.Run("as a new button has no step yet", func(t *testing.T) {
		p := open(t, screen{})
		clicking(at(8))(p)
		p.write(popupText, "Hello")
		p.forward(time.Second)
		p.fromNow()
		p.closeWindow()
		p.footAsks("after the click on the close button", kb7Closing)
		clicking(saveButton)(p)
		p.closed("after Save", false)
		same(t, "the saves", p.saves(), []string{})
		same(t, "the step", p.steps()[2], "3 What this button does now")
		same(t, "the line in the foot", p.footSays(), needsAStep)
		same(t, "the foot", p.foot(), "Cancel, Back, Save blue")
	})
	t.Run("as a new button shows nothing", func(t *testing.T) {
		p := open(t, screen{})
		p.js(stepPart, nil)
		clicking(at(8), popupNext, popupNext, keyed("pop:test:add"))(p)
		p.fromNow()
		p.closeWindow()
		p.footAsks("after the click on the close button", kb7Closing)
		clicking(saveButton)(p)
		p.closed("after Save", false)
		same(t, "the saves", p.saves(), []string{})
		same(t, "the step", p.steps()[0], "1 What this button shows now")
		p.focus("after Save", "pop:text")
	})
}

func TestClosingTheWindowWhileThePopupSaves(t *testing.T) {
	alongside(t)
	begin := func(t *testing.T, plan object) *page {
		p := open(t, screen{})
		p.lightsX()
		plan["wait"] = true
		p.next("saveDeviceProfile", plan)
		p.fromNow()
		clicking(popupSave)(p)
		p.closeWindow()
		same(t, "the foot during the save", p.foot(), "Cancel off, Saving blue busy")
		p.closed("during the save", false)
		return p
	}
	t.Run("that goes through", func(t *testing.T) {
		p := begin(t, object{})
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.closed("after the save", true)
		same(t, "the saves", p.saves(), []string{lightsSaved})
	})
	t.Run("that goes through with a change that waits", func(t *testing.T) {
		p := open(t, screen{})
		p.deleteAt(1)
		p.lightsX()
		p.next("saveDeviceProfile", object{"wait": true})
		p.fromNow()
		clicking(popupSave)(p)
		p.closeWindow()
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.closed("after the save", false)
		p.popupOpen("after the save", false)
		p.bar("after the save", kb7Closing)
	})
	t.Run("that fails", func(t *testing.T) {
		p := begin(t, object{"file": "save.failed"})
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.closed("after the save", false)
		same(t, "the line in the foot", p.footSays(), "Could not save. The drive is full.")
		clicking(popupSave)(p)
		p.popupOpen("after the next save", false)
		p.closed("after the next save", false)
	})
	t.Run("without an answer", func(t *testing.T) {
		p := begin(t, object{})
		p.closeWindow()
		p.closed("after two clicks in a second", false)
		p.forward(3 * time.Second)
		p.closed("without another click", false)
		p.closeWindow()
		p.closed("after a click five seconds later", true)
		same(t, "the saves", p.saves(), []string{lightsSaved})
	})
}

func (p *page) waitsForAPlacement() {
	p.t.Helper()
	p.lightsX()
	p.next("placeButton", object{"wait": true})
	p.put("copy", 1, "displaypad", "desktop")
	p.fromNow()
	clicking(popupSave)(p)
	same(p.t, "the foot while it waits", p.foot(), "Cancel, Saving blue busy")
	same(p.t, "the saves while it waits", p.saves(), []string{})
}

func TestClosingTheWindowWhileThePopupWaits(t *testing.T) {
	t.Run("and the wait ends", func(t *testing.T) {
		p := open(t, screen{before: keepStores})
		p.waitsForAPlacement()
		p.closeWindow()
		p.closed("while it waits", false)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the saves", p.saves(), []string{lightsSaved})
		p.closed("after the save", false)
		p.bar("after the save, with the copy that waits", kb7Closing)
	})
	each(t, map[string]struct {
		answer string
		closes bool
	}{"Discard": {saveDiscard, true}, "Keep editing": {saveKeep, false}}, func(t *testing.T, c struct {
		answer string
		closes bool
	}) {
		p := open(t, screen{before: keepStores})
		p.waitsForAPlacement()
		p.closeWindow()
		p.forward(5 * time.Second)
		p.closeWindow()
		p.closed("after a click five seconds later", false)
		p.footAsks("after a click five seconds later", kb7Closing)
		clicking(c.answer)(p)
		p.closed("after the answer", c.closes)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the saves once the wait is over", p.saves(), []string{})
		if !c.closes {
			same(t, "the text", p.value(popupText), "LightsX")
			clicking(popupSave)(p)
			same(t, "the saves after Save", p.saves(), []string{lightsSaved})
		}
	})
}

func TestKeysInTheQuestionOfThePopup(t *testing.T) {
	p := open(t, screen{})
	p.lightsX()
	p.closeWindow()
	round := []string{}
	for range 3 {
		p.press("Tab", 0)
		round = append(round, p.seen().Focus)
	}
	same(t, "Tab goes to", round, []string{"save:discard", "save:keep", "save:all"})
	p.press("Tab", withShift)
	p.focus("after Shift+Tab", "save:keep")
	keying("Enter")(p)
	p.footAsks("after Enter on Keep editing", afterChange)
	p.focus("after Enter on Keep editing", "pop:text")
	p.closeWindow()
	p.doubleClick(saveKeep)
	p.forward(time.Second)
	p.popupOpen("after a double click on Keep editing", true)
	p.footAsks("after a double click on Keep editing", afterChange)
	same(t, "the saves after a double click on Keep editing", p.savesAsked(), "")

	p.write(popupText, "X")
	clicking(lookStep, moreIcons)(p)
	p.setFocus(iconFile)
	p.closeWindow()
	keying("Escape")(p)
	p.focus("one level deeper after Escape", "pop:icon:file")
	keying("Escape")(p)
	p.focus("in the step after another Escape", "pop:icons")
}

func TestWhatTheWindowIsToldOfThePopup(t *testing.T) {
	p := open(t, screen{})
	told := func(when string, want ...string) {
		t.Helper()
		same(t, "what the window is told "+when, p.asked("__unsaved"), want)
		p.fromNow()
	}
	p.fromNow()
	clicking(at(0), changeShows)(p)
	told("when the popup opens")
	p.write(popupText, "X")
	p.forward(time.Second)
	told("after the first letter", "__unsaved true")
	p.write(popupText, "Y")
	p.forward(time.Second)
	told("after the next letter")
	p.retype(popupText, "Lights")
	p.forward(time.Second)
	told("with the old text back", "__unsaved false")
	p.write(popupText, "X")
	clicking(popupCancel)(p)
	told("after Cancel", "__unsaved true", "__unsaved false")
	p.lightsX()
	clicking(popupSave)(p)
	told("after Save", "__unsaved true", "__unsaved false")
	p.bar("in the end", "")
}

func TestStateWhileThePopupIsOpen(t *testing.T) {
	p := open(t, screen{})
	p.lightsX()
	p.js(`document.querySelector('[data-key="pop:text"]').setSelectionRange(2, 4)`, nil)
	events := func() {
		for i := range 10 {
			p.become([]string{"owed", calm, "changed", "saved"}[i%4])
			p.wake()
		}
	}
	events()
	p.js(`window.dispatchEvent(new Event("focus")), 0`, nil)
	p.forward(time.Second)
	p.focus("after ten states", "pop:text")
	same(t, "the selected letters", p.selected(popupText), []int{2, 4})
	same(t, "the text", p.value(popupText), "LightsX")
	p.footAsks("after ten states", afterChange)
	p.closeWindow()
	p.press("Tab", 0)
	events()
	p.focus("in the question after ten more", "save:discard")
	p.footAsks("after ten more", kb7Closing)
}

func TestThePageGoesAwayWithThePopupOpen(t *testing.T) {
	each(t, map[string]struct {
		page, tab string
		gone      func(*page)
		errors    []string
		at, bar   string
		focus     string
	}{
		"the KB7's profile is deleted": {"kb7", "buttons", func(p *page) {
			p.next("deviceProfile", object{"error": kb7Locked})
			p.withoutSpaceTrader()
		}, []string{"Could not read this profile. The file is used by another program."}, "kb7", kb7Waits, "tab:buttons"},
		"the KB7's profile can't be read": {"kb7", "buttons", func(p *page) {
			p.next("deviceProfile", object{"error": kb7Locked})
			p.wake()
		}, []string{notReadable}, "kb7", kb7Waits, "tab:buttons"},
		"the DisplayPad's profile can't be read": {"displaypad", "displaypad:buttons", func(p *page) {
			p.next("deviceProfile", object{"error": kb7Locked})
			p.next("deviceProfile", object{"error": kb7Locked})
			p.wake()
		}, []string{notReadable}, "displaypad", padWaits, "tab:displaypad:buttons"},
		"the KB7 is switched off": {"kb7", "buttons", func(p *page) { p.become("without KB7"); p.forward(time.Second) }, nil, "g703", kb7Waits, "nav:g703"},
		"the folder doesn't load": {"kb7", "buttons", func(p *page) { p.become("folder"); p.forward(time.Second) }, []string{
			"Could not show the buttons. Commander can't read the configuration folder.",
			`reading C:\Example\Commander\devices\kb7\profiles\deep-dive.toml: line 12: expected value but found "]" instead`,
		}, "kb7", kb7Waits, "tab:buttons"},
		"the DisplayPad is switched off": {"displaypad", "displaypad:buttons", func(p *page) { p.become("without pad"); p.forward(time.Second) }, nil, "kb7", "You have unsaved changes in DisplayPad. / Save / Discard", "tab:buttons"},
		"the DisplayPad's profile is deleted": {"displaypad", "displaypad:buttons", func(p *page) {
			p.withoutSpaceTrader()
		}, nil, "displaypad", padWaits, "tab:displaypad:buttons"},
	}, func(t *testing.T, c struct {
		page, tab string
		gone      func(*page)
		errors    []string
		at, bar   string
		focus     string
	}) {
		t.Run("with a change", func(t *testing.T) {
			p := open(t, screen{})
			p.visitTab(c.page, c.tab)
			p.lightsX()
			p.fromNow()
			c.gone(p)
			p.popupOpen("after that", false)
			got := p.seen()
			same(t, "the errors", got.Errors, c.errors)
			same(t, "the page", got.Page, c.at)
			p.bar("after that", c.bar)
			p.focus("after that", c.focus)
			same(t, "the calls that save", p.savesAsked(), "")
			clicking(saveButton)(p)
			if saves := p.saves(); len(saves) != 1 || strings.Count(saves[0], "X,") != 1 {
				t.Errorf("the bar has to save the change once: %q", saves)
			}
		})
		t.Run("without a change", func(t *testing.T) {
			p := open(t, screen{})
			p.visitTab(c.page, c.tab)
			clicking(at(0), changeShows)(p)
			p.fromNow()
			c.gone(p)
			p.popupOpen("after that", false)
			p.bar("after that", "")
			same(t, "the calls that save", p.savesAsked(), "")
		})
	})
}

func TestThePageGoesAwayDuringASave(t *testing.T) {
	each(t, map[string]struct {
		page, tab string
		gone      func(*page)
		plan      object
		bar       string
	}{
		"the KB7 is switched off, and it is saved":       {"kb7", "buttons", func(p *page) { p.become("without KB7") }, object{}, ""},
		"the KB7 is switched off, and it is refused":     {"kb7", "buttons", func(p *page) { p.become("without KB7") }, object{"file": "save.failed"}, kb7Waits},
		"the DisplayPad's profile goes, and it is saved": {"displaypad", "displaypad:buttons", func(p *page) { p.withoutSpaceTrader() }, object{}, ""},
		"the DisplayPad's profile goes, and it fails": {"displaypad", "displaypad:buttons", func(p *page) {
			p.withoutSpaceTrader()
		}, object{"error": "saveDeviceProfile: something broke"}, padWaits},
	}, func(t *testing.T, c struct {
		page, tab string
		gone      func(*page)
		plan      object
		bar       string
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		p.lightsX()
		c.plan["wait"] = true
		p.next("saveDeviceProfile", c.plan)
		p.fromNow()
		clicking(popupSave)(p)
		c.gone(p)
		p.forward(time.Second)
		p.popupOpen("once the page is gone", false)
		before := p.seen()
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.popupOpen("after the answer", false)
		after := p.seen()
		same(t, "the dialogs after the answer", after.Dialogs, before.Dialogs)
		same(t, "the errors after the answer", after.Errors, before.Errors)
		same(t, "the page after the answer", after.Page, before.Page)
		p.bar("after the answer", c.bar)
		same(t, "how often it was saved", len(p.saves()), 1)
	})
}

func TestOutsideChangeBeforeThePageGoesAway(t *testing.T) {
	p := threeButtons(t)
	p.lightsX()
	p.next("deviceProfile", outside(0, "Lamps"))
	p.wake()
	p.become("folder")
	p.forward(time.Second)
	p.popupOpen("while the folder doesn't load", false)
	p.become(calm)
	p.forward(time.Second)
	same(t, "the buttons", p.titlesShown(), "LightsX Horn Map - - - - - - - - -")
	same(t, "the lines on the page", p.say(".bnote"), outsideLine+" / "+dragHint)
}

func TestLeaveThePopupWhileItWaits(t *testing.T) {
	waits := map[string]struct {
		begin func(*testing.T) *page
		ends  string
		saves []string
	}{
		"for a placement": {func(t *testing.T) *page {
			p := open(t, screen{before: keepStores})
			p.waitsForAPlacement()
			return p
		}, "placeButton", []string{}},
		"for a save of the bar": {func(t *testing.T) *page {
			p := open(t, screen{})
			p.deleteAt(1)
			p.next("saveDeviceProfile", object{"wait": true})
			p.fromNow()
			clicking(saveButton)(p)
			p.lightsX()
			clicking(popupSave)(p)
			same(t, "the foot while it waits", p.foot(), "Cancel, Saving blue busy")
			return p
		}, "saveDeviceProfile", []string{"kb7 1 b1: 1:0 Lights, " + otherButtons}},
	}
	for name, wait := range waits {
		each(t, map[string]func(*page){
			name + ", with Cancel": clicking(popupCancel),
			name + ", with Escape": keying("Escape"),
		}, func(t *testing.T, leave func(*page)) {
			p := wait.begin(t)
			p.forward(time.Minute)
			same(t, "the saves after a minute", p.saves(), wait.saves)
			leave(p)
			p.popupOpen("after that", false)
			p.focus("after that", "change:shows")
			p.release(wait.ends, 1)
			p.forward(time.Second)
			same(t, "the saves once the wait is over", p.saves(), wait.saves)
			same(t, "the first card", p.lines(firstCard)[0], "Text: Lights")
			p.fromNow()
			p.lightsX()
			clicking(popupSave)(p)
			same(t, "how often the next one is saved", len(p.saves()), 1)
			p.popupOpen("after the next one", false)
		})
	}
}

func TestOneSaveAfterTheWait(t *testing.T) {
	p := open(t, screen{})
	p.deleteAt(1)
	p.next("saveDeviceProfile", object{"wait": true})
	p.fromNow()
	clicking(saveButton)(p)
	p.lightsX()
	clicking(popupSave, popupCancel)(p)
	p.lightsX()
	clicking(popupSave)(p)
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
	same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:0 Lights, " + otherButtons, "kb7 1 s1: 1:0 LightsX, " + otherButtons})
	p.popupOpen("after the save", false)
}

func TestWorkDialogOverThePopup(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:buttons")
	p.lightsX()
	p.js(`document.querySelector('[data-key="pop:text"]').setSelectionRange(2, 4)`, nil)
	p.become("applying")
	p.forward(time.Second)
	dialogs := p.seen().Dialogs
	if len(dialogs) != 2 || !strings.Contains(strings.Join(dialogs, "+"), atWork) {
		t.Fatalf("the dialogs are %q", dialogs)
	}
	p.focus("during the work", "work")
	p.press("s", withCtrl)
	p.press("Escape", 0)
	p.closeWindow()
	p.focus("after a click on the close button", "work")
	p.become(calm)
	p.forward(time.Second)
	same(t, "the calls that save", p.savesAsked(), "")
	p.footAsks("after the work", padClosing)
	p.focus("after the work", "save:all")
	clicking(saveKeep)(p)
	p.focus("after Keep editing", "pop:text")
	same(t, "the selected letters", p.selected(popupText), []int{2, 4})
	same(t, "the text", p.value(popupText), "PowerX")
	p.failSave("not saved")
	keying("Escape")(p)
	p.focus("after a failed save of the KB7", "pop:text")
}

func TestWorkDialogAfterASaveOfThePopup(t *testing.T) {
	alongside(t)
	begin := func(t *testing.T) *page {
		p := open(t, screen{})
		p.lightsX()
		clicking(popupSave)(p)
		p.popupOpen("before the work", false)
		p.become("applying")
		p.forward(time.Second)
		p.dialog("during the work", atWork)
		return p
	}
	t.Run("that works", func(t *testing.T) {
		p := begin(t)
		p.become("saved")
		p.forward(time.Second)
		p.dialog("after the work", "")
		p.focus("after the work", "change:shows")
		same(t, "the line", p.seen().Saved, "Saved to the KB7. 3 pictures sent, 9 unchanged.")
	})
	t.Run("that fails", func(t *testing.T) {
		p := begin(t)
		p.become("not saved")
		p.dialog("after the failure", notSaved)
		p.focus("after the failure", "button Try again")
		p.fromNow()
		keying("Enter")(p)
		same(t, "the saves asked", p.asked("saveToKB7"), []string{`saveToKB7 {"device":"kb7"}`})
		p.become("applying")
		p.become("saved")
		p.forward(time.Second)
		p.dialog("after the next try", "")
		p.focus("after the next try", "change:shows")
	})
}

func TestPickedInThePopupForAMovedButton(t *testing.T) {
	font := func(p *page) { p.setFocus(fontList); p.press("End", 0); p.forward(time.Second) }
	each(t, map[string]struct {
		pick, call, path string
		do               func(*page)
		then             func(*page)
		want             int
	}{
		"symbol":                {"__pickPicture", "importPicture", "media/pictures/example.png", clicking(lookStep, moreIcons, iconFile), nil, 1},
		"picture":               {"__pickPicture", "importPicture", "media/pictures/example.png", clicking(kindPicture), nil, 1},
		"font":                  {"__pickFont", "importFont", "media/fonts/example.ttf", func(p *page) { clicking(lookStep)(p); font(p) }, nil, 1},
		"symbol, then Cancel":   {"__pickPicture", "importPicture", "media/pictures/example.png", clicking(lookStep, moreIcons, iconFile), clicking(popupCancel, saveButton), 0},
		"symbol, then no page":  {"__pickPicture", "importPicture", "media/pictures/example.png", clicking(lookStep, moreIcons, iconFile), func(p *page) { p.become("without KB7"); p.forward(time.Second); clicking(saveButton)(p) }, 0},
		"picture, then closing": {"__pickPicture", "importPicture", "media/pictures/example.png", clicking(kindPicture), func(p *page) { p.closeWindow(); clicking(saveButton)(p) }, 1},
	}, func(t *testing.T, c struct {
		pick, call, path string
		do               func(*page)
		then             func(*page)
		want             int
	}) {
		p := open(t, screen{})
		p.dragAndDrop(at(1), at(2), still)
		clicking(at(2), changeShows)(p)
		p.write(popupText, "Y")
		p.next(c.pick, object{"change": object{"path": `C:\Example\example`}})
		p.next(c.call, object{"wait": true})
		p.fromNow()
		c.do(p)
		if c.then == nil {
			c.then = clicking(popupSave)
		}
		c.then(p)
		p.release(c.call, 1)
		p.forward(time.Second)
		p.popupOpen("in the end", false)
		saves := p.asked("saveDeviceProfile", "saveDeviceProfiles")
		if len(saves) != 1 {
			t.Fatalf("the saves are %q, want one", saves)
		}
		with := 0
		for _, b := range strings.Split(saves[0], `"page"`) {
			if strings.Contains(b, c.path) {
				with++
				if !strings.Contains(b, `"position":2`) {
					t.Errorf("it is on another button: %s", b)
				}
			}
		}
		same(t, "the buttons that have it", with, c.want)
		same(t, "what is busy in the end", p.seen().Busy, []string{})
	})
}

func TestQuestionWhileRecordingInThePopup(t *testing.T) {
	each(t, map[string]struct {
		record func(*page)
		steps  string
	}{
		"one step":      {clicking(ofStep("keys", 0)), "HI"},
		"a sequence":    {clicking(addStep, addable("record")), "HI"},
		"not recording": {func(*page) {}, "HI"},
	}, func(t *testing.T, c struct {
		record func(*page)
		steps  string
	}) {
		p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H")}})
		clicking(addStep, addable("keys"))(p)
		p.chord("KeyI")
		c.record(p)
		p.closeWindow()
		p.footAsks("while recording", kb7Closing)
		same(t, "the box while the question shows", p.visible(recordBox), false)
		p.press("Tab", 0)
		p.focus("after Tab", "save:discard")
		keying("Escape")(p)
		p.footAsks("after Escape", afterChange)
		p.popupOpen("after Escape", true)
		same(t, "the steps", p.order(), c.steps)
		var inside bool
		p.js(`document.querySelector("dialog.bpop").contains(document.activeElement)`, &inside)
		same(t, "the focus is in the popup", inside, true)
	})
}

func TestWorkDialogWhileRecordingInThePopup(t *testing.T) {
	alongside(t)
	for name, first := range map[string]string{"one step": ofStep("keys", 0), "a sequence": addStep} {
		t.Run(name, func(t *testing.T) {
			p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H")}})
			clicking(first)(p)
			if first == addStep {
				clicking(addable("record"))(p)
			}
			p.failSave("not saved")
			same(t, "the dialog over the popup", strings.Contains(p.seen().dialog(), notSaved), true)
			keying("Escape")(p)
			p.popupOpen("after Escape", true)
			same(t, "the box after Escape", p.visible(recordBox), false)
			same(t, "the steps", p.order(), "H")
			p.focus("after Escape", "pop:keys:0")
		})
	}
}

func TestFocusAfterTheButtonBeforeTheSaveBarIsGone(t *testing.T) {
	each(t, map[string]struct {
		before func(*page)
		answer string
	}{
		"nothing had it": {func(p *page) { p.deleteAt(1); p.js(`document.activeElement.blur()`, nil) }, saveButton},
		"a button that is gone": {func(p *page) {
			p.dragWith(withCtrl, at(0), at(8), still)
			clicking(at(8))(p)
			p.setFocus(deleteButton)
		}, saveDiscard},
	}, func(t *testing.T, c struct {
		before func(*page)
		answer string
	}) {
		p := open(t, screen{})
		c.before(p)
		p.setFocus(c.answer)
		keying("Enter")(p)
		p.bar("after Enter", "")
		p.focus("after Enter", "tab:buttons")
	})
}

func TestLayoutOfTheQuestionInThePopup(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for name, on := range closingPages {
			for _, side := range []int{0, 480} {
				t.Run(fmt.Sprint(name, " ", theme, " ", side), func(t *testing.T) {
					t.Parallel()
					s := screen{theme: theme, width: 1150, height: 950}
					if side > 0 {
						s.setup = object{"settings": object{"sideWidth": side}}
					}
					p := open(t, s)
					p.visitTab(on.page, on.tab)
					p.lightsX()
					p.closeWindow()
					for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}, {1920, 1060}} {
						p.resize(size.width, size.height)
						foot, all := p.side(popupFoot), p.side(popup)
						near(t, fmt.Sprint(size.width, ": the bottom of the question in the popup"), foot.Bottom, all.Bottom-1)
						for _, key := range []string{saveButton, saveDiscard, saveKeep} {
							if b := p.side(key); b.Right > foot.Right-20 || b.Bottom > foot.Bottom-11 {
								t.Errorf("%d: %s ends at %.0f, %.0f, the foot at %.0f, %.0f", size.width, key, b.Right, b.Bottom, foot.Right, foot.Bottom)
							}
						}
						p.layout(t, fmt.Sprintf("button question %s %s %d %d", name, theme, side, size.width))
					}
				})
			}
		}
	}
}
