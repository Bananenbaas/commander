// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestDragInTheGrid, TestCtrlDragInTheGrid, TestDragOntoAProfile, TestDragOntoAFullProfile, TestStateWhileAButtonIsDragged,
		TestDeleteWaits, TestDeleteByKeyboard, TestSaveOfWaitingChanges, TestLinesAfterASave, TestSaveOfWaitingChangesFails, TestProblemsAfterASave,
		TestChangedOutsideAtAnotherPlace, TestChangedOutsideAtTheSamePlace, TestSaveMeetsAnOutsideChange, TestOlderReadAfterASaveOfButtons, TestChangeDuringASaveOfButtons,
		TestProfileDeletedWithChangesWaiting, TestProfileDeletedThatWaitsOnAnotherDevice, TestDraggedWhileItIsPlaced, TestAnswerWhileAButtonIsPlaced,
		TestPlacedInAProfileThatDoesNotLoad, TestPlacedOnAnotherDevice, TestDraftOfWaitingChanges, TestPlaceOfTheDeleteButton, TestLayoutOfWaitingChanges,
		TestProblemsMoveWithTheirButtons, TestFocusAboveTheSaveBar,
	)
}

const (
	deleteButton = `[data-key="button:delete"]`
	dragHint     = "Drag a button to another place, or onto a game profile to move it there. Hold Ctrl to copy."
	kb7Waits     = "You have unsaved changes in Buttons. / Save / Discard"
	padWaits     = "You have unsaved changes in DisplayPad. / Save / Discard"
	firstPage    = "Lights Horn Map Radio Camera Reset Chat - - - - -"
	otherButtons = "1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 2:0 Notes, 2:1 Record"
	outsideLine  = "This profile was changed outside Commander since you opened it. Save to replace that change, or Discard to load it."

	keepStores = `(function () {
		var real;
		window.testStores = {};
		Object.defineProperty(window, "CommanderButtonStore", {
			get: function () { return real; },
			set: function (made) {
				real = { create: function (api) { return (window.testStores[api.device.id] = made.create(api)); } };
			}
		});
	}());`
)

func at(position int) string { return keyed(fmt.Sprint("place:", position)) }

func (p *page) titlesShown() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(".bplace")).filter(testPage.shows).map(function (n) {
		return n.classList.contains("empty") ? "-" : n.getAttribute("aria-label").replace(/^[^:]*: /, "");
	})`, &out)
	return strings.Join(out, " ")
}

func (p *page) chosen() string {
	p.t.Helper()
	return p.label(".bplace[aria-pressed=true]")
}

func (p *page) placesWith(selector string) string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(`+text(p.t, selector)+`)).filter(testPage.shows).map(function (n) { return n.closest(".bplace").dataset.key; })`, &out)
	return strings.Join(out, " ")
}

func (p *page) landed() string { return p.placesWith(".bplace.landed") }

func (p *page) flagged() string { return p.placesWith(".bflag") }

func (p *page) saves() []string {
	p.t.Helper()
	type side struct {
		Device  string
		Profile any
		Version string
		Buttons []struct {
			Page, Position int
			Title          string
		}
	}
	var out []string
	for _, c := range p.asked("saveDeviceProfile", "saveDeviceProfiles") {
		_, args, _ := strings.Cut(c, " ")
		var sent struct {
			side
			Sides []side
		}
		if err := json.Unmarshal([]byte(args), &sent); err != nil {
			p.t.Fatal(err)
		}
		if sent.Sides == nil {
			sent.Sides = []side{sent.side}
		}
		var sides []string
		for _, s := range sent.Sides {
			var buttons []string
			for _, b := range s.Buttons {
				buttons = append(buttons, fmt.Sprintf("%d:%d %s", b.Page, b.Position, b.Title))
			}
			sides = append(sides, fmt.Sprintf("%s %v %s: %s", s.Device, s.Profile, s.Version, strings.Join(buttons, ", ")))
		}
		out = append(out, strings.Join(sides, " and "))
	}
	return out
}

func (p *page) put(mode string, position int, device string, profile any) {
	p.t.Helper()
	p.js(fmt.Sprintf(`void testStores.kb7.place(%s, { page: 1, position: %d }, %s, %s, null)`, text(p.t, mode), position, text(p.t, device), text(p.t, profile)), nil)
	p.forward(time.Second)
}

func (p *page) deleteAt(position int) {
	p.t.Helper()
	clicking(at(position), deleteButton)(p)
}

func still() {}

func TestDragInTheGrid(t *testing.T) {
	each(t, map[string]struct {
		page, tab, chosen   string
		from, to            int
		after, still, waits string
	}{
		"the chosen button onto another": {"kb7", "buttons", "place:0", 0, 1, "Horn Lights Map Radio Camera Reset Chat - - - - -", "Row 1, place 2: Lights", kb7Waits},
		"onto the chosen button":         {"kb7", "buttons", "place:1", 0, 1, "Horn Lights Map Radio Camera Reset Chat - - - - -", "Row 1, place 1: Horn", kb7Waits},
		"another button is chosen":       {"kb7", "buttons", "place:4", 0, 1, "Horn Lights Map Radio Camera Reset Chat - - - - -", "Row 2, place 2: Camera", kb7Waits},
		"onto an empty place":            {"kb7", "buttons", "place:0", 0, 8, "- Horn Map Radio Camera Reset Chat - Lights - - -", "Row 3, place 3: Lights", kb7Waits},
		"on the DisplayPad":              {"displaypad", "displaypad:buttons", "place:0", 0, 1, "Shields Power Engines Fuel Chat - Map - - - - Desktop", "Row 1, place 2: Power", padWaits},
	}, func(t *testing.T, c struct {
		page, tab, chosen   string
		from, to            int
		after, still, waits string
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		clicking(keyed(c.chosen))(p)
		p.fromNow()
		p.dragAndDrop(at(c.from), at(c.to), still)
		same(t, "the buttons", p.titlesShown(), c.after)
		same(t, "the chosen button", p.chosen(), c.still)
		same(t, "the place that is marked", p.landed(), fmt.Sprint("place:", c.to))
		p.forward(ms(300))
		same(t, "the place that is marked after 1.2 s", p.landed(), "")
		p.bar("after the drag", c.waits)
		same(t, "the calls that save", p.savesAsked(), "")
		p.dragAndDrop(at(c.to), at(c.from), still)
		p.bar("after dragging it back", "")
	})
}

func TestCtrlDragInTheGrid(t *testing.T) {
	p := open(t, screen{})
	p.dragWith(withCtrl, at(0), at(1), still)
	same(t, "the buttons after a drop on a taken place", p.titlesShown(), firstPage)
	same(t, "the place that is marked after that", p.landed(), "")
	p.bar("after that", "")
	p.dragWith(withCtrl, at(0), at(8), still)
	same(t, "the buttons after a drop on an empty place", p.titlesShown(), "Lights Horn Map Radio Camera Reset Chat - Lights - - -")
	same(t, "the chosen button", p.chosen(), "Row 1, place 1: Lights")
	same(t, "the place that is marked", p.landed(), "place:8")
	p.bar("after the copy", kb7Waits)
	clicking(at(8))(p)
	same(t, "what the copy does", p.lines(secondCard), []string{"Press keys: L", onPress})
	p.deleteAt(0)
	same(t, "the buttons after the first one is deleted", p.titlesShown(), "- Horn Map Radio Camera Reset Chat - Lights - - -")
}

func TestDragOntoAProfile(t *testing.T) {
	each(t, map[string]struct {
		keys       int
		mode, sent string
	}{
		"move": {0, `"mode":"move"`, "kb7 0 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:7 Lights, 2:0 Notes, 2:1 Record and kb7 1 b1: 1:1 Horn, " + otherButtons},
		"copy": {withCtrl, `"mode":"copy"`, "kb7 0 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:7 Lights, 2:0 Notes, 2:1 Record"},
	}, func(t *testing.T, c struct {
		keys       int
		mode, sent string
	}) {
		p := open(t, screen{})
		p.fromNow()
		p.dragWith(c.keys, at(0), keyed("profile:1"), still)
		same(t, "the calls after a drop on the profile itself", len(p.asked("placeButton")), 0)
		p.dragWith(c.keys, at(0), keyed("profile:0"), func() {
			var takes bool
			p.js(`document.querySelector('[data-key="profile:0"]').classList.contains("drop")`, &takes)
			same(t, "the profile shows that it takes the button", takes, true)
		})
		asked := p.asked("placeButton")
		if len(asked) != 1 || !strings.Contains(asked[0], c.mode) || !strings.Contains(asked[0], `"to":{"device":"kb7","profile":0}`) {
			t.Fatalf("the calls are %q", asked)
		}
		same(t, "the profile shown", p.label(".bplaces")+" "+p.seen().Focus, "Buttons on page 1 ")
		var pressed string
		p.js(`document.querySelector('#main .chips [aria-pressed="true"]').dataset.key`, &pressed)
		same(t, "the profile", pressed, "profile:0")
		same(t, "the chosen button", p.chosen(), "Row 3, place 2: Lights")
		same(t, "the place that is marked", p.landed(), "place:7")
		p.bar("after the drag", kb7Waits)
		clicking(saveButton)(p)
		same(t, "the saves", p.saves(), []string{c.sent})
		p.bar("after the save", "")
	})
}

func TestDragOntoAFullProfile(t *testing.T) {
	const full = "Could not move the button. All places of that game profile are taken."
	p := open(t, screen{})
	p.next("placeButton", object{"change": object{"ok": false, "error": full}})
	p.dragAndDrop(at(0), keyed("profile:0"), still)
	same(t, "the errors", p.seen().Errors, []string{full})
	same(t, "the buttons", p.titlesShown(), firstPage)
	p.bar("after the drag", "")
	p.next("placeButton", object{"error": "placeButton: something broke"})
	p.dragAndDrop(at(0), keyed("profile:0"), still)
	same(t, "the errors of a call that fails", p.seen().Errors, []string{"Could not read this profile. Something broke."})
	p.deleteAt(0)
	same(t, "the errors after the next change", p.seen().Errors, []string{})
}

func TestStateWhileAButtonIsDragged(t *testing.T) {
	each(t, map[string]struct{ page, tab, to, bar string }{
		"to an empty place": {"kb7", "buttons", "place:8", kb7Waits},
		"onto a profile":    {"kb7", "buttons", "profile:0", kb7Waits},
		"on the DisplayPad": {"displaypad", "displaypad:buttons", "place:1", padWaits},
	}, func(t *testing.T, c struct{ page, tab, to, bar string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		p.dragAndDrop(at(0), keyed(c.to), func() {
			p.become("owed")
			p.wake()
			var same bool
			if p.js(`!!document.querySelector(".bplace.dragging")`, &same); !same {
				t.Error("the button is no longer dragged")
			}
		})
		p.bar("after the drag", c.bar)
		var dragged bool
		if p.js(`!!document.querySelector(".dragging, .drop")`, &dragged); dragged {
			t.Error("a mark of the drag stays")
		}
	})
}

func TestDeleteWaits(t *testing.T) {
	p := open(t, screen{})
	p.fromNow()
	p.deleteAt(1)
	same(t, "the buttons", p.titlesShown(), "Lights - Map Radio Camera Reset Chat - - - - -")
	same(t, "the chosen place", p.chosen(), "Row 1, place 2: empty")
	same(t, "what it shows", p.say(firstCard), "What this button shows / Nothing / Change")
	same(t, "the calls", p.asked(append(everySave, "placeButton")...), []string{})
	p.bar("after Delete", kb7Waits)
	var offered bool
	if p.js(`testPage.shows(document.querySelector('[data-key="button:delete"]'))`, &offered); offered {
		t.Error("an empty place offers Delete")
	}
	clicking(saveDiscard)(p)
	same(t, "the buttons after Discard", p.titlesShown(), firstPage)
	p.bar("after Discard", "")
	same(t, "the calls that save", p.savesAsked(), "")
}

func TestDeleteByKeyboard(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(at(0))
	p.press("ArrowRight", 0)
	for _, key := range []string{"bpage:1", "button:copy", "button:move", "button:delete"} {
		p.press("Tab", 0)
		p.focus("after Tab", key)
	}
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the buttons", p.titlesShown(), "Lights - Map Radio Camera Reset Chat - - - - -")
	p.focus("after Enter", "place:1")
}

func TestSaveOfWaitingChanges(t *testing.T) {
	each(t, map[string]struct{ page, tab, calls, sent string }{
		"KB7":        {"kb7", "buttons", "saveBegin saveDeviceProfile saveEnd", "kb7 1 b1: 1:0 Lights, " + otherButtons},
		"DisplayPad": {"displaypad", "displaypad:buttons", "saveBegin saveDeviceProfile saveEnd", ""},
	}, func(t *testing.T, c struct{ page, tab, calls, sent string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		p.fromNow()
		p.deleteAt(1)
		clicking(saveButton)(p)
		same(t, "the calls", p.savesAsked(), c.calls)
		if got := p.saves(); c.sent != "" && got[0] != c.sent {
			t.Errorf("the save has %q, want %q", got[0], c.sent)
		}
		p.bar("after the save", "")
		same(t, "the second place", p.label(at(1)), "Row 1, place 2: empty")
		p.wake()
		same(t, "the second place once it is read again", p.label(at(1)), "Row 1, place 2: empty")
		p.bar("once it is read again", "")
	})
}

func TestLinesAfterASave(t *testing.T) {
	const kept = "Commander doesn't keep comments, so it copied your original file to desktop.toml.bak first."
	backup := object{"change": object{"backups": []string{"desktop.toml.bak"}}}
	p := open(t, screen{})
	same(t, "the lines at first", p.say(".bnote"), dragHint)
	p.next("saveDeviceProfile", backup)
	p.deleteAt(1)
	clicking(saveButton)(p)
	same(t, "the lines after a save", p.say(".bnote"), "Saved. / Saving to the KB7 / "+kept+" / "+dragHint)
	p.wake()
	same(t, "the lines once it is read again", p.say(".bnote"), "Saved. / Saving to the KB7 / "+kept+" / "+dragHint)
	p.deleteAt(0)
	same(t, "the lines after the next change", p.say(".bnote"), dragHint)
	p.next("saveDeviceProfile", object{"change": object{"change": "reload", "migrated": true}})
	clicking(saveButton)(p)
	same(t, "the lines after a save of steps", p.say(".bnote"),
		"Saved. / Commander uses the new steps now. / Programs that switch profiles are now game profiles in the sidebar. / "+dragHint)

	p.visitTab("displaypad", "displaypad:buttons")
	p.next("saveDeviceProfile", backup)
	p.deleteAt(1)
	clicking(saveButton)(p)
	same(t, "the lines after a save to the DisplayPad", p.say(".bnote"), kept+" / "+dragHint)
}

func TestSaveOfWaitingChangesFails(t *testing.T) {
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
		p := open(t, screen{width: 900, height: 600})
		p.deleteAt(1)
		p.next("saveDeviceProfile", c.plan)
		clicking(saveButton)(p)
		same(t, "the errors", p.seen().Errors, []string{c.says})
		p.bar("after the failed save", kb7Waits)
		same(t, "the buttons", p.titlesShown(), "Lights - Map Radio Camera Reset Chat - - - - -")
		if line, bar := p.side(".bnote .error"), p.side(".savebar"); line.Bottom > bar.Top {
			t.Errorf("the error ends at %.0f, behind the bar at %.0f", line.Bottom, bar.Top)
		}
		clicking(saveButton)(p)
		same(t, "the errors after the next save", p.seen().Errors, []string{})
		p.bar("after the next save", "")
	})
}

func TestProblemsAfterASave(t *testing.T) {
	const needs, noKeys, noIcon = "Could not save. A button needs a fix.", "Pick the keys for this step.", "The symbol is gone."
	problems := object{"file": "save.failed", "change": object{"errors": []object{
		{"page": 2, "position": 1, "field": "action", "step": 0, "message": noKeys},
		{"page": 1, "position": 2, "field": "symbol", "step": -1, "message": noIcon},
	}}}
	p := open(t, screen{})
	p.deleteAt(0)
	p.next("saveDeviceProfile", problems)
	clicking(saveButton)(p)
	same(t, "the page", p.label(".bplaces"), "Buttons on page 2")
	same(t, "the chosen button", p.chosen(), "Row 1, place 2: Record. "+noKeys)
	same(t, "the mark in the grid", p.flagged(), "place:1")
	same(t, "the second card", strings.HasSuffix(p.say(secondCard), noKeys+" / Change"), true)
	same(t, "the errors", p.seen().Errors, []string{noKeys, needs})
	clicking(keyed("bpage:1"), at(2))(p)
	same(t, "the mark on page 1", p.flagged(), "place:2")
	same(t, "the first card", strings.HasSuffix(p.say(firstCard), noIcon+" / Change"), true)
	p.deleteAt(2)
	clicking(keyed("bpage:2"))(p)
	same(t, "the other mark after one button is deleted", p.flagged(), "place:1")
	clicking(saveDiscard)(p)
	same(t, "the mark after Discard", p.flagged(), "")
	same(t, "the errors after Discard", p.seen().Errors, []string{})
}

func outside(position int, title string) object {
	var buttons []object
	for i, name := range []string{"Lights", "Horn", "Map"} {
		if i == position {
			name = title
		}
		buttons = append(buttons, aButton(i, name, nil))
	}
	return aProfile("b2", buttons...)
}

func threeButtons(t *testing.T) *page {
	t.Helper()
	first := outside(-1, "")
	first["change"].(object)["version"] = "b1"
	return open(t, screen{width: 900, height: 600, plans: map[string]object{"deviceProfile": first}})
}

func TestChangedOutsideAtAnotherPlace(t *testing.T) {
	p := threeButtons(t)
	p.deleteAt(1)
	p.next("deviceProfile", outside(2, "Chart"))
	p.wake()
	same(t, "the buttons", p.titlesShown(), "Lights - Chart - - - - - - - - -")
	same(t, "the lines", p.say(".bnote"), dragHint)
	p.bar("after the outside change", kb7Waits)
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the saves", p.saves(), []string{"kb7 1 b2: 1:0 Lights, 1:2 Chart"})
}

func TestChangedOutsideAtTheSamePlace(t *testing.T) {
	each(t, map[string]struct{ answer, after, sent string }{
		"Save":    {saveButton, "Lights - Map - - - - - - - - -", "kb7 1 b2: 1:0 Lights, 1:2 Map"},
		"Discard": {saveDiscard, "Lights Siren Map - - - - - - - - -", ""},
	}, func(t *testing.T, c struct{ answer, after, sent string }) {
		p := threeButtons(t)
		p.deleteAt(1)
		p.next("deviceProfile", outside(1, "Siren"))
		p.wake()
		same(t, "the buttons", p.titlesShown(), "Lights - Map - - - - - - - - -")
		same(t, "the lines", p.say(".bnote"), outsideLine+" / "+dragHint)
		p.clearOfTheBar("the line about the outside change", ".bnote .warm")
		p.fromNow()
		clicking(c.answer)(p)
		same(t, "the buttons after the answer", p.titlesShown(), c.after)
		same(t, "the saves", strings.Join(p.saves(), ""), c.sent)
		p.bar("after the answer", "")
		if said := p.say(".bnote"); strings.Contains(said, "outside Commander") {
			t.Errorf("the lines after the answer: %s", said)
		}
	})
}

func TestSaveMeetsAnOutsideChange(t *testing.T) {
	each(t, map[string]struct {
		change      object
		saves, next []string
		said        string
	}{
		"at another place": {
			outside(2, "Chart"),
			[]string{"kb7 1 b1: 1:0 Lights, 1:2 Map", "kb7 1 b2: 1:0 Lights, 1:2 Chart"}, nil, "",
		},
		"at the same place": {
			outside(1, "Siren"),
			[]string{"kb7 1 b1: 1:0 Lights, 1:2 Map"}, []string{"kb7 1 b2: 1:0 Lights, 1:2 Map"}, outsideLine,
		},
		"and it can't be read": {
			object{"error": "deviceProfile: something broke"},
			[]string{"kb7 1 b1: 1:0 Lights, 1:2 Map"}, []string{"kb7 1 b1: 1:0 Lights, 1:2 Map"}, outsideLine,
		},
	}, func(t *testing.T, c struct {
		change      object
		saves, next []string
		said        string
	}) {
		p := threeButtons(t)
		p.deleteAt(1)
		p.next("saveDeviceProfile", object{"file": "save.changed"})
		p.next("deviceProfile", c.change)
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves", p.saves(), c.saves)
		if c.said == "" {
			p.bar("after the save", "")
			return
		}
		p.bar("after the save", kb7Waits)
		if said := p.say(".bnote"); !strings.HasPrefix(said, c.said) {
			t.Errorf("the lines are %q", said)
		}
		if line, bar := p.side(".bnote .warm"), p.side(".savebar"); line.Bottom > bar.Top {
			t.Errorf("the line ends at %.0f, behind the bar at %.0f", line.Bottom, bar.Top)
		}
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the next saves", p.saves(), c.next)
		p.bar("after the next save", "")
	})
}

func TestOlderReadAfterASaveOfButtons(t *testing.T) {
	p := threeButtons(t)
	p.deleteAt(1)
	older := outside(-1, "")
	older["wait"] = true
	p.next("deviceProfile", older)
	p.wake()
	clicking(saveButton)(p)
	p.bar("after the save", "")
	p.deleteAt(0)
	p.release("deviceProfile", 1)
	p.forward(time.Second)
	same(t, "the buttons", p.titlesShown(), "- - Map - - - - - - - - -")
	same(t, "the lines", p.say(".bnote"), dragHint)
}

func TestChangeDuringASaveOfButtons(t *testing.T) {
	p := threeButtons(t)
	p.deleteAt(1)
	p.next("saveDeviceProfile", object{"wait": true})
	clicking(saveButton)(p)
	p.deleteAt(0)
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
	same(t, "the buttons", p.titlesShown(), "- - Map - - - - - - - - -")
	same(t, "the lines", p.say(".bnote"), dragHint)
	p.bar("after the save", kb7Waits)
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the next save", p.saves(), []string{"kb7 1 s1: 1:2 Map"})
	p.bar("after the next save", "")
}

func (p *page) madeProfile() {
	p.t.Helper()
	clicking(keyed("profile:new"), keyed("tab:buttons"))(p)
	same(p.t, "the new profile", p.say(`#main .chip[aria-pressed="true"] .name`), "Profile 4")
}

func TestProfileDeletedWithChangesWaiting(t *testing.T) {
	p := open(t, screen{})
	p.madeProfile()
	clicking(keyed("profile:1"))(p)
	p.deleteAt(1)
	p.dragAndDrop(at(0), keyed("profile:3"), still)
	same(t, "the profile after the drag", p.say(`#main .chip[aria-pressed="true"] .name`), "Profile 4")
	clicking(keyed("tab:profile"), ".pacts .danger")(p)
	p.fromNow()
	clicking(dialogGo)(p)
	if got := p.asked("deleteProfile"); len(got) != 1 || !strings.Contains(got[0], `"profile":3`) {
		t.Fatalf("the deletes are %q", got)
	}
	p.bar("after the delete", kb7Waits)
	clicking(saveButton)(p)
	same(t, "the saves", p.saves(), []string{"kb7 1 b1: " + otherButtons})
	p.bar("after the save", "")
}

func TestProfileDeletedThatWaitsOnAnotherDevice(t *testing.T) {
	p := open(t, screen{before: keepStores})
	p.madeProfile()
	p.put("copy", 0, "displaypad", "profiles/profile-4.toml")
	p.put("copy", 0, "displaypad", "desktop")
	clicking(keyed("tab:profile"), ".pacts .danger", dialogGo)(p)
	p.bar("after the delete", kb7Waits)
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.saves()
	if len(saves) != 1 || !strings.HasPrefix(saves[0], "displaypad desktop ") || strings.Contains(saves[0], " and ") {
		t.Errorf("the saves after the delete are %q", saves)
	}
}

func TestDraggedWhileItIsPlaced(t *testing.T) {
	p := open(t, screen{before: keepStores})
	p.next("placeButton", object{"wait": true})
	p.put("move", 0, "displaypad", "desktop")
	p.dragAndDrop(at(0), at(1), still)
	p.release("placeButton", 1)
	p.forward(time.Second)
	same(t, "the buttons after it moved away", p.titlesShown(), "Horn - Map Radio Camera Reset Chat - - - - -")
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.saves()
	if len(saves) != 1 || strings.Count(saves[0], "Lights") != 1 || !strings.HasPrefix(saves[0], "kb7 1 b1: 1:0 Horn, "+otherButtons+" and displaypad desktop") {
		t.Errorf("Lights has to be saved once: %q", saves)
	}
}

func TestAnswerWhileAButtonIsPlaced(t *testing.T) {
	each(t, map[string]struct{ answer, saved, after string }{
		"Save":    {saveButton, "saveBegin saveDeviceProfiles saveEnd", "Lights - Map Radio Camera Reset Chat - - - - -"},
		"Discard": {saveDiscard, "", firstPage},
	}, func(t *testing.T, c struct{ answer, saved, after string }) {
		p := open(t, screen{before: keepStores})
		p.deleteAt(1)
		p.next("placeButton", object{"wait": true})
		p.put("copy", 0, "displaypad", "desktop")
		p.fromNow()
		clicking(c.answer)(p)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the saves", p.savesAsked(), c.saved)
		p.bar("in the end", "")
		same(t, "the buttons in the end", p.titlesShown(), c.after)
	})
}

func TestPlacedInAProfileThatDoesNotLoad(t *testing.T) {
	each(t, map[string]string{"Save": saveButton, "Discard": saveDiscard}, func(t *testing.T, answer string) {
		p := open(t, screen{})
		p.next("deviceProfile", object{"error": "deviceProfile: the file is used by another program"})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		same(t, "the errors after the move", p.seen().Errors, []string{"Could not read this profile. The file is used by another program."})
		p.bar("after the move", kb7Waits)
		if answer == saveButton {
			p.next("saveDeviceProfiles", object{"file": "save.failed"})
			clicking(answer)(p)
			same(t, "the errors after a failed save", p.seen().Errors, []string{"Could not read this profile. The file is used by another program.", "Could not save. The drive is full."})
			p.bar("after a failed save", kb7Waits)
		}
		p.fromNow()
		clicking(answer)(p)
		p.bar("after the click", "")
		if saves := p.saves(); (answer == saveButton) != (len(saves) == 1 && strings.Count(saves[0], "Lights") == 2) {
			t.Errorf("the saves are %q", saves)
		}
	})
}

func TestPlacedOnAnotherDevice(t *testing.T) {
	const left = "The KB7's label is not shown on the DisplayPad."
	p := open(t, screen{before: keepStores})
	p.next("placeButton", object{"change": object{"labelDropped": true}})
	p.fromNow()
	p.put("copy", 0, "displaypad", "desktop")
	asked := p.asked("placeButton")
	if len(asked) != 1 || !strings.Contains(asked[0], `"to":{"device":"displaypad","profile":"desktop"}`) {
		t.Fatalf("the calls are %q", asked)
	}
	same(t, "the buttons", p.titlesShown(), firstPage)
	same(t, "the lines", p.say(".bnote"), left+" / "+dragHint)
	p.bar("after the copy", kb7Waits)
	p.put("copy", 1, "displaypad", "desktop")
	same(t, "the lines after the next copy", p.say(".bnote"), dragHint)
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.saves()
	if len(saves) != 1 || !strings.Contains(saves[0], "Lights") || !strings.Contains(saves[0], "Horn") || strings.Contains(saves[0], "kb7") {
		t.Errorf("both buttons have to be saved on the DisplayPad only: %q", saves)
	}
}

func TestDraftOfWaitingChanges(t *testing.T) {
	p := open(t, screen{})
	for script, want := range map[string]string{
		`names(D.rebase([a, b, c], [a, x(b, "Mine"), c], [x(a, "Theirs"), b]))`:                    `["1:0 Theirs","1:1 Mine"]`,
		`names(D.rebase([a, b], [b], [a, b, c]))`:                                                  `["1:1 B","2:0 C"]`,
		`names(D.rebase([a], [a, b], [a, c]))`:                                                     `["1:0 A","1:1 B","2:0 C"]`,
		`names(D.rebase([a, b], [a, b], [x(a, "Tidy")]))`:                                          `["1:0 Tidy"]`,
		`[D.clash([a, b], [a], [x(a, "T"), b]), D.clash([a, b], [a], [a, x(b, "T")])]`:             `[false,true]`,
		`[D.clash([a, b], [a], [a]), D.clash([a], [a, b], [a, x(b, "T")]), D.clash([a], [a], [])]`: `[false,true,false]`,
		`names(D.swap([a, b, c], { page: 1, position: 0 }, { page: 1, position: 1 }))`:             `["1:0 B","1:1 A","2:0 C"]`,
		`names(D.swap([a, b, c], { page: 1, position: 0 }, { page: 2, position: 5 }))`:             `["1:1 B","2:0 C","2:5 A"]`,
		`names(D.swap([a], { page: 1, position: 3 }, { page: 1, position: 0 }))`:                   `["1:0 A"]`,
		`(D.swap([a, b], { page: 1, position: 0 }, { page: 1, position: 1 }), names([a, b]))`:      `["1:0 A","1:1 B"]`,
		`checks([], "")`:      `[[-1,"Add at least one step, or pick a status light."]]`,
		`checks([], "Radio")`: `[]`,
		`D.pageChecks([x(a, "", { steps: [] })], true)[0].message`:                                         `"Add at least one step."`,
		`checks([{ keys: ["A"] }, { waitMs: 60000 }, { run: "a" }, { open: "b" }, { game: "c" }, {}], "")`: `[]`,
		`checks([{ keys: [] }, { waitMs: 0 }, { waitMs: 60001 }, { waitMs: 1.5 }, { run: " " }, { open: "" }], "")`: `[[0,"Pick the keys for this step."],[1,"A wait is 1 to 60000 ms."],[2,"A wait is 1 to 60000 ms."],` +
			`[3,"A wait is 1 to 60000 ms."],[4,"Type the program to start."],[5,"Type the website, file or folder to open."]]`,
		`D.pageChecks([x(a, "", { steps: [], plugin: "gauges" })])`:                                                                    `[]`,
		`D.pageChecks([x(c, "", { steps: [] }), x(b, "", { steps: [] })]).map(function (e) { return [e.page, e.position, e.field]; })`: `[[1,1,"action"],[2,0,"action"]]`,
	} {
		var got string
		p.js(`(function () {
			var D = window.CommanderButtonDraft;
			var x = function (b, title, more) { return Object.assign({}, b, { title: title }, more); };
			var make = function (page, position, title) {
				return x(D.newButton({ newTitle: null }, page, position), title, { steps: [{ keys: ["A"] }] });
			};
			var a = make(1, 0, "A"), b = make(1, 1, "B"), c = make(2, 0, "C");
			var names = function (list) { return D.sorted(list).map(function (n) { return n.page + ":" + n.position + " " + n.title; }); };
			var checks = function (steps, state) {
				return D.pageChecks([x(a, "", { steps: steps, state: state })]).map(function (e) { return [e.step, e.message]; });
			};
			return JSON.stringify(`+script+`);
		}())`, &got)
		same(t, script, got, want)
	}
}

func TestPlaceOfTheDeleteButton(t *testing.T) {
	alongside(t)
	for _, on := range buttonPages {
		t.Run(on.name, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{width: 1410, height: 1284})
			p.buttonPage(on.name, on.page, on.tab)
			for _, size := range []struct{ width, height int }{{1410, 1284}, {1150, 950}, {900, 600}} {
				p.resize(size.width, size.height)
				where := fmt.Sprint(on.name, " ", size.width, ": ")
				copies, moves, remove, large := p.side(copyButton), p.side(moveButton), p.side(deleteButton), p.side(".blarge")
				near(t, where+"the top of Copy to, as the preview", copies.Top, large.Top)
				near(t, where+"between Copy to and Move to", moves.Top-copies.Bottom, 8)
				near(t, where+"between Move to and Delete", remove.Top-moves.Bottom, 16)
				if remove.Bottom > large.Bottom+0.6 {
					t.Errorf("%sDelete ends %.1f px under the preview", where, remove.Bottom-large.Bottom)
				}
				for name, one := range map[string]side{"Copy to": copies, "Move to": moves, "Delete": remove} {
					near(t, where+"between the preview and "+name, one.Left-large.Right, 16)
					near(t, where+"the height of "+name, one.Bottom-one.Top, 30)
					if page := p.side(".bpage"); one.Right > page.Right {
						t.Errorf("%s%s ends %.1f px past the page", where, name, one.Right-page.Right)
					}
					if on.name == "KB7" && size.width != 900 {
						near(t, where+"the right edge of "+name+", as the first card", one.Right, p.side(firstCard).Right)
					}
				}
				if sign, word := p.side(deleteButton+" svg"), p.side(deleteButton+" span"); sign.Left < remove.Left+7.5 || word.Right > remove.Right-7.5 {
					t.Errorf("%sthe sign and the word stand from %.1f to %.1f in Delete, from %.1f to %.1f", where, sign.Left, word.Right, remove.Left, remove.Right)
				}
			}
		})
	}
}

func TestProblemsMoveWithTheirButtons(t *testing.T) {
	const noKeys = "Pick the keys for this step."
	p := open(t, screen{})
	p.deleteAt(5)
	p.next("saveDeviceProfile", object{"file": "save.failed", "change": object{"errors": []object{{"page": 1, "position": 2, "field": "action", "step": 0, "message": noKeys}}}})
	clicking(saveButton)(p)
	for _, drag := range []struct {
		from, to int
		mark     string
	}{{0, 8, "place:2"}, {2, 5, "place:5"}, {1, 5, "place:1"}} {
		p.dragAndDrop(at(drag.from), at(drag.to), still)
		same(t, fmt.Sprintf("the mark after a drag from %d to %d", drag.from, drag.to), p.flagged(), drag.mark)
	}
	clicking(at(1))(p)
	same(t, "the chosen button", p.chosen(), "Row 1, place 2: Map. "+noKeys)
	same(t, "the second card", strings.HasSuffix(p.say(secondCard), noKeys+" / Change"), true)
}

func (p *page) clearOfTheBar(what, selector string) {
	p.t.Helper()
	if n, bar := p.side(selector), p.side(".savebar"); n.Bottom > bar.Top-12 || n.Top < 0 {
		p.t.Errorf("%s stands from %.0f to %.0f, and the bar with the band around it begins at %.0f", what, n.Top, n.Bottom, bar.Top-12)
	}
}

func TestFocusAboveTheSaveBar(t *testing.T) {
	alongside(t)
	for _, on := range buttonPages {
		t.Run(on.name, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{width: 900, height: 600})
			p.visitTab(on.page, on.tab)
			p.deleteAt(1)
			p.setFocus(at(0))
			reached := ""
			for reached != "change:does" {
				p.press("Tab", 0)
				p.forward(500 * time.Millisecond)
				now := p.seen().Focus
				if now == reached || !strings.Contains(now, ":") || strings.HasPrefix(now, "save:") {
					t.Fatalf("Tab went from %q to %q", reached, now)
				}
				reached = now
				p.clearOfTheBar(reached, keyed(reached))
			}
			for range 2 {
				p.press("Tab", withShift)
				p.clearOfTheBar("after Shift+Tab "+p.seen().Focus, keyed(p.seen().Focus))
			}
		})
	}
}

func TestLayoutOfWaitingChanges(t *testing.T) {
	alongside(t)
	problem := object{"file": "save.failed", "change": object{"errors": []object{
		{"page": 1, "position": 3, "field": "action", "step": 0, "message": "Pick the keys for this step."},
		{"page": 1, "position": 2, "field": "symbol", "step": -1, "message": "The symbol is gone."},
	}}}
	cases := map[string]func(*page){
		"a problem": func(p *page) {
			p.deleteAt(1)
			p.next("saveDeviceProfile", problem)
			clicking(saveButton)(p)
		},
		"changed outside": func(p *page) {
			p.deleteAt(1)
			p.next("deviceProfile", aProfile("b2", aButton(1, "Siren", nil)))
			p.wake()
		},
		"landed": func(p *page) { p.dragAndDrop(at(0), at(1), still) },
		"saved": func(p *page) {
			p.deleteAt(1)
			p.next("saveDeviceProfile", object{"change": object{"backups": []string{`C:\Example\Commander\backups\desktop.toml.bak`}}})
			clicking(at(0), saveButton)(p)
		},
		"dragging": func(p *page) {
			p.dragAndDrop(at(0), at(1), func() { p.shot("dragging onto a button") })
			p.dragAndDrop(at(0), at(8), func() { p.shot("dragging onto an empty place") })
			p.dragAndDrop(at(3), keyed("profile:0"), func() { p.shot("dragging onto a profile") })
		},
	}
	for _, theme := range themes {
		for name, do := range cases {
			for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
				t.Run(fmt.Sprint(name, " ", theme, " ", size.width), func(t *testing.T) {
					t.Parallel()
					p := open(t, screen{theme: theme, width: size.width, height: size.height})
					do(p)
					p.pointAway()
					p.layout(t, fmt.Sprintf("button page waits %s %s %d", name, theme, size.width))
				})
			}
		}
	}
}

func (p *page) shot(name string) {
	p.t.Helper()
	if t, ok := p.t.(*testing.T); ok && *pictures != "" {
		var theme string
		p.js(`document.documentElement.dataset.theme + " " + innerWidth`, &theme)
		p.picture(t, "button page waits "+name+" "+theme)
	}
}
