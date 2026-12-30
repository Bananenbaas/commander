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
		TestPlacesToChooseFrom, TestPlacesOnAnotherPage, TestMoveToAChosenPlace, TestCopyToAChosenPlace, TestSwapWithATakenPlace, TestCopyToAnotherProfile, TestMoveToTheDisplayPad, TestPlaceInTheDisplayPadsOwnProfile,
		TestFullGameProfile, TestPageWithRoom, TestOlderTargetInTheDialog, TestTargetThatDoesNotLoad, TestTargetWithWaitingChanges, TestPicturesOfTheTarget,
		TestPlacesByKeyboard, TestDialogOfPlacesCloses, TestStateInTheDialogOfPlaces, TestChangesWhileAButtonIsSent, TestPlaceDuringASave, TestCtrlSInTheDialogOfPlaces, TestWorkOverTheDialogOfPlaces, TestPlacementThatFails,
		TestLightWithoutAStepOnTheWayToTheDisplayPad, TestLabelLeftBehind, TestTextShortenedOnTheWayToTheDisplayPad, TestValueOnTheWayToTheKB7, TestValueWithoutAStepOnTheWayToTheKB7, TestDialogOfPlacesOfAPageThatGoes, TestClosingTheWindowWithTheDialogOfPlaces, TestDoubleClicksAndTheDialogOfPlaces, TestDialogOfPlacesInEveryRoom, TestLayoutOfTheDialogOfPlaces,
	)
}

const (
	placeDialog  = "dialog.bmap"
	copyButton   = `[data-key="button:copy"]`
	moveButton   = `[data-key="button:move"]`
	targetDevice = `[data-key="to:device"]`
	targetGame   = `[data-key="to:profile"]`
	targetCancel = `[data-key="to:cancel"]`

	swapLine  = "Choose a spot. If it already has a button, the two swap."
	emptyLine = "Choose an empty spot."

	padOff = "(Power) (Shields) (Engines) (Fuel) (Chat) - (Map) - - - - (Desktop)"
)

func goal(position int) string { return keyed(fmt.Sprint("to:place:", position)) }

func (p *page) goals() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll("dialog.bmap .bplace")).filter(testPage.shows).map(function (n) {
		var name = n.classList.contains("empty") ? "-" : n.getAttribute("aria-label").replace(/^[^:]*: /, "");
		return n.classList.contains("here") ? "[" + name + "]" : n.disabled ? "(" + name + ")" : name;
	})`, &out)
	return strings.Join(out, " ")
}

func (p *page) goalLine() string { p.t.Helper(); return p.say(placeDialog + " .bmap-line") }

func (p *page) placesUp(when string, want bool) {
	p.t.Helper()
	var up bool
	p.js(`!!document.querySelector("dialog.bmap")`, &up)
	same(p.t, "the dialog with the places "+when, up, want)
}

func (p *page) pick(list string, down int) {
	p.t.Helper()
	p.setFocus(list)
	for range down {
		p.press("ArrowDown", 0)
	}
	p.forward(time.Second)
}

func (p *page) shownProfile() string {
	p.t.Helper()
	var out string
	p.js(`document.querySelector('#main .chips [aria-pressed="true"]').dataset.key`, &out)
	return out
}

func TestPlacesToChooseFrom(t *testing.T) {
	each(t, map[string]struct {
		page, tab, how, heading, line, goals, focus, pages string
	}{
		"copy on the KB7": {"kb7", "buttons", copyButton, "Copy the button to", emptyLine,
			"[Lights] (Horn) (Map) (Radio) (Camera) (Reset) (Chat) - - - - -", "to:profile", "to:page:1 to:page:2 to:page:3"},
		"move on the KB7": {"kb7", "buttons", moveButton, "Move the button to", swapLine,
			"[Lights] Horn Map Radio Camera Reset Chat - - - - -", "to:place:7", "to:page:1 to:page:2 to:page:3"},
		"copy on the DisplayPad": {"displaypad", "displaypad:buttons", copyButton, "Copy the button to", emptyLine,
			"[Power] (Shields) (Engines) (Fuel) (Chat) - (Map) - - - - (Desktop)", "to:profile", ""},
		"move on the DisplayPad": {"displaypad", "displaypad:buttons", moveButton, "Move the button to", swapLine,
			"[Power] Shields Engines Fuel Chat - Map - - - - Desktop", "to:place:5", ""},
	}, func(t *testing.T, c struct {
		page, tab, how, heading, line, goals, focus, pages string
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		p.fromNow()
		clicking(c.how)(p)
		p.placesUp("after the click", true)
		same(t, "the heading", p.say(placeDialog+" h2"), c.heading)
		same(t, "the line", p.goalLine(), c.line)
		same(t, "the places", p.goals(), c.goals)
		p.focus("in the dialog", c.focus)
		var pages, labels, unlabeled []string
		var named string
		p.js(`Array.from(document.querySelectorAll('[data-key^="to:page:"]')).filter(testPage.shows).map(function (n) { return n.dataset.key; })`, &pages)
		same(t, "the pages", strings.Join(pages, " "), c.pages)
		p.js(`Array.from(document.querySelectorAll("dialog.bmap .bfield > .label-caps")).filter(testPage.shows).map(testPage.say)`, &labels)
		same(t, "the labels", strings.Join(labels, " / "), strings.TrimSuffix("Device / Game profile / Page", map[bool]string{true: " / Page"}[c.pages == ""]))
		p.js("testLayout.unlabeled()", &unlabeled)
		same(t, "the fields without a visible label", unlabeled, []string{})
		p.js(`(function (n) { return document.getElementById(n.getAttribute("aria-labelledby")).textContent; }(document.querySelector("dialog.bmap")))`, &named)
		same(t, "the name of the dialog", named, c.heading)
		p.js(`(function (n) { return n.getAttribute("role") + ": " + document.getElementById(n.getAttribute("aria-labelledby")).textContent; }(document.querySelector("dialog.bmap .bplaces")))`, &named)
		same(t, "the name of the places", named, "group: "+c.line)
		same(t, "the calls", p.asked("placeButton", "deviceProfile"), []string{})
		clicking(targetCancel)(p)
		p.placesUp("after Cancel", false)
		p.focus("after Cancel", strings.TrimSuffix(strings.TrimPrefix(c.how, `[data-key="`), `"]`))
		p.bar("after Cancel", "")
	})
}

func TestPlacesOnAnotherPage(t *testing.T) {
	p := open(t, screen{})
	clicking(moveButton, keyed("to:page:2"))(p)
	same(t, "the line on page 2", p.goalLine(), emptyLine)
	same(t, "the places on page 2", p.goals(), "(Notes) (Record) - - - - - - - - - -")
	p.focus("after the click", "to:page:2")
	p.press("ArrowRight", 0)
	p.focus("after ArrowRight", "to:page:3")
	same(t, "the places on page 3", p.goals(), "- - - - - - - - - - -")
	p.press("ArrowRight", 0)
	same(t, "the line on page 1", p.goalLine(), swapLine)
}

func TestMoveToAChosenPlace(t *testing.T) {
	each(t, map[string]struct {
		picks                  []string
		buttons, chosen, focus string
	}{
		"an empty place":  {[]string{goal(8)}, "- Horn Map Radio Camera Reset Chat - Lights - - -", "Row 3, column 3: Lights", "place:8"},
		"on another page": {[]string{keyed("to:page:2"), goal(5)}, "Notes Record - - - Lights - - - - - -", "Row 2, column 3: Lights", "place:5"},
	}, func(t *testing.T, c struct {
		picks                  []string
		buttons, chosen, focus string
	}) {
		p := open(t, screen{})
		p.fromNow()
		clicking(moveButton)(p)
		clicking(c.picks[:len(c.picks)-1]...)(p)
		p.click(c.picks[len(c.picks)-1])
		p.forward(ms(300))
		p.placesUp("after the choice", false)
		same(t, "the buttons", p.titlesShown(), c.buttons)
		same(t, "the chosen button", p.chosen(), c.chosen)
		same(t, "the place that is marked", p.landed(), c.focus)
		p.focus("after the choice", c.focus)
		p.bar("after the choice", undoWaits)
		same(t, "the calls", p.asked(append(everySave, "placeButton")...), []string{})
		clicking(saveDiscard, keyed("bpage:1"))(p)
		same(t, "the buttons after Discard", p.titlesShown(), firstPage)
	})
}

func TestSwapWithATakenPlace(t *testing.T) {
	p := open(t, screen{})
	clicking(moveButton, goal(4))(p)
	same(t, "the buttons", p.titlesShown(), "Camera Horn Map Radio Lights Reset Chat - - - - -")
	same(t, "the chosen button", p.chosen(), "Row 2, column 2: Lights")
	p.focus("after the choice", "place:4")
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:0 Camera, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Lights, 1:5 Reset, 1:6 Chat, 2:0 Notes, 2:1 Record"})
}

func (p *page) placedOnce(mode, to string) {
	p.t.Helper()
	asked := p.asked("placeButton")
	if len(asked) != 1 || !strings.Contains(asked[0], `"mode":"`+mode+`"`) || !strings.Contains(asked[0], `"to":`+to) {
		p.t.Errorf("the calls are %q, want one to %s %s", asked, mode, to)
	}
}

func TestCopyToAChosenPlace(t *testing.T) {
	each(t, map[string]struct {
		picks                      []string
		to, buttons, chosen, focus string
	}{
		"on this page":    {[]string{goal(8)}, `{"device":"kb7","profile":1,"page":1,"position":8}`, "Lights Horn Map Radio Camera Reset Chat - Lights - - -", "Row 3, column 3: Lights", "place:8"},
		"on another page": {[]string{keyed("to:page:3"), goal(10)}, `{"device":"kb7","profile":1,"page":3,"position":10}`, "- - - - - - - - - - Lights", "Row 4, column 2: Lights", "place:10"},
	}, func(t *testing.T, c struct {
		picks                      []string
		to, buttons, chosen, focus string
	}) {
		p := open(t, screen{})
		p.fromNow()
		clicking(append([]string{copyButton}, c.picks...)...)(p)
		p.placedOnce("copy", c.to)
		p.placesUp("after the choice", false)
		same(t, "the buttons", p.titlesShown(), c.buttons)
		same(t, "the chosen button", p.chosen(), c.chosen)
		p.focus("after the choice", c.focus)
		p.bar("after the choice", undoWaits)
		same(t, "the calls that save", p.savesAsked(), "")
	})
}

func TestCopyToAnotherProfile(t *testing.T) {
	each(t, map[string]struct{ how, mode, own string }{
		"copy": {copyButton, "copy", ""},
		"move": {moveButton, "move", " and kb7 1 b1: 1:1 Horn, " + otherButtons},
	}, func(t *testing.T, c struct{ how, mode, own string }) {
		p := open(t, screen{})
		clicking(c.how)(p)
		p.setFocus(targetGame)
		p.press("ArrowUp", 0)
		p.forward(time.Second)
		same(t, "the line", p.goalLine(), emptyLine)
		same(t, "the places", p.goals(), "(Lights) (Horn) (Map) (Radio) (Camera) (Reset) (Chat) - - - - -")
		p.fromNow()
		clicking(keyed("to:page:2"), goal(4))(p)
		p.placedOnce(c.mode, `{"device":"kb7","profile":0,"page":2,"position":4}`)
		same(t, "the profile shown", p.shownProfile(), "profile:0")
		same(t, "the page shown", p.label(".bplaces"), "Buttons on page 2")
		same(t, "the chosen button", p.chosen(), "Row 2, column 2: Lights")
		p.focus("after the choice", "place:4")
		p.bar("after the choice", undoWaits)
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves", p.saves(), []string{"kb7 0 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 2:0 Notes, 2:1 Record, 2:4 Lights" + c.own})
		p.bar("after the save", "")
	})
}

func TestMoveToTheDisplayPad(t *testing.T) {
	each(t, map[string]struct{ how, mode, buttons, focus, own string }{
		"copy": {copyButton, "copy", firstPage, "button:copy", ""},
		"move": {moveButton, "move", "- Horn Map Radio Camera Reset Chat - - - - -", "place:0", "kb7 1 b1: 1:1 Horn, " + otherButtons + " and "},
	}, func(t *testing.T, c struct{ how, mode, buttons, focus, own string }) {
		p := open(t, screen{})
		clicking(c.how)(p)
		p.pick(targetDevice, 1)
		same(t, "the places", p.goals(), padOff)
		p.focus("after the choice of the device", "to:device")
		same(t, "the row of pages", p.visible(keyed("to:page:1")), false)
		p.fromNow()
		clicking(goal(8))(p)
		p.placedOnce(c.mode, `{"device":"displaypad","profile":"desktop","page":1,"position":8}`)
		same(t, "the profile shown", p.shownProfile(), "profile:1")
		same(t, "the buttons", p.titlesShown(), c.buttons)
		p.focus("after the choice", c.focus)
		p.bar("after the choice", undoWaits)
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves", p.saves(), []string{c.own + "displaypad desktop b1: 1:0 Power, 1:1 Shields, 1:2 Engines, 1:3 Fuel, 1:4 Chat, 1:6 Map, 1:8 Lights, 1:11 Desktop"})
		p.bar("after the save", "")
	})
}

func TestPlaceInTheDisplayPadsOwnProfile(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:buttons")
	p.fromNow()
	clicking(copyButton, goal(9))(p)
	p.placedOnce("copy", `{"device":"displaypad","profile":"profiles/space-trader.toml","page":1,"position":9}`)
	same(t, "the chosen button", p.chosen(), "Row 2, column 4: Power")
	p.bar("after the choice", undoWaits)
}

func fullKB7(free ...string) object {
	var all []object
	for page := 1; page <= 3; page++ {
		for position := range 12 {
			where := fmt.Sprintf("%d:%d", page, position)
			if where == "3:11" || strings.Contains(strings.Join(free, " "), where) {
				continue
			}
			all = append(all, aButton(position, fmt.Sprint("B", page, position), object{"page": page}))
		}
	}
	return aProfile("f1", all...)
}

func TestFullGameProfile(t *testing.T) {
	each(t, map[string]struct{ how, says string }{
		"copy": {copyButton, "Could not copy the button. That game profile is full."},
		"move": {moveButton, "Could not move the button. That game profile is full."},
	}, func(t *testing.T, c struct{ how, says string }) {
		p := open(t, screen{})
		clicking(c.how)(p)
		p.next("deviceProfile", fullKB7())
		p.setFocus(targetGame)
		p.press("ArrowUp", 0)
		p.forward(time.Second)
		same(t, "the line", p.goalLine(), c.says)
		if places := p.goals(); strings.Count(places, "(") != 12 {
			t.Errorf("the places are %q", places)
		}
		var red bool
		p.js(`document.querySelector("dialog.bmap .bmap-line").classList.contains("error")`, &red)
		same(t, "the line is an error", red, true)
		p.press("ArrowDown", 0)
		p.forward(time.Second)
		if line := p.goalLine(); strings.HasPrefix(line, "Could not") {
			t.Errorf("the line of another game profile is %q", line)
		}
	})
}

func TestPageWithRoom(t *testing.T) {
	p := open(t, screen{})
	clicking(copyButton)(p)
	p.next("deviceProfile", fullKB7("2:3"))
	p.setFocus(targetGame)
	p.press("ArrowUp", 0)
	p.forward(time.Second)
	var page string
	p.js(`document.querySelector('[data-key^="to:page:"][aria-pressed="true"]').dataset.key`, &page)
	same(t, "the page with room", page, "to:page:2")
	same(t, "the line", p.goalLine(), emptyLine)
	clicking(keyed("to:page:1"))(p)
	if places := p.goals(); strings.Count(places, "(B1") != 12 {
		t.Errorf("a full page that is chosen shows %q", places)
	}
}

func TestOlderTargetInTheDialog(t *testing.T) {
	p := open(t, screen{})
	clicking(copyButton)(p)
	older := aProfile("o1", aButton(3, "Older", nil))
	older["wait"], older["early"] = true, true
	p.next("deviceProfile", older)
	p.pick(targetDevice, 1)
	same(t, "the places while the target is read", strings.Trim(p.goals(), "() -"), "")
	var open int
	p.js(`document.querySelectorAll("dialog.bmap .bplace:not(:disabled)").length`, &open)
	same(t, "the places that can be chosen while the target is read", open, 0)
	p.next("deviceProfile", aProfile("n1", aButton(2, "Newer", nil)))
	p.pick(targetGame, 1)
	same(t, "the places", p.goals(), "- - (Newer) - - - - - - - - -")
	p.release("deviceProfile", 1)
	p.forward(time.Second)
	same(t, "the places after the older answer", p.goals(), "- - (Newer) - - - - - - - - -")
	p.next("deviceProfile", older)
	p.pick(targetGame, 1)
	clicking(targetCancel)(p)
	p.release("deviceProfile", 1)
	p.forward(time.Second)
	p.placesUp("after an answer that comes too late", false)
}

func TestTargetThatDoesNotLoad(t *testing.T) {
	p := open(t, screen{})
	clicking(moveButton)(p)
	p.next("deviceProfile", object{"error": "deviceProfile: the file is used by another program"})
	p.pick(targetDevice, 1)
	same(t, "the line", p.goalLine(), "Could not read the game profile Desktop. The file is used by another program.")
	var open int
	p.js(`document.querySelectorAll("dialog.bmap .bplace:not(:disabled)").length`, &open)
	same(t, "the places that can be chosen", open, 0)
	p.pick(targetGame, 1)
	same(t, "the line of the next one", p.goalLine(), emptyLine)
	same(t, "the places of the next one", p.goals(), padOff)
}

func TestTargetWithWaitingChanges(t *testing.T) {
	p := open(t, screen{})
	clicking(copyButton)(p)
	p.pick(targetDevice, 1)
	clicking(goal(5), at(1), copyButton)(p)
	p.fromNow()
	p.pick(targetDevice, 1)
	same(t, "the places with the first copy", p.goals(), "(Power) (Shields) (Engines) (Fuel) (Chat) (Lights) (Map) - - - - (Desktop)")
	same(t, "the reads", p.asked("deviceProfile"), []string{})
	clicking(goal(7))(p)
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the saves", p.saves(), []string{"displaypad desktop b1: 1:0 Power, 1:1 Shields, 1:2 Engines, 1:3 Fuel, 1:4 Chat, 1:5 Lights, 1:6 Map, 1:7 Horn, 1:11 Desktop"})
}

func TestPicturesOfTheTarget(t *testing.T) {
	p := open(t, screen{})
	p.fromNow()
	clicking(copyButton)(p)
	same(t, "the pictures asked for the page that is shown already", len(p.asked("renderButton")), 0)
	p.pick(targetDevice, 1)
	asked := p.asked("renderButton")
	for _, one := range asked {
		if !strings.Contains(one, `"device":"displaypad"`) || strings.Contains(one, `"large"`) {
			t.Errorf("a picture for the DisplayPad is asked as %s", one)
		}
	}
	same(t, "the pictures asked for the DisplayPad", len(asked), 7)
	var shown int
	p.js(`Array.from(document.querySelectorAll("dialog.bmap .bplace img")).filter(testPage.shows).filter(function (n) { return n.naturalWidth === 102; }).length`, &shown)
	same(t, "the pictures shown", shown, 7)
}

func TestPlacesByKeyboard(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(copyButton)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("after Enter", "to:profile")
	round := []string{}
	for range 5 {
		p.press("Tab", 0)
		round = append(round, p.seen().Focus)
	}
	want := []string{"to:page:1", "to:place:7", "to:cancel", "to:device", "to:profile"}
	same(t, "Tab goes to", round, want)
	for i := len(want) - 2; i >= 0; i-- {
		p.press("Tab", withShift)
		p.focus("after Shift+Tab", want[i])
	}
	p.setFocus(goal(7))
	for _, step := range []struct{ key, want string }{
		{"ArrowRight", "to:place:8"}, {"ArrowRight", "to:place:9"}, {"ArrowUp", "to:place:7"}, {"ArrowDown", "to:place:10"}, {"ArrowDown", "to:place:10"}, {"ArrowLeft", "to:place:9"},
	} {
		p.press(step.key, 0)
		p.focus("after "+step.key, step.want)
	}
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the buttons", p.titlesShown(), "Lights Horn Map Radio Camera Reset Chat - - Lights - -")
	p.focus("after Enter on a place", "place:9")
	var ring string
	p.js("getComputedStyle(document.querySelector("+text(t, at(9))+")).outlineOffset", &ring)
	same(t, "the ring of the keyboard focus around a place a button landed on", ring, "5px")
}

func TestDialogOfPlacesCloses(t *testing.T) {
	each(t, map[string]struct{ how, back string }{"copy": {copyButton, "button:copy"}, "move": {moveButton, "button:move"}}, func(t *testing.T, c struct{ how, back string }) {
		p := open(t, screen{})
		p.fromNow()
		clicking(c.how)(p)
		p.press("Escape", 0)
		p.forward(time.Second)
		p.placesUp("after Escape", false)
		p.focus("after Escape", c.back)
		same(t, "the calls", p.asked("placeButton"), []string{})
		same(t, "the buttons", p.titlesShown(), firstPage)
	})
}

func TestStateInTheDialogOfPlaces(t *testing.T) {
	each(t, map[string]struct{ page, tab, how, goals string }{
		"copy on the DisplayPad": {"displaypad", "displaypad:buttons", copyButton, "[Power] (Shields) (Engines) (Fuel) (Chat) - (Map) - - - - (Desktop)"},
		"move on the DisplayPad": {"displaypad", "displaypad:buttons", moveButton, "[Power] Shields Engines Fuel Chat - Map - - - - Desktop"},
		"copy on the KB7":        {"kb7", "buttons", copyButton, "[Lights] (Horn) (Map) (Radio) (Camera) (Reset) (Chat) - - - - -"},
		"move on the KB7":        {"kb7", "buttons", moveButton, "[Lights] Horn Map Radio Camera Reset Chat - - - - -"},
	}, func(t *testing.T, c struct{ page, tab, how, goals string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		clicking(c.how)(p)
		for _, key := range []string{targetDevice, goal(9), targetCancel} {
			p.setFocus(key)
			focus := p.seen().Focus
			for _, state := range []string{"saved", "owed", calm} {
				p.become(state)
				p.wake()
				p.focus("after a state", focus)
			}
		}
		var modal bool
		p.js(`!!document.querySelector("dialog.bmap[open]:modal")`, &modal)
		same(t, "the dialog holds the page after the states", modal, true)
		same(t, "the places", p.goals(), c.goals)
		p.setFocus(targetDevice)
		p.press("Tab", 0)
		p.focus("after Tab", "to:profile")
	})
}

func TestChangesWhileAButtonIsSent(t *testing.T) {
	each(t, map[string]struct{ how, buttons, own string }{
		"copy": {copyButton, "Lights - Chat Radio Camera Reset Map - - - - -", "1:0 Lights, "},
		"move": {moveButton, "- - Chat Radio Camera Reset Map - - - - -", ""},
	}, func(t *testing.T, c struct{ how, buttons, own string }) {
		p := open(t, screen{})
		clicking(c.how)(p)
		p.pick(targetDevice, 1)
		p.next("placeButton", object{"wait": true, "early": true})
		clicking(goal(5))(p)
		p.placesUp("while the button is sent", false)
		p.deleteAt(1)
		p.dragAndDrop(at(2), at(6), still)
		same(t, "the buttons while the button is sent", p.titlesShown(), "Lights - Chat Radio Camera Reset Map - - - - -")
		clicking(at(3), changeShows)(p)
		p.popupOpen("while the button is sent", false)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the buttons after the answer", p.titlesShown(), c.buttons)
		p.popupOpen("after the answer", true)
		p.write(popupText, "X")
		p.forward(time.Second)
		p.fromNow()
		clicking(popupSave)(p)
		p.popupOpen("after its Save", false)
		same(t, "the text typed meanwhile", p.lines(firstCard)[0], "Text: RadioX")
		clicking(saveButton)(p)
		p.bar("after the save", "")
		saves := p.saves()
		if len(saves) != 2 || !strings.HasPrefix(saves[1], "kb7 1 s1: "+c.own+"1:2 Chat, 1:3 RadioX, 1:4 Camera, 1:5 Reset, 1:6 Map, ") || strings.Count(saves[1], "1:5 Lights") != 1 {
			t.Errorf("the saves are %q", saves)
		}
	})
}

func TestPlaceDuringASave(t *testing.T) {
	p := open(t, screen{})
	p.deleteAt(1)
	p.next("saveDeviceProfile", object{"wait": true})
	clicking(saveButton, at(0), copyButton)(p)
	p.pick(targetDevice, 1)
	p.fromNow()
	clicking(goal(5))(p)
	same(t, "the calls while the page is saved", p.asked("placeButton"), []string{})
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
	p.placedOnce("copy", `{"device":"displaypad","profile":"desktop","page":1,"position":5}`)
	p.bar("after the save", undoWaits)
}

func TestCtrlSInTheDialogOfPlaces(t *testing.T) {
	p := open(t, screen{})
	p.deleteAt(1)
	clicking(at(0), moveButton)(p)
	p.setFocus(goal(8))
	p.press("s", withCtrl)
	p.forward(time.Second)
	same(t, "the saves", p.saves(), []string{"kb7 1 b1: 1:0 Lights, " + otherButtons})
	p.bar("after Ctrl+S", "")
	p.placesUp("after Ctrl+S", true)
	p.focus("after Ctrl+S", "to:place:8")
	same(t, "the places after Ctrl+S", p.goals(), "[Lights] - Map Radio Camera Reset Chat - - - - -")
	clicking(goal(1))(p)
	same(t, "the buttons", p.titlesShown(), "- Lights Map Radio Camera Reset Chat - - - - -")
	p.bar("after the choice", undoWaits)
}

func TestWorkOverTheDialogOfPlaces(t *testing.T) {
	p := open(t, screen{})
	clicking(copyButton)(p)
	p.setFocus(goal(8))
	p.become("applying")
	p.forward(time.Second)
	if up := p.seen().dialog(); !strings.Contains(up, atWork) {
		t.Fatalf("the dialogs are %q", up)
	}
	p.become(calm)
	p.forward(time.Second)
	p.placesUp("after the work", true)
	p.focus("after the work", "to:place:8")
	clicking(goal(8))(p)
	same(t, "the chosen button", p.chosen(), "Row 3, column 3: Lights")
}
func TestPlacementThatFails(t *testing.T) {
	each(t, map[string]struct {
		how  string
		plan object
		says string
	}{
		"a place taken meanwhile": {copyButton, object{"file": "placeButton.taken"}, "Could not copy the button. That spot already has a button."},
		"a call that breaks":      {moveButton, object{"error": "placeButton: something broke"}, "Could not read the game profile Desktop on the DisplayPad. Something broke."},
	}, func(t *testing.T, c struct {
		how  string
		plan object
		says string
	}) {
		p := open(t, screen{width: 900, height: 600})
		clicking(c.how)(p)
		p.pick(targetDevice, 1)
		p.next("placeButton", c.plan)
		clicking(goal(5))(p)
		p.placesUp("after the choice", false)
		same(t, "the errors", p.seen().Errors, []string{c.says})
		if line := p.side(".bnote .error:not([hidden])"); line.Bottom > 600 || line.Top < 0 {
			t.Errorf("the error stands from %.0f to %.0f, out of view", line.Top, line.Bottom)
		}
		same(t, "the buttons", p.titlesShown(), firstPage)
		p.bar("after the choice", "")
		p.focus("after the choice", strings.TrimSuffix(strings.TrimPrefix(c.how, `[data-key="`), `"]`))
	})
}

func TestLabelLeftBehind(t *testing.T) {
	const left = "The DisplayPad can't show the KB7's small label under this button, so the label was left out."
	p := open(t, screen{})
	p.next("placeButton", object{"change": object{"labelDropped": true}})
	clicking(at(4), copyButton)(p)
	p.pick(targetDevice, 1)
	clicking(goal(5))(p)
	same(t, "the lines", p.say(".bnote"), left+" / "+dragHint)
	clicking(copyButton)(p)
	p.pick(targetDevice, 1)
	clicking(goal(7))(p)
	same(t, "the lines after the next copy", p.say(".bnote"), dragHint)
}

func TestTextShortenedOnTheWayToTheDisplayPad(t *testing.T) {
	long := aProfile("b1", aButton(0, "Distance left to destination", nil))
	each(t, map[string]string{"copy": copyButton, "move": moveButton}, func(t *testing.T, how string) {
		p := open(t, screen{plans: map[string]object{"deviceProfile": long}})
		p.sendsToThePad(how, 5, nil)
		same(t, "the lines", p.say(".bnote"), shortenedTo("Distance left to")+" / "+dragHint)
	})
}

const (
	placeLost   = placeDialog + " .bmap-lost"
	valueStays  = "The KB7 can't show plugin values, so the button only shows the text before the value there."
	valueNoStep = "The KB7 can't show plugin values, and this button does nothing when you press it. Add a step first."
)

func (p *page) toTheKB7(how string) {
	p.t.Helper()
	clicking(how)(p)
	same(p.t, "the line about the value for its own device", p.say(placeLost), "")
	p.setFocus(targetDevice)
	p.press("Home", 0)
	p.forward(time.Second)
}

func TestValueOnTheWayToTheKB7(t *testing.T) {
	each(t, map[string]struct{ how, mode, own string }{
		"copy": {copyButton, "copy", ""},
		"move": {moveButton, "move", "displaypad profiles/space-trader.toml v1:  and "},
	}, func(t *testing.T, c struct{ how, mode, own string }) {
		p := onThePad(t, screen{}, aValue("sc", "speed", "Speed\n{value}"))
		p.toTheKB7(c.how)
		same(t, "the line before the choice", p.say(placeLost), valueStays)
		same(t, "the line under it", p.goalLine(), emptyLine)
		p.fromNow()
		clicking(goal(8))(p)
		p.placedOnce(c.mode, `{"device":"kb7","profile":0,"page":1,"position":8}`)
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves", p.saves(), []string{c.own + "kb7 0 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:8 Speed, 2:0 Notes, 2:1 Record"})
		p.bar("after the save", "")
		clicking(keyed("nav:kb7"), keyed("tab:buttons"))(p)
		same(t, "the errors on the KB7", p.seen().Errors, []string{})
	})
}

func TestLightWithoutAStepOnTheWayToTheDisplayPad(t *testing.T) {
	each(t, map[string]struct{ how, first, want string }{
		"copy": {copyButton, emptyLine, "Could not copy the button. Add at least one step first."},
		"move": {moveButton, swapLine, "Could not move the button. Add at least one step first."},
	}, func(t *testing.T, c struct{ how, first, want string }) {
		p := open(t, oneButton(object{"state": "Radio", "steps": []object{}}))
		clicking(c.how)(p)
		same(t, "the line on the KB7", p.goalLine(), c.first)
		p.pick(targetDevice, 1)
		same(t, "the line before the choice", p.goalLine(), c.want)
		same(t, "the places", p.goals(), strings.ReplaceAll(padOff, " -", " (-)"))
		clicking(targetCancel)(p)
	})
}

func TestValueWithoutAStepOnTheWayToTheKB7(t *testing.T) {
	for _, how := range []string{copyButton, moveButton} {
		p := onThePad(t, screen{}, with(aValue("sc", "speed", "Speed\n{value}"), "steps", []object{}))
		p.toTheKB7(how)
		same(t, "the line", p.goalLine(), valueNoStep)
		same(t, "the line about the value alone", p.say(placeLost), "")
		same(t, "the places", p.goals(), "(Lights) (Horn) (Map) (Radio) (Camera) (Reset) (Chat) (-) (-) (-) (-) (-)")
		p.focus("on the device", "to:device")
		p.press("End", 0)
		p.forward(time.Second)
		same(t, "the line back on the DisplayPad", p.goalLine(), map[string]string{copyButton: emptyLine, moveButton: swapLine}[how])
		clicking(targetCancel)(p)
	}
}

func TestDialogOfPlacesOfAPageThatGoes(t *testing.T) {
	each(t, map[string]struct{ page, tab, state string }{
		"the KB7":        {"kb7", "buttons", "without KB7"},
		"the DisplayPad": {"displaypad", "displaypad:buttons", "without pad"},
	}, func(t *testing.T, c struct{ page, tab, state string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		clicking(copyButton)(p)
		p.become(c.state)
		p.forward(time.Second)
		p.placesUp("after the device went away", false)
		if now := p.seen().Page; now == c.page {
			t.Errorf("the page is still %s", now)
		}
	})
	t.Run("a button that is gone", func(t *testing.T) {
		p := threeButtons(t)
		clicking(copyButton)(p)
		p.next("deviceProfile", aProfile("b2", aButton(1, "Horn", nil)))
		p.wake()
		p.placesUp("after the button was deleted outside", false)
	})
	t.Run("a game profile that can't be read anymore", func(t *testing.T) {
		p := open(t, screen{})
		clicking(copyButton)(p)
		p.next("deviceProfile", object{"error": kb7Locked})
		p.wake()
		p.placesUp("after the page went away", false)
		same(t, "the errors", p.seen().Errors, []string{notReadable})
	})
	t.Run("a target that goes away", func(t *testing.T) {
		p := open(t, screen{})
		clicking(copyButton)(p)
		p.pick(targetDevice, 1)
		p.become("without pad")
		p.forward(time.Second)
		p.placesUp("after the target went away", true)
		same(t, "the places", p.goals(), "[Lights] (Horn) (Map) (Radio) (Camera) (Reset) (Chat) - - - - -")
		var devices int
		p.js(`document.querySelector('[data-key="to:device"]').options.length`, &devices)
		same(t, "the devices left", devices, 1)
	})
}

func TestClosingTheWindowWithTheDialogOfPlaces(t *testing.T) {
	alongside(t)
	for name, on := range byName(closingPages) {
		each(t, map[string]struct{ how, answer, focus string }{
			name + ", copy": {copyButton, saveKeep, "button:copy"},
			name + ", move": {moveButton, saveDiscard, ""},
		}, func(t *testing.T, c struct{ how, answer, focus string }) {
			p := open(t, screen{})
			p.visitTab(on.page, on.tab)
			p.deleteAt(1)
			clicking(at(0), c.how)(p)
			p.pick(targetDevice, 1)
			p.closeWindow()
			p.placesUp("after the window was asked to close", false)
			p.bar("after the window was asked to close", on.asks)
			p.focus("after the window was asked to close", "save:all")
			p.closed("before the answer", false)
			clicking(c.answer)(p)
			p.closed("after the answer", c.focus == "")
			if c.focus != "" {
				p.focus("after the answer", c.focus)
			}
		})
	}
	t.Run("with nothing waiting", func(t *testing.T) {
		p := open(t, screen{})
		clicking(copyButton)(p)
		p.closeWindow()
		p.closed("at once", true)
	})

	t.Run("while the page saves", func(t *testing.T) {
		p := open(t, screen{})
		p.deleteAt(1)
		p.next("saveDeviceProfile", object{"wait": true})
		clicking(saveButton, at(0), copyButton)(p)
		p.placesUp("during the save", true)
		p.closeWindow()
		p.placesUp("after the window was asked to close", false)
		p.closed("during the save", false)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.closed("after the save", true)
	})
}

func TestDoubleClicksAndTheDialogOfPlaces(t *testing.T) {
	alongside(t)
	double := func(p *page, selector string) {
		at := p.middle(selector)
		for _, clicks := range []int{1, 2} {
			p.mouse("Pressed", at, clicks)
			p.mouse("Released", at, clicks)
			p.forward(ms(50))
		}
		p.forward(time.Second)
	}
	t.Run("on a place", func(t *testing.T) {
		p := open(t, screen{width: 900, height: 600})
		for position := 7; position < 12; position++ {
			clicking(at(0), copyButton)(p)
			double(p, goal(position))
			p.placesUp("after a double click", false)
			p.popupOpen("after a double click", false)
			p.focus("after a double click", fmt.Sprint("place:", position))
		}
		same(t, "the buttons", p.titlesShown(), "Lights Horn Map Radio Camera Reset Chat Lights Lights Lights Lights Lights")
	})
	t.Run("on Move to", func(t *testing.T) {
		for _, size := range []struct{ width, height int }{{900, 600}, {1150, 950}, {720, 600}} {
			p := open(t, screen{width: size.width, height: size.height})
			p.fromNow()
			double(p, moveButton)
			p.placesUp("after a double click", true)
			p.bar("after a double click", "")
			same(t, "the calls", p.asked("placeButton"), []string{})
		}
	})
	t.Run("whose second click lands on a place", func(t *testing.T) {
		p := open(t, screen{})
		clicking(moveButton)(p)
		at := p.middle(goal(8))
		p.mouse("Pressed", at, 2)
		p.mouse("Released", at, 2)
		p.forward(time.Second)
		p.placesUp("after the second click", true)
		p.bar("after the second click", "")
		clicking(goal(8))(p)
		p.placesUp("after a click", false)
	})
}

func TestDialogOfPlacesInEveryRoom(t *testing.T) {
	alongside(t)
	for _, on := range buttonPages[:2] {
		t.Run(on.name, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{})
			p.buttonPage(on.name, on.page, on.tab)
			clicking(moveButton)(p)
			for _, size := range []struct{ width, height int }{{900, 600}, {1150, 950}, {1920, 1060}, {3440, 1440}} {
				for down := range 2 {
					p.resize(size.width, size.height)
					where := fmt.Sprintf("%s %d, device %d: ", on.name, size.width, down+1)
					p.setFocus(targetDevice)
					p.press("Home", 0)
					p.pick(targetDevice, down)
					box, main, cancel, first := p.side(placeDialog), p.side("#main"), p.side(targetCancel), p.side(goal(0))
					near(t, where+"the middle across, as the page's", box.Left+box.Right, main.Left+main.Right)
					near(t, where+"the middle down, as the page's", box.Top+box.Bottom, main.Top+main.Bottom)
					if box.Top < 16 || cancel.Bottom > box.Bottom-19 {
						t.Errorf("%sthe dialog stands from %.0f to %.0f, and Cancel ends at %.0f", where, box.Top, box.Bottom, cancel.Bottom)
					}
					if w, h := first.Right-first.Left, first.Bottom-first.Top; w < 44 || h < 44 || w > 60.5 {
						t.Errorf("%sa place is %.1f x %.1f px", where, w, h)
					}
					near(t, where+"between two places", p.side(goal(1)).Left-first.Right, 8)
					near(t, where+"from the places to Cancel", cancel.Top-p.side(goal(9)).Bottom, 16)
					near(t, where+"the left edge of the places, as Cancel", first.Left, cancel.Left)
				}
			}
		})
	}
	t.Run("a room that changes", func(t *testing.T) {
		p := open(t, screen{width: 1150, height: 950})
		clicking(copyButton)(p)
		for _, size := range []struct{ width, height int }{{900, 600}, {1410, 1284}, {720, 480}} {
			p.resize(size.width, size.height)
			box, main := p.side(placeDialog), p.side("#main")
			near(t, fmt.Sprint(size.width, ": the middle across, as the page's"), box.Left+box.Right, main.Left+main.Right)
			if box.Top < 0 || box.Bottom > float64(size.height) {
				t.Errorf("%d: the dialog stands from %.0f to %.0f", size.width, box.Top, box.Bottom)
			}
		}
	})
}

func TestLayoutOfTheDialogOfPlaces(t *testing.T) {
	alongside(t)
	cases := map[string]func(*page){
		"copy": clicking(copyButton),
		"move": clicking(moveButton),
		"another device": func(p *page) {
			clicking(copyButton)(p)
			p.setFocus(targetDevice)
			p.press("End", 0)
			p.press("Home", 0)
			p.pick(targetDevice, map[string]int{"kb7": 1, "displaypad": 0}[p.seen().Page])
		},
		"full": func(p *page) {
			clicking(copyButton)(p)
			p.setFocus(targetDevice)
			p.press("End", 0)
			p.next("deviceProfile", fullKB7())
			p.press("Home", 0)
			p.forward(time.Second)
			if p.seen().Page == "kb7" {
				p.next("deviceProfile", fullKB7())
				p.setFocus(targetGame)
				p.press("Home", 0)
				p.forward(time.Second)
			}
		},
		"words twice as long": clicking(moveButton),
	}
	for name, do := range byName(cases) {
		for _, theme := range themes {
			for _, on := range buttonPages[:2] {
				t.Run(name+" "+on.name+" "+theme, func(t *testing.T) {
					t.Parallel()
					s := screen{theme: theme, width: 1150, height: 950, named: true}
					if name == "words twice as long" {
						s.before = twiceAsLong
					}
					p := open(t, s)
					p.buttonPage(on.name, on.page, on.tab)
					do(p)
					p.pointAway()
					p.placesUp("before the picture", true)
					for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
						p.resize(size.width, size.height)
						p.layout(t, fmt.Sprintf("button places %s %s %s %d", name, on.name, theme, size.width))
					}
				})
			}
		}
	}
}
