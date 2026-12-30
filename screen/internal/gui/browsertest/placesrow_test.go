// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared,
		"TestAProfileThatIsDragged", "TestADragThatMovesNoProfile", "TestProfilesMovedWithTheKeyboard", "TestMenuOfAProfile", "TestMovesWaitForSave",
		"TestTheBarNamesTheProfilesThatMoved", "TestMovesAreSaved", "TestTheDefaultProfileMoves", "TestMovesThatAreNotSaved", "TestMovesFromBeforeAnotherChange",
		"TestAPlaceWithoutAGameProfile", "TestAGameProfileOnAChosenPlace", "TestAChosenPlaceThatFails", "TestAFreePlaceWithUnsavedChanges", "TestFivePlacesInUse",
		"TestAButtonOnAFreePlace", "TestPlacesForAScreenReader", "TestAMoveWhileAFreePlaceShows", "TestAPlaceTakenMeanwhile", "TestLayoutOfThePlaces", "TestPlacesInAContrastTheme",
		"TestTheSidebarsOrderMovesNoPlaces", "TestAPlaceWithoutItsFile")
}

const (
	useIt         = `[data-key="profile:use"]`
	discardButton = `[data-key="save:discard"]`
	threeOfKB7    = "1 Desktop, 2 Space Trader now shown, 3 Deep Dive, 4 +, 5 +"
	orderWaits    = "You have unsaved changes in the order of the profiles on the KB7. Saving writes the buttons and lighting of "
	untilThen     = "Commander doesn't change it until you put a game profile here."
)

func chip(place int) string { return keyed(fmt.Sprint("profile:", place-1)) }

func (p *page) kb7Row() string {
	p.t.Helper()
	return strings.ReplaceAll(strings.Join(p.profileRow(), ", "), " / ", " ")
}

func (p *page) row7(when, want string) {
	p.t.Helper()
	same(p.t, "the places "+when, p.kb7Row(), want)
}

func (p *page) heardOfPlaces(when, want string) {
	p.t.Helper()
	var got string
	p.js(`document.querySelector(".places-said").textContent`, &got)
	same(p.t, "what a screen reader hears "+when, got, want)
}

func (p *page) chipInHand() rowDrag {
	p.t.Helper()
	var out rowDrag
	p.js(`(function () {
		var name = function (n) { return n ? testPage.say(n).replace(" / ", " ") : ""; };
		var hand = document.querySelector(".nav-carry");
		return { copy: name(hand), clinging: !!document.querySelector(".places.carrying"), dimmed: name(document.querySelector(".places .dragging")), target: name(document.querySelector(".places .chip.drop")) };
	}())`, &out)
	return out
}

func (p *page) savedPlaces() []string {
	p.t.Helper()
	return p.asked("saveBegin", "saveProfilePlaces", "saveEnd", "saveDeviceProfile", "saveDeviceLight", "saveGameProfile", "saveOrder", "saveToKB7")
}

func placesSent(version, places string) []string {
	return []string{"saveBegin {}", `saveProfilePlaces {"device":"kb7","version":"` + version + `","places":[` + places + `]}`, "saveEnd {}"}
}

func (p *page) placesVersion() string {
	p.t.Helper()
	var out string
	p.js("standIn.state().kb7.placesVersion", &out)
	return out
}

func sent(id string, place int) string {
	return fmt.Sprintf(`{"id":%q,"place":%d}`, id, place)
}

func TestAProfileThatIsDragged(t *testing.T) {
	p := open(t, screen{})
	p.row7("at first", threeOfKB7)
	p.dragRow(chip(3), p.middle(chip(4)), func() {
		same(t, "during the drag", p.chipInHand(), rowDrag{Copy: "3 Deep Dive", Dimmed: "3 Deep Dive", Target: "4 +", Clinging: true})
		p.row7("during the drag", threeOfKB7)
		p.shot("dragging a profile")
	})
	p.row7("on a free place", "1 Desktop, 2 Space Trader now shown, 3 +, 4 Deep Dive, 5 +")
	same(t, "after the drag", p.chipInHand(), rowDrag{})
	p.focus("after the drag", "profile:3")
	p.heardOfPlaces("after the drag", "Deep Dive, 4 of 5")
	p.dragRow(chip(4), p.middle(chip(2)), func() { same(t, "the target", p.chipInHand().Target, "2 Space Trader") })
	p.row7("on a place in use", "1 Desktop, 2 Deep Dive, 3 +, 4 Space Trader now shown, 5 +")
	p.forward(time.Second)
	same(t, "the tab", p.seen().Tab, "buttons")
	same(t, "what was written", p.savedPlaces(), []string{})
}

func TestADragThatMovesNoProfile(t *testing.T) {
	p := open(t, screen{})
	for name, to := range byName(map[string]point{"on itself": p.middle(chip(3)), "on a tab": p.middle(keyed("tab:lighting")), "in the sidebar": p.middle(spaceRow)}) {
		p.dragRow(chip(3), to, func() { same(t, "the target "+name, p.chipInHand().Target, "") })
		p.row7(name, threeOfKB7)
	}
	p.dragRow(chip(3), p.middle(chip(1)), func() {
		p.press("Escape", 0)
		same(t, "after Escape", p.chipInHand(), rowDrag{})
	})
	p.dragRow(chip(4), p.middle(chip(1)), func() { same(t, "a free place", p.chipInHand(), rowDrag{}) })
	p.dragRow(spaceRow, p.middle(chip(1)), func() { same(t, "a row of the sidebar", p.chipInHand().Target, "") })
	p.forward(time.Second)
	p.row7("in the end", threeOfKB7)
	same(t, "the bar", p.seen().Bar, "")
	same(t, "what was written", p.savedPlaces(), []string{})

	from := p.middle(chip(3))
	p.mouse("Moved", from, 0)
	p.mouse("Pressed", from, 1)
	p.mouse("Moved", point{X: from.X + 2, Y: from.Y + 2}, 1)
	same(t, "after two pixels", p.chipInHand(), rowDrag{})
	p.mouse("Released", point{X: from.X + 2, Y: from.Y + 2}, 1)
	p.forward(time.Second)
	p.row7("after a click that trembled", "1 Desktop, 2 Space Trader now, 3 Deep Dive shown, 4 +, 5 +")
}

func TestProfilesMovedWithTheKeyboard(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(chip(2))
	p.press("ArrowRight", withAlt)
	p.row7("after Alt and right", "1 Desktop, 2 Deep Dive, 3 Space Trader now shown, 4 +, 5 +")
	p.focus("after Alt and right", "profile:2")
	p.heardOfPlaces("after Alt and right", "Space Trader, 3 of 5")
	for range 3 {
		p.press("ArrowRight", withAlt)
	}
	p.row7("at the end", "1 Desktop, 2 Deep Dive, 3 +, 4 +, 5 Space Trader now shown")
	p.focus("at the end", "profile:4")
	p.heardOfPlaces("at the end", "Space Trader, 5 of 5")
	for range 6 {
		p.press("ArrowLeft", withAlt)
	}
	p.row7("at the start", "1 Space Trader now shown, 2 Desktop, 3 Deep Dive, 4 +, 5 +")
	p.setFocus(chip(4))
	p.press("ArrowLeft", withAlt)
	p.press("F10", withShift)
	same(t, "the menu of a free place", p.visible(spotMenu), false)
	p.setFocus(chip(3))
	p.press("ArrowRight", 0)
	p.press("ArrowRight", withAlt|withCtrl)
	p.press("ArrowRight", withAlt|withShift)
	p.press("ArrowDown", withAlt)
	p.row7("after other keys", "1 Space Trader now shown, 2 Desktop, 3 Deep Dive, 4 +, 5 +")
	same(t, "what was written", p.savedPlaces(), []string{})
}

func TestMenuOfAProfile(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(chip(3))
	for _, open := range []func(){
		func() { p.press("F10", withShift) }, func() { p.press("ContextMenu", 0) }, func() { p.rightClick(chip(3)) },
	} {
		open()
		p.forward(time.Second)
		same(t, "the menu", p.spotActions(), []string{"Move left", "Move right"})
		var about []string
		p.js(`(function (m, c) {
			return [m.getAttribute("aria-label"), c.getAttribute("aria-haspopup"), c.getAttribute("aria-expanded"), c.getAttribute("aria-keyshortcuts")].concat(Array.from(m.querySelectorAll("button")).map(function (b) {
				return b.querySelector("kbd").textContent + " " + b.getAttribute("aria-keyshortcuts");
			}));
		}(document.querySelector(".bspot-menu"), document.querySelector('[data-key="profile:2"]')))`, &about)
		same(t, "what the menu says", about, []string{"Deep Dive", "menu", "true", "Alt+ArrowLeft Alt+ArrowRight", "Alt+\u2190 Alt+ArrowLeft", "Alt+\u2192 Alt+ArrowRight"})
		p.press("Escape", 0)
		p.focus("after Escape", "profile:2")
	}
	p.press("ContextMenu", 0)
	p.become("away")
	p.press("ArrowDown", 0)
	p.press("Enter", 0)
	p.row7("after Move right", "1 Desktop, 2 Space Trader shown, 3 +, 4 Deep Dive, 5 +")
	p.focus("after Move right", "profile:3")
	p.rightClick(chip(1))
	same(t, "the menu of the first", p.spotActions(), []string{"off Move left", "Move right"})
	p.press("Escape", 0)
	p.setFocus(chip(4))
	p.press("ArrowRight", withAlt)
	p.rightClick(chip(5))
	same(t, "the menu of the last", p.spotActions(), []string{"Move left", "off Move right"})
}

func TestMovesWaitForSave(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(chip(3))
	p.press("ArrowRight", withAlt)
	p.bar("after a move", orderWaits+"Deep Dive to the KB7 again. / Save / Discard")
	p.press("ArrowRight", withAlt)
	p.press("ArrowLeft", withAlt)
	p.press("ArrowLeft", withAlt)
	p.row7("moved back", threeOfKB7)
	p.bar("moved back", "")
	p.press("ArrowLeft", withAlt)
	p.setFocus(chip(1))
	p.press("ArrowRight", withAlt)
	p.row7("after more", "1 Deep Dive, 2 Desktop, 3 Space Trader now shown, 4 +, 5 +")
	clicking(discardButton)(p)
	p.row7("after Discard", threeOfKB7)
	p.bar("after Discard", "")
	p.press("ArrowRight", withAlt)
	p.visitTab("displaypad", "")
	same(t, "the page before the answer", p.seen().Page, "kb7")
	if bar := p.seen().Bar; !strings.HasPrefix(bar, "You have unsaved changes in the order of the profiles on the KB7. Save or discard them to continue. Saving writes the buttons ") {
		t.Errorf("the bar asks %q", bar)
	}
	clicking(discardButton)(p)
	same(t, "the page after the answer", p.seen().Page, "displaypad")
	same(t, "what was written", p.savedPlaces(), []string{})
}

func TestTheBarNamesTheProfilesThatMoved(t *testing.T) {
	p := open(t, screen{setup: longProfiles()})
	p.dragRow(chip(1), p.middle(chip(2)), still)
	p.bar("after two", orderWaits+"Space Trader and Desktop to the KB7 again. / Save / Discard")
	p.dragRow(chip(1), p.middle(chip(3)), still)
	p.bar("after three", orderWaits+"The Elder Scrolls Online, Desktop, and Space Trader to the KB7 again. / Save / Discard")
	clicking(discardButton)(p)

	p = open(t, screen{})
	p.deleteAt(0)
	p.setFocus(chip(3))
	p.press("ArrowRight", withAlt)
	p.bar("with other changes", "You have unsaved changes in Buttons and the order of the profiles on the KB7. Saving writes the buttons and lighting of Deep Dive to the KB7 again. / Undo / Save / Discard")
	version := p.placesVersion()
	p.fromNow()
	clicking(saveButton)(p)
	calls := p.savedPlaces()
	if len(calls) != 4 || !strings.HasPrefix(calls[1], "saveDeviceProfile ") || calls[2] != placesSent(version, sent("profiles/deep-dive.toml", 3))[1] {
		t.Errorf("the calls of one Save: %q", calls)
	}
	p.bar("after the Save", "")

	p = open(t, screen{named: true})
	p.setFocus(chip(3))
	p.press("ArrowRight", withAlt)
	if bar := p.seen().Bar; !strings.Contains(bar, "in the order of the profiles on Keyboard with a touchscreen left. ") || !strings.Contains(bar, " of Deep Dive to Keyboard with a touchscreen left again.") {
		t.Errorf("the bar of a renamed KB7: %q", bar)
	}
}

func TestMovesAreSaved(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("kb7", "lighting")
	version := p.placesVersion()
	p.dragRow(chip(2), p.middle(chip(3)), still)
	p.row7("before Save", "1 Desktop, 2 Deep Dive, 3 Space Trader now shown, 4 +, 5 +")
	p.next("saveProfilePlaces", object{"wait": true})
	clicking(saveButton)(p)
	p.press("ArrowRight", withAlt)
	p.dragRow(chip(1), p.middle(chip(2)), func() { same(t, "a drag during the save", p.chipInHand(), rowDrag{}) })
	p.row7("during the save", "1 Desktop, 2 Deep Dive, 3 Space Trader now shown, 4 +, 5 +")
	p.release("saveProfilePlaces", 1)
	p.forward(time.Second)
	same(t, "the calls", p.savedPlaces(), placesSent(version, sent("profiles/deep-dive.toml", 1)+","+sent("profiles/space-trader.toml", 2)))
	p.row7("after the save", "1 Desktop, 2 Deep Dive, 3 Space Trader now shown, 4 +, 5 +")
	p.bar("after the save", "")
	same(t, "the tab", p.seen().Tab, "lighting")
	asked := p.asked("deviceLight")
	if len(asked) == 0 || !strings.Contains(asked[len(asked)-1], `"profile":2`) {
		t.Errorf("the lighting that shows: %q", asked)
	}
	p.become("away")
	p.row7("while it isn't connected", "1 Desktop, 2 Deep Dive, 3 Space Trader shown, 4 +, 5 +")
	p.setFocus(chip(3))
	p.press("ArrowRight", withAlt)
	p.fromNow()
	version = p.placesVersion()
	clicking(saveButton)(p)
	same(t, "the calls while it isn't connected", p.savedPlaces(), placesSent(version, sent("profiles/space-trader.toml", 3)))
	p.row7("in the end", "1 Desktop, 2 Deep Dive, 3 +, 4 Space Trader shown, 5 +")
}

func TestTheDefaultProfileMoves(t *testing.T) {
	p := open(t, screen{})
	clicking(chip(1))(p)
	version := p.placesVersion()
	p.dragRow(chip(1), p.middle(chip(5)), still)
	clicking(saveButton)(p)
	same(t, "the calls", p.savedPlaces(), placesSent(version, sent("desktop", 4)))
	p.row7("after the save", "1 +, 2 Space Trader now, 3 Deep Dive, 4 +, 5 Desktop shown")
	clicking(chip(1))(p)
	same(t, "the free first place", p.say(".pcard h2"), "Profile 1 isn't in use by Commander")
	p.visitTab("desktop", "")
	p.fromNow()
	clicking(`.gplace button.bsmall:last-child`)(p)
	p.row7("after Edit on its own page", "1 +, 2 Space Trader now, 3 Deep Dive, 4 +, 5 Desktop shown")
	p.visitTab("game:profiles/music.toml", "")
	clicking(`.gplace button.bsmall`, saveButton)(p)
	same(t, "the place of Put on", len(p.asked("saveGameProfile")), 1)
	if call := p.asked("saveGameProfile")[0]; !strings.Contains(call, `"kb7":0`) {
		t.Errorf("Put on gives another place than the first free one: %s", call)
	}
}

func TestMovesThatAreNotSaved(t *testing.T) {
	for name, plan := range byName(map[string]object{
		"refused": {"file": "save.failed", "change": object{"error": "The drive is full."}},
		"broken":  {"error": "saveProfilePlaces: The drive is full."},
	}) {
		t.Run(name, func(t *testing.T) {
			p := open(t, screen{})
			p.visitTab("kb7", "mixer")
			p.setFocus(chip(3))
			p.press("ArrowRight", withAlt)
			p.next("saveProfilePlaces", plan)
			clicking(saveButton)(p)
			same(t, "what it says", strings.Join(p.seen().Errors, " + "), "Could not save. The drive is full.")
			p.row7("after it failed", "1 Desktop, 2 Space Trader now shown, 3 +, 4 Deep Dive, 5 +")
			p.bar("after it failed", orderWaits+"Deep Dive to the KB7 again. / Save / Discard")
			same(t, "the tab", p.seen().Tab, "mixer")
			p.fromNow()
			clicking(saveButton)(p)
			same(t, "the calls of the next Save", len(p.savedPlaces()), 3)
			same(t, "what it says after that", p.seen().Errors, []string{})
			p.bar("after that", "")
		})
	}
	p := open(t, screen{})
	p.setFocus(chip(3))
	p.press("ArrowRight", withAlt)
	p.next("saveProfilePlaces", object{"error": "saveProfilePlaces: The drive is full."})
	clicking(saveButton, discardButton)(p)
	p.row7("after Discard", threeOfKB7)
	same(t, "what it says after Discard", p.seen().Errors, []string{})
}

func TestMovesFromBeforeAnotherChange(t *testing.T) {
	const changed = "The profiles on the KB7 were changed outside Commander since you moved them. Select Save to keep your order, or Discard to load the outside changes."
	outside := func(p *page) {
		p.js(`(function (s) {
			s.games.forEach(function (g) { if (g.kb7 === 2) { g.kb7 = 4; } });
			s.profiles.forEach(function (one) { if (one.number === 2) { one.number = 4; } });
			s.kb7.placesVersion = "outside";
			standIn.setPlaces(s);
		}(standIn.state()))`, nil)
		p.forward(time.Second)
	}
	p := open(t, screen{})
	p.setFocus(chip(2))
	p.press("ArrowLeft", withAlt)
	was := p.placesVersion()
	outside(p)
	p.row7("after a change outside", "1 Space Trader now shown, 2 Desktop, 3 Deep Dive, 4 +, 5 +")
	clicking(saveButton)(p)
	same(t, "what it says", strings.Join(p.seen().Errors, " + "), changed)
	p.fromNow()
	clicking(saveButton)(p)
	calls := p.asked("saveProfilePlaces")
	if len(calls) != 1 || !strings.Contains(calls[0], `"version":"outside"`) || strings.Contains(calls[0], was) {
		t.Errorf("the next Save: %q", calls)
	}
	p.row7("after the next Save", "1 Space Trader now shown, 2 Desktop, 3 Deep Dive, 4 +, 5 +")
	same(t, "what it says after that", p.seen().Errors, []string{})

	p = open(t, screen{})
	p.setFocus(chip(2))
	p.press("ArrowLeft", withAlt)
	outside(p)
	clicking(saveButton, discardButton)(p)
	p.row7("after Discard", "1 Desktop, 2 Space Trader now shown, 3 +, 4 +, 5 Deep Dive")
}

func (p *page) gameChoices() string { p.t.Helper(); return p.options("#place-game", 0) }

func TestAPlaceWithoutAGameProfile(t *testing.T) {
	for name, c := range byName(map[string]struct {
		screen screen
		about  string
	}{
		"connected":     {screen{}, "On the KB7 it's called DEFAULT 04. " + untilThen},
		"not connected": {screen{state: "away"}, untilThen},
		"renamed":       {screen{named: true}, "On Keyboard with a touchscreen left it's called DEFAULT 04. " + untilThen},
	}) {
		t.Run(name, func(t *testing.T) {
			p := open(t, c.screen)
			p.visitTab("kb7", "lighting")
			p.setFocus(chip(4))
			p.press("Enter", 0)
			p.forward(time.Second)
			same(t, "the heading", p.say(".pcard h2"), "Profile 4 isn't in use by Commander")
			same(t, "what it says", p.say(".pcard > p"), c.about)
			same(t, "the choices", p.gameChoices(), "New game profile, Music")
			same(t, "the button", p.say(useIt), "Use profile 4")
			same(t, "the tabs", p.visible(`#main [role="tablist"]`), false)
			same(t, "a panel", p.visible(`#main [role="tabpanel"]`), false)
			p.focus("on the place", "profile:3")
			if row := p.kb7Row(); !strings.HasSuffix(row, "Deep Dive, 4 + shown, 5 +") {
				t.Errorf("the places %q", row)
			}
			clicking(chip(5))(p)
			same(t, "the heading of the next", p.say(".pcard h2"), "Profile 5 isn't in use by Commander")
			clicking(chip(3))(p)
			same(t, "the card on a place in use", p.visible(".pcard"), false)
			same(t, "the tab", p.seen().Tab, "lighting")
			same(t, "what was written", p.savedPlaces(), []string{})
		})
	}
}

func TestAGameProfileOnAChosenPlace(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("kb7", "mixer")
	clicking(chip(5))(p)
	p.next("newProfile", object{"wait": true})
	clicking(useIt)(p)
	same(t, "the button while it is added", p.say(useIt), "Adding")
	p.busy("while it is added", "profile:use")
	p.click(useIt)
	p.dragRow(chip(3), p.middle(chip(4)), func() { same(t, "a drag while it is added", p.chipInHand(), rowDrag{}) })
	p.setFocus(useIt)
	p.release("newProfile", 1)
	p.forward(time.Second)
	same(t, "the calls", p.asked("newProfile"), []string{`newProfile {"place":4}`})
	p.row7("after it", "1 Desktop, 2 Space Trader now, 3 Deep Dive, 4 +, 5 Profile 5 shown")
	p.focus("after it", "profile:4")
	same(t, "the tab", p.seen().Tab, "mixer")

	clicking(chip(4))(p)
	p.js(`document.querySelector("#place-game").value = "profiles/music.toml"`, nil)
	p.become("away")
	same(t, "the choice after a redraw", p.value("#place-game"), "profiles/music.toml")
	p.fromNow()
	clicking(useIt)(p)
	calls := p.asked("newProfile", "saveGameProfile")
	if len(calls) != 1 || !strings.HasPrefix(calls[0], `saveGameProfile {"id":"profiles/music.toml","version":"g`) || !strings.Contains(calls[0], `"name":"Music","shortName":"","program":"`) || !strings.HasSuffix(calls[0], `,"kb7":3}`) {
		t.Errorf("the calls for one that was there: %q", calls)
	}
	p.row7("after one that was there", "1 Desktop, 2 Space Trader, 3 Deep Dive, 4 Music shown, 5 Profile 5")
	same(t, "the count", strings.Contains(p.say("#main .lead"), "5 of 5 profiles in use"), true)
}

func TestAChosenPlaceThatFails(t *testing.T) {
	p := open(t, screen{})
	clicking(chip(4))(p)
	p.next("newProfile", object{"error": "newProfile: the drive is full"})
	p.setFocus(useIt)
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "a new one", p.say(".pcard .error"), "Could not add a profile. The drive is full.")
	p.focus("after it failed", "profile:use")
	p.next("saveGameProfile", object{"file": "save.failed", "change": object{"error": "Deep Dive uses this profile; choose another profile there first."}})
	p.js(`document.querySelector("#place-game").value = "profiles/music.toml"`, nil)
	clicking(useIt)(p)
	same(t, "one that was there", p.say(".pcard .error"), "Could not save. Deep Dive uses this profile; choose another profile there first.")
	clicking(chip(5))(p)
	same(t, "on another place", p.visible(".pcard .error"), false)
}

func TestAFreePlaceWithUnsavedChanges(t *testing.T) {
	p := open(t, screen{})
	p.deleteAt(0)
	clicking(chip(4))(p)
	p.bar("before the answer", "You have unsaved changes in Buttons. Save or discard them to continue. / Save / Discard / Keep editing")
	same(t, "the card before the answer", p.visible(".pcard"), false)
	clicking(discardButton)(p)
	same(t, "the card after the answer", p.say(".pcard h2"), "Profile 4 isn't in use by Commander")
	clicking(chip(2))(p)
	p.setFocus(chip(3))
	p.press("ArrowRight", withAlt)
	clicking(chip(4))(p)
	if !strings.Contains(p.seen().Bar, "Save or discard them to continue.") {
		t.Errorf("the bar %q", p.seen().Bar)
	}
	clicking(discardButton)(p)
	p.row7("the profile chosen after Discard", "1 Desktop, 2 Space Trader now, 3 Deep Dive shown, 4 +, 5 +")
}

func TestFivePlacesInUse(t *testing.T) {
	p := open(t, screen{setup: longProfiles()})
	p.row7("in use", "1 Desktop, 2 Space Trader now shown, 3 The Elder Scrolls Online, 4 Microsoft Flight Simulator 2024, 5 Euro Truck Simulator 2")
	version := p.placesVersion()
	p.dragRow(chip(5), p.middle(chip(1)), still)
	clicking(saveButton)(p)
	same(t, "the calls", p.savedPlaces(), placesSent(version, sent("profiles/p3.toml", 0)+","+sent("desktop", 4)))
}

func TestAButtonOnAFreePlace(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(chip(3))
	p.press("ArrowRight", withAlt)
	p.dragAndDrop(at(0), chip(3), func() {
		var takes int
		p.js(`document.querySelectorAll(".places .chip.drop").length`, &takes)
		same(t, "a free place takes it", takes, 0)
	})
	same(t, "the calls", p.asked("placeButton"), []string{})
	p.dragWith(withCtrl, at(0), chip(4), still)
	p.forward(time.Second)
	calls := p.asked("placeButton")
	if len(calls) != 1 || !strings.Contains(calls[0], `"to":{"device":"kb7","profile":2`) {
		t.Errorf("a button on a profile that moved: %q", calls)
	}
}

func TestPlacesForAScreenReader(t *testing.T) {
	p := open(t, screen{})
	var tree struct {
		Nodes []struct {
			Role, Name struct{ Value string }
		}
	}
	p.do("Accessibility.enable", object{})
	if err := p.pipe.call(p.session, "Accessibility.getFullAXTree", object{}, &tree); err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, n := range tree.Nodes {
		if n.Role.Value == "group" && strings.HasPrefix(n.Name.Value, "Profiles on ") || n.Role.Value == "button" && strings.HasPrefix(n.Name.Value, "PROFILE") {
			said = append(said, n.Role.Value+": "+n.Name.Value)
		}
	}
	same(t, "what a screen reader hears", said, []string{
		"group: Profiles on the KB7", "button: PROFILE 1, DESKTOP", "button: PROFILE 2, SPACE TRADER , ACTIVE ON THE KB7", "button: PROFILE 3, DEEP DIVE",
		"button: PROFILE 4, NOT IN USE", "button: PROFILE 5, NOT IN USE",
	})
}

func TestAMoveWhileAFreePlaceShows(t *testing.T) {
	p := open(t, screen{})
	clicking(chip(4))(p)
	p.dragRow(chip(1), p.middle(chip(5)), still)
	p.row7("beside it", "1 +, 2 Space Trader now, 3 Deep Dive, 4 + shown, 5 Desktop")
	same(t, "the card", p.say(".pcard h2"), "Profile 4 isn't in use by Commander")
	p.dragRow(chip(3), p.middle(chip(4)), still)
	p.row7("onto it", "1 +, 2 Space Trader now, 3 +, 4 Deep Dive shown, 5 Desktop")
	same(t, "the card once a profile is there", p.visible(".pcard"), false)
	clicking(discardButton)(p)
	p.row7("after Discard", "1 Desktop, 2 Space Trader now, 3 Deep Dive shown, 4 +, 5 +")
}

func TestAPlaceTakenMeanwhile(t *testing.T) {
	p := open(t, screen{})
	clicking(chip(4))(p)
	p.js("chrome.webview.postMessage(JSON.stringify({ id: 99999, call: \"newProfile\", args: {} })), 0", nil)
	p.forward(time.Second)
	p.row7("after another one took it", "1 Desktop, 2 Space Trader now, 3 Deep Dive, 4 Profile 4 shown, 5 +")
	same(t, "the card", p.visible(".pcard"), false)
}

func TestAPlaceWithoutItsFile(t *testing.T) {
	setup := object{"state": object{"games": []object{
		{"id": "profiles/space-trader.toml", "name": "Space Trader", "program": "SpaceTrader.exe", "kb7": 1, "file": "s"},
		{"id": "profiles/bare.toml", "name": "Bare", "program": "", "kb7": 2, "file": "b"},
	}, "profiles": []object{
		{"number": 0, "name": "Desktop", "file": "d", "buttons": 1, "lit": true}, {"number": 1, "name": "Space Trader", "file": "s", "buttons": 1, "lit": true},
	}}}
	p := open(t, screen{setup: setup})
	p.row7("at first", "1 Desktop, 2 Space Trader now shown, 3 Bare, 4 +, 5 +")
	clicking(chip(3))(p)
	same(t, "the calls after selecting it", p.asked("newProfile", "saveGameProfile"), []string{})
	same(t, "the heading", p.say(".pcard h2"), "Profile 3 isn't in use by Commander")
	same(t, "what it says", p.say(".pcard > p"), "On the KB7 it's called Deep Dive. "+untilThen)
	same(t, "the choices", p.gameChoices(), "Bare")
	same(t, "the button", p.say(useIt), "Use profile 3")
	p.layout(t, t.Name()+" card")
	p.next("newProfile", object{"error": "newProfile: the drive is full"})
	clicking(useIt)(p)
	same(t, "after it failed", p.say(".pcard .error"), "Could not save. The drive is full.")
	clicking(chip(1), chip(3))(p)
	p.fromNow()
	p.next("newProfile", object{"wait": true})
	clicking(useIt)(p)
	same(t, "the calls", p.asked("newProfile", "saveGameProfile"), []string{`newProfile {"place":2}`})
}

func TestTheSidebarsOrderMovesNoPlaces(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(deepRow)
	p.press("ArrowUp", withAlt)
	p.row7("after the sidebar changed", threeOfKB7)
	p.forward(time.Second)
	p.become("away")
	p.row7("after a redraw", "1 Desktop, 2 Space Trader shown, 3 Deep Dive, 4 +, 5 +")
	same(t, "the calls", p.asked("saveProfilePlaces", "saveGameProfile"), []string{})
	clicking(at(0))(p)
	p.press("F10", withShift)
	p.forward(time.Second)
	p.click(".bspot-menu button:nth-child(3)")
	p.forward(time.Second)
	same(t, "the profiles of Copy to...", p.options("dialog[open] select", 1), "Desktop, Space Trader, Deep Dive")
}

func TestLayoutOfThePlaces(t *testing.T) {
	cases := map[string]screen{}
	for _, theme := range themes {
		for name, s := range map[string]screen{
			"usual": {width: 1440, height: 900}, "small": {width: 900, height: 700}, "small, wide sidebar": {width: 900, height: 700, setup: object{"settings": object{"sideWidth": 480}}},
			"long names": {width: 1440, height: 900, named: true, setup: longProfiles()}, "small, long names": {width: 900, height: 700, named: true, setup: longProfiles()},
		} {
			s.theme = theme
			cases[theme+" "+name] = s
		}
	}
	each(t, cases, func(t *testing.T, s screen) {
		p := open(t, s)
		p.visitTab("kb7", "buttons")
		p.layout(t, t.Name()+" places")
		p.dragRow(chip(3), p.middle(chip(4)), func() {
			p.js(`document.querySelector(".nav-carry").style.visibility = "hidden"`, nil)
			p.layout(t, t.Name()+" dragged")
			p.js(`document.querySelector(".nav-carry").style.visibility = ""`, nil)
		})
		p.layout(t, t.Name()+" moved")
		p.next("saveProfilePlaces", object{"file": "save.changed"})
		clicking(saveButton)(p)
		p.layout(t, t.Name()+" changed meanwhile")
		clicking(discardButton)(p)
		p.rightClick(chip(3))
		p.forward(time.Second)
		p.layout(t, t.Name()+" menu")
		p.press("Escape", 0)
		if s.setup == nil || s.setup["state"] == nil {
			clicking(chip(4))(p)
			card, row := p.side(".pcard"), p.side(".pcard .row")
			head := p.side(".pcard h2")
			if over, under := head.Top-card.Top, card.Bottom-row.Bottom; under > over+4 || under < over-8 {
				t.Errorf("the card has %.1f px above its text and %.1f under its button", over, under)
			}
			p.layout(t, t.Name()+" free")
			p.next("newProfile", object{"error": "newProfile: the drive is full"})
			clicking(useIt)(p)
			p.become("away")
			p.layout(t, t.Name()+" free, not added, not connected")
		}
	})
}

func TestPlacesInAContrastTheme(t *testing.T) {
	p := open(t, screen{})
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	edge := func(selector string) string {
		t.Helper()
		var out string
		p.js(`(function (n) { return getComputedStyle(n).getPropertyValue("--edge").trim(); }(document.querySelector(`+text(t, selector)+`)))`, &out)
		return out
	}
	plain := edge(chip(4))
	var dots []bool
	p.js(`Array.from(document.querySelectorAll(".places .chip")).map(function (c) { var s = getComputedStyle(c); return s.backgroundImage.indexOf("radial-gradient(circle at 19px 50%, " + s.color) === 0; })`, &dots)
	same(t, "the dot of the active profile", dots, []bool{false, true, false, false, false})
	p.dragRow(chip(3), p.middle(chip(4)), func() {
		var gaps []float64
		p.js(`[document.querySelector(".places .dragging"), document.querySelector(".nav-carry")].map(function (c) { return c.querySelector(".name").getBoundingClientRect().left - c.querySelector(".place").getBoundingClientRect().right; })`, &gaps)
		if gaps[0] < 8 || gaps[0] != gaps[1] {
			t.Errorf("between number and name: %.1f px in the row, %.1f in the copy", gaps[0], gaps[1])
		}
		if now := edge(".places .chip.drop"); now == plain || now == "" {
			t.Errorf("the edge of the target is %q, of another place %q", now, plain)
		}
		p.layout(t, t.Name()+" dragged")
	})
	p.layout(t, t.Name()+" moved")
}
