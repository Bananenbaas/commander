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
		TestChangeInBothCards, TestWaysToOpenThePopup, TestNewButton, TestNewButtonInAllSteps, TestDoubleClickOnNext, TestChangeSavesAtOnce, TestCancelChangesNothing,
		TestKeysInThePopup, TestTabStaysInThePopup, TestSaveThatFailsInThePopup, TestProblemsInThePopup, TestSaveTwice,
		TestChangedOutsideInThePopup, TestChangedOutsideWhileThePopupIsOpen, TestPopupSaveWithWaitingChanges, TestPopupSaveAfterAPlacement,
		TestOldAnswersInThePopup, TestStateInThePopup, TestPopupOfAProfileThatIsGone, TestPreviewInThePopup, TestSavedAtRestFromThePopup,
	)
}

const (
	popup       = "dialog.bpop"
	popupText   = `[data-key="pop:text"]`
	popupNext   = `[data-key="pop:next"]`
	popupBack   = `[data-key="pop:back"]`
	popupSave   = `[data-key="pop:save"]`
	popupCancel = `[data-key="pop:cancel"]`
	changeShows = `[data-key="change:shows"]`
	changeDoes  = `[data-key="change:does"]`

	needsAStep     = "Add a step or choose a status light."
	outsideInPopup = "This profile was changed outside Commander since you opened it."
	lightsSaved    = "kb7 1 b1: 1:0 LightsX, 1:1 Horn, " + otherButtons
)

func (p *page) visible(selector string) bool {
	p.t.Helper()
	var out bool
	p.js("testPage.shows(document.querySelector("+text(p.t, selector)+"))", &out)
	return out
}

func (p *page) choose(selector string) {
	p.t.Helper()
	p.click(selector)
	p.forward(time.Second)
	if p.visible(popup) {
		p.press("Escape", 0)
		p.forward(time.Second)
	}
}

func (p *page) popupOpen(when string, want bool) {
	p.t.Helper()
	var open, up bool
	p.js(`!!document.querySelector("dialog.bpop[open]")`, &open)
	p.js(`!!document.querySelector("dialog.bpop")`, &up)
	same(p.t, "the popup is open "+when, open, want)
	same(p.t, "the popup is in the page "+when, up, want)
}

func (p *page) steps() []string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll('[data-key^="pop:step:"]')).map(function (n) {
		return Array.from(n.children).map(function (c) { return c.textContent; }).join(" ") + (n.disabled ? " off" : "") + (n.getAttribute("aria-current") === "step" ? " now" : "");
	})`, &out)
	return out
}

func (p *page) foot() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(".bpop-foot button")).filter(testPage.shows).map(function (n) {
		return n.textContent + (n.classList.contains("primary") ? " blue" : "") + (n.disabled ? " off" : "") + (n.getAttribute("aria-busy") === "true" ? " busy" : "");
	})`, &out)
	return strings.Join(out, ", ")
}

func (p *page) footSays() string { p.t.Helper(); return p.say(".bpop-foot [role=status]") }

func (p *page) lightsX() {
	p.t.Helper()
	clicking(at(0), changeShows)(p)
	p.write(popupText, "X")
	p.forward(time.Second)
}

func TestChangeInBothCards(t *testing.T) {
	each(t, map[string]struct{ page, tab, full, empty string }{
		"KB7":        {"kb7", "buttons", "place:2", "place:8"},
		"DisplayPad": {"displaypad", "displaypad:buttons", "place:4", "place:9"},
	}, func(t *testing.T, c struct{ page, tab, full, empty string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		p.next("deviceProfile", aProfile("n1", longButtons()...))
		p.wake()
		for _, size := range []struct{ width, height int }{{1150, 950}, {1410, 1284}, {900, 600}} {
			p.resize(size.width, size.height)
			for _, place := range []string{"place:0", "place:1", "place:3", c.empty} {
				p.choose(keyed(place))
				where := fmt.Sprint(size.width, " ", place, ": ")
				same(t, where+"the names of the two", []string{p.say(changeShows), p.say(changeDoes)}, []string{"Change", "Change"})
				for i, key := range []string{changeShows, changeDoes} {
					card, change := p.side([]string{firstCard, secondCard}[i]), p.side(key)
					near(t, where+"the left edge of Change in its card", change.Left-card.Left, 21)
					near(t, where+"the room under Change", card.Bottom-change.Bottom, 21)
					near(t, where+"the height of Change", change.Bottom-change.Top, 30)
				}
				if shows, does := p.side(firstCard), p.side(secondCard); shows.Top == does.Top {
					near(t, where+"both stand at the same height", p.side(changeShows).Top, p.side(changeDoes).Top)
				}
			}
		}
		var described []string
		p.js(`["shows", "does"].map(function (k) {
			var n = document.querySelector('[data-key="change:' + k + '"]');
			return document.getElementById(n.getAttribute("aria-describedby")).textContent + ", " + n.getAttribute("aria-haspopup");
		})`, &described)
		same(t, "what a screen reader hears with Change", described, []string{"What this button shows, dialog", "What this button does, dialog"})
	})
}

func TestWaysToOpenThePopup(t *testing.T) {
	const (
		shows, looks, does = "What this button shows", "How this button looks", "What this button does"
		change             = "What this button shows now|How this button looks"
		steps              = "What this button does now"
		fresh              = "1 What this button shows now|2 How this button looks off|3 What this button does off"
	)
	focus := func(selector, key string) func(*page) {
		return func(p *page) { p.setFocus(selector); p.press(key, 0) }
	}
	each(t, map[string]struct {
		place string
		open  func(*page)
		want  string
		back  string
	}{
		"Change at what it shows":   {"place:1", clicking(changeShows), change, "change:shows"},
		"Change at what it does":    {"place:1", clicking(changeDoes), steps, "change:does"},
		"the large picture":         {"place:1", clicking(".blarge"), change, "place:1"},
		"Enter on a button":         {"place:1", focus(at(1), "Enter"), change, "place:1"},
		"the space bar on a button": {"place:1", focus(at(1), " "), change, "place:1"},
		"an empty place":            {"place:0", clicking(at(8)), fresh, "place:8"},
		"Enter on an empty place":   {"place:8", focus(at(8), "Enter"), fresh, "place:8"},
		"Change at an empty place":  {"place:8", clicking(changeShows), fresh, "change:shows"},
		"the other Change there":    {"place:8", clicking(changeDoes), fresh, "change:does"},
	}, func(t *testing.T, c struct {
		place string
		open  func(*page)
		want  string
		back  string
	}) {
		p := open(t, screen{})
		p.choose(keyed(c.place))
		p.popupOpen("before", false)
		c.open(p)
		p.forward(time.Second)
		p.popupOpen("after", true)
		same(t, "the steps", strings.Join(p.steps(), "|"), c.want)
		p.press("Escape", 0)
		p.popupOpen("after Escape", false)
		p.focus("after Escape", c.back)
	})
	t.Run("a click on a button only chooses it", func(t *testing.T) {
		p := open(t, screen{})
		clicking(at(1))(p)
		p.popupOpen("after the click", false)
		same(t, "the chosen button", p.chosen(), "Row 1, column 2: Horn")
	})
}

func TestNewButton(t *testing.T) {
	p := open(t, screen{})
	p.fromNow()
	clicking(at(8))(p)
	same(t, "the steps", p.steps(), []string{"1 What this button shows now", "2 How this button looks off", "3 What this button does off"})
	same(t, "the name of the popup", p.label(popup), "What this button shows")
	p.focus("in a new popup", "pop:text")
	same(t, "the foot in step 1", p.foot(), "Cancel, Next blue")
	p.do("Input.insertText", object{"text": "Hello"})
	clicking(popupNext)(p)
	same(t, "the steps after Next", p.steps(), []string{"1 What this button shows", "2 How this button looks now", "3 What this button does off"})
	same(t, "the foot in step 2", p.foot(), "Cancel, Back, Next blue")
	clicking(popupNext)(p)
	same(t, "the steps after Next again", p.steps(), []string{"1 What this button shows", "2 How this button looks", "3 What this button does now"})
	same(t, "the foot in step 3", p.foot(), "Cancel, Back, Save blue")
	clicking(popupSave)(p)
	p.popupOpen("after a save without a step", true)
	same(t, "the line in the foot", p.footSays(), needsAStep)
	same(t, "the calls that save", p.savesAsked(), "")
	clicking(popupBack, popupBack)(p)
	same(t, "the text after going back", p.value(popupText), "Hello")
	same(t, "the line in the foot after going back", p.footSays(), needsAStep)
	clicking(keyed("pop:step:3"))(p)
	same(t, "the step after a click on it", p.steps()[2], "3 What this button does now")
	clicking(popupCancel)(p)
	p.popupOpen("after Cancel", false)
	same(t, "the buttons", p.titlesShown(), firstPage)
	p.bar("after Cancel", "")
}

const stepPart = `CommanderButtonParts.does = { create: function (ctx) {
	var node = document.createElement("button");
	node.dataset.key = "pop:test:add";
	node.textContent = "Add";
	node.addEventListener("click", function () { ctx.edit("action", function (w) { w.steps.push({ keys: ["F9"] }); }); });
	return { node: node, refresh: function () {}, focus: function () { node.focus(); return true; }, end: function () {} };
} }, 0`

func TestNewButtonInAllSteps(t *testing.T) {
	p := open(t, screen{})
	p.js(stepPart, nil)
	p.fromNow()
	clicking(at(8), popupNext, popupNext)(p)
	same(t, "the foot while the button shows nothing", p.foot(), "Cancel, Back, Save blue off")
	clicking(popupBack, popupBack)(p)
	p.write(popupText, "Hello")
	p.press("Enter", 0)
	p.press("Enter", 0)
	same(t, "the steps after Enter in the text", p.steps()[1], "2 How this button looks now")
	clicking(popupNext)(p)
	p.focus("in step 3", "pop:test:add")
	same(t, "the foot with a text", p.foot(), "Cancel, Back, Save blue")
	clicking(keyed("pop:test:add"), popupSave)(p)
	p.popupOpen("after Save", false)
	same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:8 Hello, 2:0 Notes, 2:1 Record"})
	same(t, "the calls", p.savesAsked(), "saveDeviceProfile")
	same(t, "the chosen button", p.chosen(), "Row 3, column 3: Hello")
	same(t, "what it does", p.lines(secondCard), []string{"Press keys: F9", onPress})
	p.focus("after Save", "place:8")
	p.bar("after Save", "")
}

func (p *page) doubleClick(selector string) {
	p.t.Helper()
	at := p.middle(selector)
	for _, clicks := range []int{1, 2} {
		p.mouse("Pressed", at, clicks)
		p.mouse("Released", at, clicks)
	}
	p.forward(0)
}

func TestDoubleClickOnNext(t *testing.T) {
	p := open(t, screen{})
	p.js(stepPart, nil)
	clicking(at(8))(p)
	p.write(popupText, "Hello")
	p.fromNow()
	p.doubleClick(popupNext)
	same(t, "the step after a double click", p.steps()[1], "2 How this button looks now")
	p.doubleClick(popupNext)
	same(t, "the step after another one", p.steps()[2], "3 What this button does now")
	same(t, "the line in the foot", p.footSays(), "")
}

func TestChangeSavesAtOnce(t *testing.T) {
	each(t, map[string]struct{ page, tab, sent, shows string }{
		"KB7":        {"kb7", "buttons", lightsSaved, "Text: LightsX"},
		"DisplayPad": {"displaypad", "displaypad:buttons", "displaypad profiles/space-trader.toml b1: 1:0 PowerX, 1:1 Shields, 1:2 Engines, 1:3 Fuel, 1:4 Chat, 1:6 Map, 1:11 Desktop", "Text: PowerX"},
	}, func(t *testing.T, c struct{ page, tab, sent, shows string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		p.fromNow()
		p.lightsX()
		same(t, "the foot", p.foot(), "Cancel, Save blue")
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{c.sent})
		same(t, "the calls that save", p.savesAsked(), "saveDeviceProfile")
		p.popupOpen("after Save", false)
		p.bar("after Save", "")
		p.focus("after Save", "change:shows")
		same(t, "the first card", p.lines(firstCard)[0], c.shows)
	})
}

func TestCancelChangesNothing(t *testing.T) {
	each(t, map[string]func(*page){
		"Cancel":  clicking(popupCancel),
		"Escape":  func(p *page) { p.press("Escape", 0); p.forward(time.Second) },
		"Escape ": func(p *page) { p.setFocus(popupSave); p.press("Escape", 0); p.forward(time.Second) },
	}, func(t *testing.T, end func(*page)) {
		p := open(t, screen{})
		p.fromNow()
		p.lightsX()
		end(p)
		p.popupOpen("at the end", false)
		same(t, "the calls that save", p.savesAsked(), "")
		same(t, "the first card", p.lines(firstCard)[0], "Text: Lights")
		same(t, "the buttons", p.titlesShown(), firstPage)
		p.bar("at the end", "")
		p.focus("at the end", "change:shows")
		clicking(changeShows)(p)
		same(t, "the text in a new popup", p.value(popupText), "Lights")
	})
}

func TestKeysInThePopup(t *testing.T) {
	p := open(t, screen{})
	p.fromNow()
	p.lightsX()
	p.mouse("Pressed", point{X: 4, Y: 4}, 1)
	p.mouse("Released", point{X: 4, Y: 4}, 1)
	p.forward(0)
	p.popupOpen("after a click beside it", true)
	p.setFocus(popupText)
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the saves after Enter in the text", p.saves(), []string{lightsSaved})
	p.popupOpen("after Enter", false)

	p.fromNow()
	clicking(changeShows)(p)
	p.write(popupText, "Y")
	p.press("s", withCtrl)
	p.forward(time.Second)
	same(t, "the calls after Ctrl+S", p.savesAsked(), "saveDeviceProfile")
	p.popupOpen("after Ctrl+S", false)
	same(t, "the first card", p.lines(firstCard)[0], "Text: LightsXY")

	p.fromNow()
	clicking(at(8))(p)
	p.press("s", withCtrl)
	p.forward(time.Second)
	same(t, "the calls after Ctrl+S in step 1 of a new button", p.savesAsked(), "")
	same(t, "the steps after that", p.steps()[0], "1 What this button shows now")
	for range 3 {
		p.do("Input.dispatchKeyEvent", object{"type": "keyDown", "key": "Enter", "code": "Enter", "text": "\r", "windowsVirtualKeyCode": 13, "autoRepeat": true})
	}
	p.forward(0)
	same(t, "the steps while Enter is held", p.steps()[0], "1 What this button shows now")
}

func TestTabStaysInThePopup(t *testing.T) {
	p := open(t, screen{})
	clicking(at(0), changeShows)(p)
	round := []string{}
	for range 7 {
		p.press("Tab", 0)
		round = append(round, p.seen().Focus)
	}
	want := []string{"pop:cancel", "pop:save", "pop:step:1", "pop:step:2", "pop:device", "pop:kind:text", "pop:text"}
	same(t, "Tab goes to", round, want)
	for i := len(want) - 2; i >= 0; i-- {
		p.press("Tab", withShift)
		p.focus("after Shift+Tab", want[i])
	}
	p.press("Tab", withShift)
	p.focus("after Shift+Tab on the first one", "pop:text")
	var behind bool
	p.js(`(function (n) { n.focus(); return document.activeElement === n; }(document.querySelector('[data-key="place:1"]')))`, &behind)
	same(t, "the page behind takes the focus", behind, false)
}

func TestSaveThatFailsInThePopup(t *testing.T) {
	each(t, map[string]struct {
		plan object
		says string
	}{
		"refused":       {object{"file": "save.failed"}, "Could not save. The drive is full."},
		"a broken call": {object{"error": "saveDeviceProfile: something broke"}, "Could not save. Something broke."},
	}, func(t *testing.T, c struct {
		plan object
		says string
	}) {
		p := open(t, screen{})
		p.next("saveDeviceProfile", c.plan)
		p.lightsX()
		clicking(popupSave)(p)
		p.popupOpen("after the failed save", true)
		same(t, "the line in the foot", p.footSays(), c.says)
		same(t, "the text", p.value(popupText), "LightsX")
		same(t, "the foot", p.foot(), "Cancel, Save blue")
		same(t, "the errors on the page", p.seen().Errors, []string{})
		p.write(popupText, "Y")
		p.forward(time.Second)
		same(t, "the line in the foot after a change", p.footSays(), "")
		clicking(popupSave)(p)
		p.popupOpen("after the next save", false)
		same(t, "the first card", p.lines(firstCard)[0], "Text: LightsXY")
	})
}

func TestProblemsInThePopup(t *testing.T) {
	problem := func(position int, field, message string) object {
		return object{"file": "save.failed", "change": object{"errors": []object{{"page": 1, "position": position, "field": field, "step": -1, "message": message}}}}
	}
	p := open(t, screen{})
	p.next("saveDeviceProfile", problem(0, "title", "The text is too long."))
	p.lightsX()
	clicking(keyed("pop:step:2"), popupSave)(p)
	same(t, "the step with the problem", p.steps()[0], "What this button shows now")
	same(t, "the line under the text", p.say(popup+" .bfield:not([hidden]) .error"), "The text is too long.")
	same(t, "the line in the foot", p.footSays(), "")
	var invalid string
	p.js(`(function (n) { return n.getAttribute("aria-invalid") + " " + document.getElementById(n.getAttribute("aria-describedby")).textContent; }(document.querySelector('[data-key="pop:text"]')))`, &invalid)
	same(t, "what a screen reader hears at the text", invalid, "true The text is too long.")
	p.focus("after the problem", "pop:text")
	p.write(popupText, "Y")
	p.forward(time.Second)
	same(t, "the line under the text after a change", p.say(popup+" .bfield:not([hidden]) .error"), "")

	p.next("saveDeviceProfile", problem(0, "action", "The key is unknown."))
	clicking(popupSave)(p)
	same(t, "a problem of a step that isn't here", p.footSays(), "The key is unknown.")
	p.next("saveDeviceProfile", problem(0, "symbol", "The symbol is gone."))
	clicking(popupSave)(p)
	same(t, "the step of a problem of the icon", p.steps()[1], "How this button looks now")
	same(t, "the line under the icons", p.shownErrors(), []string{"The symbol is gone."})
	same(t, "the line in the foot at the icons", p.footSays(), "")
	p.next("saveDeviceProfile", problem(2, "action", "The key is unknown."))
	clicking(popupSave)(p)
	same(t, "a problem of another button", p.footSays(), "Could not save. Fix the problem on one of your buttons first.")
	clicking(popupCancel)(p)
	same(t, "the mark of the other button", p.flagged(), "place:2")
}

func TestSaveTwice(t *testing.T) {
	p := open(t, screen{})
	p.fromNow()
	p.lightsX()
	p.next("saveDeviceProfile", object{"wait": true})
	p.doubleClick(popupSave)
	p.forward(time.Second)
	same(t, "the foot while it saves", p.foot(), "Cancel off, Saving blue busy")
	p.focus("while it saves", "pop:save")
	var off bool
	p.js(`document.querySelector('[data-key="pop:text"]').closest("[inert]") !== null`, &off)
	same(t, "the fields are off while it saves", off, true)
	p.press("Escape", 0)
	p.press("Tab", 0)
	p.press("Enter", 0)
	p.press("s", withCtrl)
	p.popupOpen("after Escape while it saves", true)
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
	p.popupOpen("after the save", false)
	same(t, "the saves", p.saves(), []string{lightsSaved})
}

func TestChangedOutsideInThePopup(t *testing.T) {
	each(t, map[string]struct {
		change      object
		saves, next []string
	}{
		"at another place": {outside(2, "Chart"), []string{"kb7 1 b1: 1:0 LightsX, 1:1 Horn, 1:2 Map", "kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Chart"}, nil},
		"at this place":    {outside(0, "Lamps"), []string{"kb7 1 b1: 1:0 LightsX, 1:1 Horn, 1:2 Map"}, []string{"kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Map"}},
		"to the same text": {outside(0, "LightsX"), []string{"kb7 1 b1: 1:0 LightsX, 1:1 Horn, 1:2 Map", "kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Map"}, nil},
	}, func(t *testing.T, c struct {
		change      object
		saves, next []string
	}) {
		p := threeButtons(t)
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		p.lightsX()
		p.next("deviceProfile", c.change)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), c.saves)
		if c.next == nil {
			p.popupOpen("after the save", false)
			p.bar("after the save", "")
			return
		}
		p.popupOpen("after the save", true)
		same(t, "the line in the foot", p.footSays(), outsideInPopup)
		same(t, "the text", p.value(popupText), "LightsX")
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the next saves", p.saves(), c.next)
		p.popupOpen("after the next save", false)
		p.bar("after the next save", "")
	})
	t.Run("and it can't be read", func(t *testing.T) {
		p := threeButtons(t)
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		p.lightsX()
		p.next("deviceProfile", object{"error": "deviceProfile: something broke"})
		clicking(popupSave)(p)
		p.popupOpen("after the save", true)
		same(t, "the line in the foot", p.footSays(), "Could not read the game profile Space Trader. Something broke.")
	})
}

func TestChangedOutsideWhileThePopupIsOpen(t *testing.T) {
	each(t, map[string]struct {
		change object
		asks   bool
		sent   string
	}{
		"at another place": {outside(2, "Chart"), false, "kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Chart"},
		"at this place":    {outside(0, "Lamps"), true, "kb7 1 b2: 1:0 LightsX, 1:1 Horn, 1:2 Map"},
	}, func(t *testing.T, c struct {
		change object
		asks   bool
		sent   string
	}) {
		p := threeButtons(t)
		p.lightsX()
		p.next("deviceProfile", c.change)
		p.wake()
		same(t, "the text after the outside change", p.value(popupText), "LightsX")
		p.fromNow()
		clicking(popupSave)(p)
		if c.asks {
			same(t, "the line in the foot", p.footSays(), outsideInPopup)
			same(t, "the saves before the next click", p.saves(), []string{})
			clicking(popupSave)(p)
		}
		same(t, "the saves", p.saves(), []string{c.sent})
		p.popupOpen("after the save", false)
	})
}

func TestPopupSaveWithWaitingChanges(t *testing.T) {
	alongside(t)
	t.Run("at another place", func(t *testing.T) {
		p := open(t, screen{})
		p.deleteAt(1)
		p.fromNow()
		p.lightsX()
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{lightsSaved})
		p.popupOpen("after the save", false)
		p.bar("after the save", undoWaits)
		same(t, "the buttons", p.titlesShown(), "LightsX - Map Radio Camera Reset Chat - - - - -")
		same(t, "the lines after the save", p.say(".bnote"), "Saved. / Saving to the KB7 / "+dragHint)
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves of the bar", p.saves(), []string{"kb7 1 s1: 1:0 LightsX, " + otherButtons})
		p.bar("after the bar's save", "")
	})
	t.Run("at this place", func(t *testing.T) {
		p := open(t, screen{})
		p.dragAndDrop(at(0), at(8), still)
		p.fromNow()
		clicking(at(8), changeShows)(p)
		p.write(popupText, "X")
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:8 LightsX, 2:0 Notes, 2:1 Record"})
		p.popupOpen("after the save", false)
		p.bar("after the save", "")
	})
	t.Run("on another profile", func(t *testing.T) {
		p := open(t, screen{})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		same(t, "the chosen button", p.chosen(), "Row 3, column 2: Lights")
		p.fromNow()
		clicking(changeShows)(p)
		p.write(popupText, "X")
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{"kb7 0 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:7 LightsX, 2:0 Notes, 2:1 Record and kb7 1 b1: 1:1 Horn, " + otherButtons})
		p.popupOpen("after the save", false)
		p.bar("after the save", "")
	})
	t.Run("and that save fails", func(t *testing.T) {
		p := open(t, screen{})
		p.dragAndDrop(at(0), at(8), still)
		clicking(at(8), changeShows)(p)
		p.write(popupText, "X")
		p.next("saveDeviceProfile", object{"file": "save.failed"})
		clicking(popupSave)(p)
		same(t, "the line in the foot", p.footSays(), "Could not save. The drive is full.")
		clicking(popupCancel)(p)
		same(t, "the buttons after Cancel", p.titlesShown(), "- Horn Map Radio Camera Reset Chat - Lights - - -")
		p.bar("after Cancel", undoWaits)
	})
	t.Run("and another one has a problem", func(t *testing.T) {
		p := open(t, screen{plans: map[string]object{"deviceProfile": aProfile("b1", aButton(0, "Lights", nil), aButton(1, "Horn", object{"steps": []object{}}))}})
		p.dragAndDrop(at(1), at(8), still)
		p.dragAndDrop(at(0), at(7), still)
		p.fromNow()
		clicking(at(7), changeShows)(p)
		p.write(popupText, "X")
		clicking(popupSave)(p)
		same(t, "the saves", p.saves(), []string{})
		same(t, "the line in the foot", p.footSays(), "Could not save. Fix the problem on one of your buttons first.")
		clicking(popupCancel)(p)
		same(t, "the mark in the grid", p.flagged(), "place:8")
	})
}

func TestPopupSaveAfterAPlacement(t *testing.T) {
	p := open(t, screen{before: keepStores})
	p.lightsX()
	p.next("placeButton", object{"wait": true})
	p.put("copy", 1, "displaypad", "desktop")
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "the saves while a button is placed", p.saves(), []string{})
	same(t, "the foot while a button is placed", p.foot(), "Cancel, Saving blue busy")
	p.release("placeButton", 1)
	p.forward(time.Second)
	same(t, "the saves after that", p.saves(), []string{lightsSaved})
	p.popupOpen("after that", false)
	p.bar("after that", undoWaits)
}

func TestOldAnswersInThePopup(t *testing.T) {
	older := func() object {
		out := outside(-1, "")
		out["wait"] = true
		return out
	}
	p := threeButtons(t)
	p.lightsX()
	p.next("deviceProfile", older())
	p.wake()
	p.release("deviceProfile", 1)
	p.forward(time.Second)
	same(t, "the text after an answer", p.value(popupText), "LightsX")
	p.focus("after an answer", "pop:text")
	p.next("deviceProfile", older())
	p.wake()
	clicking(popupSave)(p)
	p.popupOpen("after the save", false)
	p.release("deviceProfile", 1)
	p.forward(time.Second)
	same(t, "the first card after an older answer", p.lines(firstCard)[0], "Text: LightsX")
	p.bar("after an older answer", "")
}

func TestStateInThePopup(t *testing.T) {
	p := open(t, screen{})
	p.lightsX()
	p.js(`document.querySelector('[data-key="pop:text"]').setSelectionRange(2, 4)`, nil)
	for _, state := range []string{"owed", calm, "owed"} {
		p.become(state)
		p.wake()
	}
	p.focus("after three states", "pop:text")
	var caret []int
	p.js(`(function (n) { return [n.selectionStart, n.selectionEnd]; }(document.querySelector('[data-key="pop:text"]')))`, &caret)
	same(t, "the selected letters", caret, []int{2, 4})
	same(t, "the text", p.value(popupText), "LightsX")
}

func TestPopupOfAProfileThatIsGone(t *testing.T) {
	p := open(t, screen{before: keepStores})
	p.lightsX()
	p.js(`testStores.kb7.show(0), 0`, nil)
	p.forward(time.Second)
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "the saves", p.saves(), []string{})
	p.popupOpen("after the save", false)
	same(t, "the first card", p.lines(firstCard)[0], "Text: Lights")
}

func TestPreviewInThePopup(t *testing.T) {
	const image = popup + " .bpop-stage img"
	source := func(p *page) string {
		var out string
		p.js(`(function (n) { return testPage.shows(n) ? n.getAttribute("src") : ""; }(document.querySelector(`+text(t, image)+`)))`, &out)
		return out
	}
	p := open(t, screen{})
	p.fromNow()
	clicking(at(0), changeShows)(p)
	first := source(p)
	if first == "" {
		t.Fatal("the popup shows no picture of the button")
	}
	same(t, "the pictures asked for the button that is shown already", len(p.asked("renderButton")), 0)
	p.next("renderButton", object{"wait": true})
	p.write(popupText, "X")
	p.forward(time.Second)
	asked := p.asked("renderButton")
	if len(asked) != 1 || !strings.Contains(asked[0], `"title":"LightsX"`) || !strings.Contains(asked[0], `"large":true`) {
		t.Errorf("the popup asked %q, want one large picture", asked)
	}
	same(t, "the picture while the next one is drawn", source(p), first)
	p.release("renderButton", 1)
	if source(p) == first {
		t.Error("the picture does not follow the text")
	}
	p.next("renderButton", object{"error": "renderButton: the font is gone"})
	p.write(popupText, "Y")
	p.forward(time.Second)
	same(t, "a picture that can't be drawn", p.say(popup+" .bpop-stage"), "Could not draw this button. The font is gone.")
	p.write(popupText, "Z")
	p.forward(time.Second)
	same(t, "the next picture", p.say(popup+" .bpop-stage"), "")
	same(t, "the picture in the grid", p.label(at(0)), "Row 1, column 1: Lights")
}

func TestSavedAtRestFromThePopup(t *testing.T) {
	const line = "Saved. The KB7 will get your changes when you restore your Commander settings."
	p := open(t, screen{state: "rest"})
	p.visitTab("kb7", "buttons")
	p.lightsX()
	clicking(popupSave)(p)
	same(t, "the line after the save", p.seen().Saved, line)
	p.visitTab("displaypad", "displaypad:buttons")
	p.lightsX()
	clicking(popupSave)(p)
	same(t, "the line after a save of the DisplayPad", p.seen().Saved, "")
}
