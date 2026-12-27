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
		TestUndoAfterSending, TestUndoOnTheSourcePage, TestUndoBringsBackWhatWasLeftOut, TestUndoOfThereAndBack, TestUndoWithALaterChangeThere, TestNoUndoOfASavedMove,
		TestUndoAfterAnOutsideChange, TestUndoAfterAnOutsideChangeOfTheWaitingSide, TestUndoWhileAnotherIsPlaced, TestUndoOfAPasteFromElsewhere, TestUndoAfterDiscard, TestUndoOfChangesDuringASave,
		TestUndoWithoutTheSourceProfile, TestUndoWhileAMoveWaits, TestLayoutOfUndoAfterSending,
		TestUndoOfACopyWhileAnotherIsPlaced, TestNoUndoOfAMoveThatIsSavedLate, TestNoUndoWhileASaveIsUnanswered, TestUndoAfterALateRefusal, TestUndoAfterAnOutsideDelete,
		TestDraftAtALateAnswer, TestBroughtBackBeforeTheLateAnswer, TestUndoAfterARefusalThatIsNotShown,
	)
}

const barUndo = `[data-key="save:undo"]`

func (p *page) undoes() {
	p.t.Helper()
	clicking(barUndo)(p)
}

func (p *page) drafts() string {
	p.t.Helper()
	var out string
	p.js(`JSON.stringify(Object.keys(testStores).map(function (id) { return CommanderButtonDraft.sorted(testStores[id].list()); }))`, &out)
	return out
}

func (p *page) showsKB7(profile int) {
	p.t.Helper()
	p.js(fmt.Sprintf("testStores.kb7.show(%d), 0", profile), nil)
	p.forward(time.Second)
}

func (p *page) sends(mode string, places []int, device string, profile any) {
	p.t.Helper()
	group := []object{}
	for _, place := range places {
		group = append(group, object{"page": 1, "position": place})
	}
	from := object{"page": 1, "position": places[0]}
	if len(group) > 1 {
		from["group"] = group
	}
	p.js(fmt.Sprintf(`void testStores.kb7.place(%s, %s, %s, %s, null)`, text(p.t, mode), text(p.t, from), text(p.t, device), text(p.t, profile)), nil)
	p.forward(time.Second)
}

func TestUndoAfterSending(t *testing.T) {
	const sent = " / Undo / Save / Discard"
	toDesktop := func(how string) func(*page) {
		return func(p *page) {
			clicking(how)(p)
			p.profileUp()
			clicking(goal(9))(p)
		}
	}
	toThePad := func(how string) func(*page) {
		return func(p *page) {
			clicking(how)(p)
			p.pick(targetDevice, 1)
			clicking(goal(7))(p)
		}
	}
	onto := func(keys int) func(*page) {
		return func(p *page) { p.dragWith(keys, at(0), keyed("profile:0"), still) }
	}
	each(t, map[string]struct {
		places        []int
		do            func(*page)
		shown, source string
	}{
		"move one to another profile":       {[]int{0}, toDesktop(moveButton), "profile:0", "- Boost Hail - Lamp - Map - - - - -"},
		"copy one to another profile":       {[]int{0}, toDesktop(copyButton), "profile:0", theSeven},
		"move several to another profile":   {[]int{0, 1, 2}, toDesktop(moveButton), "profile:0", "- - - - Lamp - Map - - - - -"},
		"copy several to another profile":   {[]int{0, 1, 2}, toDesktop(copyButton), "profile:0", theSeven},
		"drag one onto a profile":           {[]int{0}, onto(0), "profile:0", "- Boost Hail - Lamp - Map - - - - -"},
		"drag several onto a profile":       {[]int{0, 1, 2}, onto(0), "profile:0", "- - - - Lamp - Map - - - - -"},
		"drag copies of several":            {[]int{0, 1, 2}, onto(withCtrl), "profile:0", theSeven},
		"move one to the DisplayPad":        {[]int{0}, toThePad(moveButton), "profile:1", "- Boost Hail - Lamp - Map - - - - -"},
		"copy several to the DisplayPad":    {[]int{0, 1, 2}, toThePad(copyButton), "profile:1", theSeven},
		"move several to the DisplayPad":    {[]int{0, 1, 2}, toThePad(moveButton), "profile:1", "- - - - Lamp - Map - - - - -"},
		"copy one button to the DisplayPad": {[]int{1}, toThePad(copyButton), "profile:1", theSeven},
	}, func(t *testing.T, c struct {
		places        []int
		do            func(*page)
		shown, source string
	}) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		selecting(c.places...)(p)
		before := p.drafts()
		c.do(p)
		same(t, "the profile after it", p.shownProfile(), c.shown)
		if bar := p.say(".savebar"); !strings.HasSuffix(bar, sent) {
			t.Errorf("the bar after it is %q", bar)
		}
		p.undoes()
		same(t, "the profile after Undo", p.shownProfile(), "profile:1")
		same(t, "the buttons after Undo", p.titlesShown(), theSeven)
		same(t, "all of it is back", p.drafts(), before)
		p.bar("after Undo", "")
		same(t, "the lines after Undo", p.say(".bnote"), dragHint)
		p.focus("after Undo", fmt.Sprint("place:", c.places[0]))
		same(t, "the chosen button", p.marked(), fmt.Sprint(c.places[0]))
		p.showsKB7(0)
		same(t, "the other profile after Undo", p.titlesShown(), theSeven)
		same(t, "the saves", p.savesAsked(), "")
	})
}

func TestUndoOnTheSourcePage(t *testing.T) {
	alongside(t)
	t.Run("the window went to the other profile and back", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends("move", []int{0, 1}, "kb7", 0)
		p.showsKB7(1)
		same(t, "the source before Undo", p.titlesShown(), "- - Hail - Lamp - Map - - - - -")
		p.bar("on the source", undoWaits)
		p.undoes()
		same(t, "the source after Undo", p.titlesShown(), theSeven)
		same(t, "the profile", p.shownProfile() != "", true)
		p.bar("after Undo", "")
		p.showsKB7(0)
		same(t, "the other profile", p.titlesShown(), theSeven)
		p.bar("on the other profile", "")
	})
	t.Run("the window stayed for changes on another tab", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab("kb7", "lighting")
		p.setFocus(brightness)
		p.press("Home", 0)
		p.forward(time.Second)
		p.visitTab("kb7", "buttons")
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		same(t, "the profile", p.shownProfile(), "profile:1")
		p.wake()
		p.bar("after the drag", "You have unsaved changes in Buttons and Lighting. / Undo / Save / Discard")
		p.undoes()
		same(t, "the buttons", p.titlesShown(), firstPage)
		p.bar("after Undo", "You have unsaved changes in Lighting. / Save / Discard")
	})
	t.Run("a copy, after the page is read again", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends("copy", []int{0}, "displaypad", "desktop")
		p.wake()
		p.wake()
		p.bar("after the copy", undoWaits)
		p.undoes()
		p.bar("after Undo", "")
	})
}

func TestUndoBringsBackWhatWasLeftOut(t *testing.T) {
	alongside(t)
	t.Run("to the DisplayPad", func(t *testing.T) {
		buttons := severalOf(object{"label": "A"}, object{"state": "Radio"}, object{"title": "A very long name for this button"})
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores}, buttons...)
		before := p.drafts()
		p.sends("move", []int{0, 1, 2}, "displaypad", "desktop")
		if said := p.say(".bsaid"); strings.Count(said, " / ") != 2 {
			t.Errorf("what was left out is %q", said)
		}
		p.undoes()
		same(t, "the buttons", p.drafts(), before)
		same(t, "what was left out after Undo", p.say(".bsaid"), "")
		p.bar("after Undo", "")
	})
	t.Run("values to the KB7", func(t *testing.T) {
		p := onSeveral(t, bothDevices["DisplayPad"], screen{before: keepStores}, valuesOnThePad()...)
		before := p.drafts()
		p.sendingSeveral(moveButton, 0, 1, 2)
		p.setFocus(targetDevice)
		p.press("Home", 0)
		p.forward(time.Second)
		clicking(goal(8))(p)
		same(t, "what was left out", p.say(".bsaid") != "", true)
		p.undoes()
		same(t, "the buttons", p.drafts(), before)
		same(t, "what was left out after Undo", p.say(".bsaid"), "")
		p.bar("after Undo", "")
	})
	t.Run("holding that was off", func(t *testing.T) {
		p := twoAtOnce(t, bothDevices["KB7"])
		before := p.drafts()
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		same(t, "the line about holding", strings.Contains(p.say(".bsaid"), holdsAgain), true)
		p.undoes()
		same(t, "the buttons", p.drafts(), before)
		same(t, "the lines", p.say(".bsaid"), "")
		p.bar("after Undo", "")
	})
}

func TestUndoOfThereAndBack(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
	p.dragAndDrop(at(0), keyed("profile:0"), still)
	landed := p.chosen()
	p.dragAndDrop(at(3), keyed("profile:1"), still)
	same(t, "the button lands where it was", landed+": "+p.titlesShown(), "Row 2, column 1: Gear: "+theSeven)
	p.bar("with nothing left to save", "")
	p.setFocus(at(0))
	p.gridKey("z")
	same(t, "the profile after one Undo", p.shownProfile(), "profile:0")
	same(t, "the buttons after one Undo", p.titlesShown(), "Gear Boost Hail Gear Lamp - Map - - - - -")
	p.bar("after one Undo", undoWaits)
	p.undoes()
	same(t, "the profile after both", p.shownProfile(), "profile:1")
	same(t, "the buttons after both", p.titlesShown(), theSeven)
	p.bar("after both", "")
}

func TestUndoWithALaterChangeThere(t *testing.T) {
	begin := func(t *testing.T) *page {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.deleteAt(6)
		p.sends("move", []int{0}, "kb7", 0)
		same(t, "where it lands", p.titlesShown(), "Gear Boost Hail Gear Lamp - Map - - - - -")
		return p
	}
	alongside(t)
	t.Run("at another spot", func(t *testing.T) {
		p := begin(t)
		p.deleteAt(1)
		p.showsKB7(1)
		p.undoes()
		same(t, "the source", p.titlesShown(), "Gear Boost Hail - Lamp - - - - - - -")
		p.bar("on the source", undoWaits)
		p.showsKB7(0)
		same(t, "the later change stays", p.titlesShown(), "Gear - Hail - Lamp - Map - - - - -")
		p.undoes()
		same(t, "the other profile after its own Undo", p.titlesShown(), theSeven)
	})
	t.Run("of the button that was sent", func(t *testing.T) {
		p := begin(t)
		p.deleteAt(3)
		p.showsKB7(1)
		p.bar("on the source", kb7Waits)
		p.showsKB7(0)
		p.undoes()
		same(t, "the button is back in the other profile", p.titlesShown(), "Gear Boost Hail Gear Lamp - Map - - - - -")
		p.showsKB7(1)
		p.bar("on the source after that", undoWaits)
		p.undoes()
		same(t, "the source", p.titlesShown(), "Gear Boost Hail - Lamp - - - - - - -")
		p.undoes()
		same(t, "the first change", p.titlesShown(), theSeven)
		p.bar("in the end", "")
	})
}

func TestNoUndoOfASavedMove(t *testing.T) {
	alongside(t)
	t.Run("saved", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends("move", []int{0}, "displaypad", "desktop")
		clicking(saveButton)(p)
		p.bar("after the save", "")
		p.setFocus(at(1))
		p.gridKey("z")
		same(t, "after Ctrl+Z", p.titlesShown(), "- Boost Hail - Lamp - Map - - - - -")
		p.deleteAt(1)
		p.undoes()
		same(t, "after a new change and Undo", p.titlesShown(), "- Boost Hail - Lamp - Map - - - - -")
		p.bar("in the end", "")
	})
	t.Run("a save that fails", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends("move", []int{0}, "displaypad", "desktop")
		p.next("saveDeviceProfiles", object{"file": "save.failed"})
		clicking(saveButton)(p)
		p.bar("after the save", undoWaits)
		p.undoes()
		same(t, "after Undo", p.titlesShown(), theSeven)
		p.bar("after Undo", "")
	})
	t.Run("saved in the popup", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends("move", []int{0}, "displaypad", "desktop")
		p.dragAndDrop(at(1), at(8), still)
		clicking(at(8), changeShows)(p)
		p.write(popupText, "X")
		clicking(popupSave)(p)
		p.bar("after the save of everything", "")
		p.setFocus(at(8))
		p.gridKey("z")
		p.bar("after Ctrl+Z", "")
	})
}

func TestUndoAfterAnOutsideChange(t *testing.T) {
	each(t, map[string]struct {
		buttons []object
		bar     string
		after   string
	}{
		"at another spot": {severalOf(nil, object{"title": "Boosted"}), undoWaits, "Gear Boosted Hail - Lamp - Map - - - - -"},
		"where it landed": {append(severalOf(), aButton(3, "Siren", nil)), kb7Waits, ""},
	}, func(t *testing.T, c struct {
		buttons []object
		bar     string
		after   string
	}) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends("move", []int{0}, "kb7", 0)
		p.next("deviceProfile", aProfile("v2", c.buttons...))
		p.wake()
		p.bar("after the outside change", c.bar)
		if c.after == "" {
			p.showsKB7(1)
			same(t, "the source keeps its draft", p.titlesShown(), "- Boost Hail - Lamp - Map - - - - -")
			p.bar("on the source", kb7Waits)
			return
		}
		p.next("deviceProfile", aProfile("v1", severalOf()...))
		p.undoes()
		same(t, "the source after Undo", p.titlesShown(), theSeven)
		p.next("deviceProfile", aProfile("v2", c.buttons...))
		p.showsKB7(0)
		same(t, "the other profile after Undo", p.titlesShown(), c.after)
		p.bar("on the other profile", "")
	})
	alongside(t)
	t.Run("at the source, while the other profile is shown", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends("move", []int{0}, "kb7", 0)
		p.next("deviceProfile", aProfile("v2", severalOf(object{"title": "Geared"})...))
		p.showsKB7(1)
		p.bar("on the source", kb7Waits)
		p.showsKB7(0)
		p.bar("on the other profile", kb7Waits)
		same(t, "the button is still there", p.titlesShown(), "Gear Boost Hail Gear Lamp - Map - - - - -")
	})
}

func TestUndoAfterAnOutsideChangeOfTheWaitingSide(t *testing.T) {
	each(t, map[string]struct {
		read object
		bar  string
	}{
		"at another spot": {padWith("b2"), undoWaits},
		"where it landed": {padWith("b2", aButton(5, "Siren", nil)), kb7Waits},
	}, func(t *testing.T, c struct {
		read object
		bar  string
	}) {
		p := movedToThePad(t)
		p.next("saveDeviceProfiles", object{"file": "save.changed"})
		p.next("deviceProfile", object{})
		p.next("deviceProfile", c.read)
		p.next("saveDeviceProfiles", object{"file": "save.failed"})
		clicking(saveButton)(p)
		p.bar("after the save", c.bar)
		if c.bar == undoWaits {
			p.undoes()
			same(t, "the buttons after Undo", p.titlesShown(), "Lights Horn Map - - - - - - - - -")
			p.bar("after Undo", "")
			return
		}
		p.fromNow()
		clicking(saveButton)(p)
		if saves := p.saves(); len(saves) != 1 || strings.Count(saves[0], "Lights") != 1 {
			t.Errorf("Lights has to be saved once: %q", saves)
		}
	})
}

func TestUndoWhileAnotherIsPlaced(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
	p.sends("move", []int{0}, "displaypad", "desktop")
	p.next("placeButton", object{"wait": true, "early": true})
	p.sends("move", []int{1}, "displaypad", "desktop")
	p.undoes()
	same(t, "the first one is back", p.titlesShown(), theSeven)
	p.release("placeButton", 1)
	p.forward(time.Second)
	same(t, "the second one went", p.titlesShown(), "Gear - Hail - Lamp - Map - - - - -")
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.saves()
	if len(saves) != 1 || strings.Count(saves[0], "Gear") != 1 || strings.Count(saves[0], "Boost") != 1 {
		t.Errorf("each button has to be saved once: %q", saves)
	}
}

func TestUndoOfACopyWhileAnotherIsPlaced(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
	p.sends("copy", []int{0}, "displaypad", "desktop")
	p.next("placeButton", object{"wait": true, "early": true})
	p.sends("copy", []int{1}, "displaypad", "desktop")
	p.undoes()
	p.release("placeButton", 1)
	p.forward(time.Second)
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.saves()
	if len(saves) != 1 || strings.Contains(saves[0], "Gear") || strings.Count(saves[0], "Boost") != 1 {
		t.Errorf("only the second copy has to be saved: %q", saves)
	}
}

func TestNoUndoOfAMoveThatIsSavedLate(t *testing.T) {
	const after = "- - Hail - Lamp - Map - BoostX - - -"
	p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
	p.sends("move", []int{0}, "displaypad", "desktop")
	p.dragAndDrop(at(1), at(8), still)
	clicking(at(8), changeShows)(p)
	p.write(popupText, "X")
	p.givesUpOn("saveDeviceProfiles", clicking(popupSave))
	clicking(popupCancel)(p)
	p.deleteAt(6)
	p.release("saveDeviceProfiles", 1)
	p.forward(time.Second)
	p.undoes()
	same(t, "after Undo of the later change", p.titlesShown(), after)
	p.setFocus(at(8))
	p.gridKey("z")
	same(t, "after Ctrl+Z", p.titlesShown(), after)
	p.bar("in the end", "")
}

func (p *page) triesToUndo() {
	p.t.Helper()
	if p.visible(barUndo) {
		p.undoes()
		return
	}
	p.setFocus(at(4))
	p.gridKey("z")
}

func (p *page) triesToSave() string {
	p.t.Helper()
	p.fromNow()
	if p.visible(saveButton) {
		clicking(saveButton)(p)
	}
	return strings.Join(p.saves(), " | ")
}

func TestNoUndoWhileASaveIsUnanswered(t *testing.T) {
	const both, one = "saveDeviceProfiles", "saveDeviceProfile"
	bar := clicking(saveButton)
	each(t, map[string]struct {
		page     string
		do       func(*page)
		call     string
		save     func(*page)
		after    string
		answered string
	}{
		"a move": {"KB7", func(p *page) { p.sends("move", []int{0}, "displaypad", "desktop") }, both, bar, "- Boost Hail - Lamp - Map - - - - -", ""},
		"a move after another change": {"KB7", func(p *page) {
			p.deleteAt(6)
			p.sends("move", []int{0}, "displaypad", "desktop")
		}, both, bar, "- Boost Hail - Lamp - - - - - - -", ""},
		"a copy": {"KB7", func(p *page) { p.sends("copy", []int{0}, "displaypad", "desktop") }, both, bar, theSeven, ""},
		"a move saved in the popup": {"KB7", func(p *page) {
			p.sends("move", []int{0}, "displaypad", "desktop")
			p.dragAndDrop(at(1), at(8), still)
			clicking(at(8), changeShows)(p)
			p.write(popupText, "X")
		}, both, clicking(popupSave), "- - Hail - Lamp - Map - Boost - - -", "- - Hail - Lamp - Map - BoostX - - -"},
		"a delete": {"KB7", func(p *page) { p.deleteAt(1) }, one, bar, "Gear - Hail - Lamp - Map - - - - -", ""},
		"a paste from another device": {"DisplayPad", func(p *page) {
			p.visitTab("kb7", "buttons")
			clicking(at(0))(p)
			p.gridKey("c")
			p.visitTab("displaypad", "displaypad:buttons")
			clicking(at(8))(p)
			p.press("Escape", 0)
			p.forward(time.Second)
			p.setFocus(at(8))
			p.gridKey("v")
		}, one, bar, "Gear Boost Hail - Lamp - Map - Lights - - -", ""},
	}, func(t *testing.T, c struct {
		page     string
		do       func(*page)
		call     string
		save     func(*page)
		after    string
		answered string
	}) {
		p := onSeveral(t, bothDevices[c.page], screen{before: keepStores})
		c.do(p)
		p.givesUpOn(c.call, c.save)
		if p.visible(popupCancel) {
			clicking(popupCancel)(p)
		}
		same(t, "Undo while the save is unanswered", p.visible(barUndo), false)
		p.triesToUndo()
		same(t, "the buttons while the save is unanswered", p.titlesShown(), c.after)
		p.release(c.call, 1)
		p.forward(time.Second)
		if c.answered != "" {
			c.after = c.answered
		}
		same(t, "the buttons after the answer", p.titlesShown(), c.after)
		if saves := p.triesToSave(); strings.Contains(saves, "Gear") && c.page == "KB7" && strings.HasPrefix(c.after, "-") {
			t.Errorf("the button is saved on both sides: %q", saves)
		}
	})
}

func TestUndoAfterALateRefusal(t *testing.T) {
	each(t, map[string]object{
		"refused": {"file": "save.failed"},
		"broken":  {"error": "saveDeviceProfiles: something broke"},
	}, func(t *testing.T, answer object) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends("move", []int{0}, "displaypad", "desktop")
		p.next("saveDeviceProfiles", with(answer, "wait", true))
		p.next("alive", object{"wait": true})
		clicking(saveButton)(p)
		p.forward(time.Minute)
		p.bar("while the save is unanswered", kb7Waits)
		p.release("saveDeviceProfiles", 1)
		p.forward(time.Second)
		p.bar("after the refusal", undoWaits)
		p.undoes()
		same(t, "the buttons after Undo", p.titlesShown(), theSeven)

		p.sends("move", []int{0}, "displaypad", "desktop")
		p.next("saveDeviceProfiles", answer)
		clicking(saveButton)(p)
		p.bar("after a refusal in time", undoWaits)
	})
}

func moved(p *page) { p.dragAndDrop(at(1), at(8), still) }

func movedBack(p *page) { p.dragAndDrop(at(8), at(1), still) }

func movedAndTyped(p *page) {
	moved(p)
	clicking(at(8), changeShows)(p)
	p.write(popupText, "X")
}

func (p *page) savesInTheDialog() {
	p.t.Helper()
	clicking(popupSave)(p)
	p.forward(time.Minute)
	clicking(popupCancel)(p)
}

func TestDraftAtALateAnswer(t *testing.T) {
	inTheBar := func(p *page) { moved(p); p.givesUpOn("saveDeviceProfile", clicking(saveButton)) }
	inTheDialog := func(p *page) {
		movedAndTyped(p)
		p.givesUpOn("saveDeviceProfile", clicking(popupSave))
		clicking(popupCancel)(p)
	}
	each(t, map[string]struct {
		save, then func(*page)
		after, bar string
	}{
		"moved back":                                  {inTheBar, movedBack, theSeven, undoWaits},
		"moved back, saved in the dialog":             {inTheDialog, movedBack, theSeven, undoWaits},
		"nothing changed":                             {inTheBar, func(*page) {}, "Gear - Hail - Lamp - Map - Boost - - -", ""},
		"nothing changed, saved in the dialog":        {inTheDialog, func(*page) {}, "Gear - Hail - Lamp - Map - BoostX - - -", ""},
		"Discard":                                     {inTheBar, clicking(saveDiscard), "Gear - Hail - Lamp - Map - Boost - - -", ""},
		"Discard, saved in the dialog":                {inTheDialog, clicking(saveDiscard), "Gear - Hail - Lamp - Map - BoostX - - -", ""},
		"a change after Discard":                      {inTheBar, func(p *page) { clicking(saveDiscard)(p); p.deleteAt(6) }, "Gear - Hail - Lamp - - - Boost - - -", undoWaits},
		"a change after Discard, saved in the dialog": {inTheDialog, func(p *page) { clicking(saveDiscard)(p); p.deleteAt(6) }, "Gear - Hail - Lamp - - - BoostX - - -", undoWaits},
		"another change":                              {inTheBar, func(p *page) { p.deleteAt(6) }, "Gear - Hail - Lamp - - - Boost - - -", undoWaits},
		"after an ordinary save in the dialog": {func(p *page) {
			movedAndTyped(p)
			clicking(popupSave)(p)
			p.deleteAt(6)
			p.bar("after the change that follows", undoWaits)
			p.givesUpOn("saveDeviceProfile", clicking(saveButton))
		}, func(*page) {}, "Gear - Hail - Lamp - - - BoostX - - -", ""},
		"another change, saved in the dialog": {inTheDialog, func(p *page) { p.deleteAt(6) }, "Gear - Hail - Lamp - - - BoostX - - -", undoWaits},
	}, func(t *testing.T, c struct {
		save, then func(*page)
		after, bar string
	}) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		c.save(p)
		c.then(p)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		same(t, "the buttons after the answer", p.titlesShown(), c.after)
		p.bar("after the answer", c.bar)
		same(t, "the errors", p.seen().Errors, []string{})
		if c.bar == "" {
			return
		}
		p.triesToSave()
		same(t, "the buttons after the next save", p.titlesShown(), c.after)
		p.bar("after the next save", "")
	})
}

func TestBroughtBackBeforeTheLateAnswer(t *testing.T) {
	each(t, map[string]object{"saved": {}, "refused": {"file": "save.failed"}}, func(t *testing.T, answer object) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		p.next("saveDeviceProfiles", with(answer, "wait", true))
		p.next("alive", object{"wait": true})
		clicking(saveButton)(p)
		p.forward(time.Minute)
		p.dragAndDrop(at(3), keyed("profile:1"), still)
		same(t, "the profile", p.shownProfile(), "profile:1")
		same(t, "the buttons before the answer", p.titlesShown(), theSeven)
		p.release("saveDeviceProfiles", 1)
		p.forward(time.Second)
		same(t, "the buttons after the answer", p.titlesShown(), theSeven)
		if len(answer) > 0 {
			p.bar("after the refusal", "")
			return
		}
		saves := p.triesToSave()
		const own = "1:0 Gear, 1:1 Boost, 1:2 Hail, 1:4 Lamp, 1:6 Map"
		if strings.Count(saves, own) != 2 || strings.Count(saves, "Gear") != 2 {
			t.Errorf("each profile has to have its own again: %q", saves)
		}
		p.bar("after the next save", "")
	})
}

func TestUndoAfterARefusalThatIsNotShown(t *testing.T) {
	begin := func(t *testing.T) *page {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.next("saveDeviceProfile", object{"wait": true, "file": "save.failed"})
		p.next("alive", object{"wait": true})
		return p
	}
	alongside(t)
	t.Run("moved back", func(t *testing.T) {
		p := begin(t)
		moved(p)
		clicking(saveButton)(p)
		p.forward(time.Minute)
		movedBack(p)
		p.bar("with nothing left to save", "")
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.setFocus(at(0))
		p.gridKey("z")
		same(t, "after one Ctrl+Z", p.titlesShown(), "Gear - Hail - Lamp - Map - Boost - - -")
		p.bar("after one Ctrl+Z", undoWaits)
		p.undoes()
		same(t, "after both", p.titlesShown(), theSeven)
	})
	t.Run("saved in the dialog", func(t *testing.T) {
		p := begin(t)
		movedAndTyped(p)
		p.savesInTheDialog()
		p.bar("before the answer", kb7Waits)
		p.release("saveDeviceProfile", 1)
		p.forward(time.Second)
		p.bar("after the answer", undoWaits)
		p.undoes()
		same(t, "after Undo", p.titlesShown(), theSeven)
	})
}

func TestUndoAfterAnOutsideDelete(t *testing.T) {
	without := func(position int) object {
		var left []object
		for _, b := range severalOf() {
			if b["position"] != position {
				left = append(left, b)
			}
		}
		return aProfile("v2", left...)
	}
	each(t, map[string]struct {
		device  string
		profile any
		back    func(*page)
	}{
		"the window stayed":           {"displaypad", "desktop", func(p *page) { p.wake() }},
		"the window went and is back": {"kb7", 0, func(p *page) { p.showsKB7(1) }},
	}, func(t *testing.T, c struct {
		device  string
		profile any
		back    func(*page)
	}) {
		const gone = "Gear - Hail - Lamp - Map - - - - -"
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.deleteAt(1)
		p.sends("copy", []int{0}, c.device, c.profile)
		p.next("deviceProfile", without(1))
		c.back(p)
		same(t, "the buttons", p.titlesShown(), gone)
		p.bar("with the copy", undoWaits)
		var undone []bool
		var titles string
		p.js(`(function (s) { return [!!s.undo(), !!s.undo()]; }(testStores.kb7))`, &undone)
		same(t, "what can be undone", undone, []bool{true, false})
		if c.device != "kb7" {
			p.js(`CommanderButtonDraft.sorted(testStores.kb7.list()).map(function (b) { return b.title; }).join(" ")`, &titles)
			same(t, "the buttons after both", titles, "Gear Hail Lamp Map")
		}
		p.forward(time.Second)
		p.bar("after both", "")
	})
	alongside(t)
	t.Run("what a move needs stays", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.dragWith(withCtrl, at(0), at(8), still)
		p.sends("move", []int{8}, "displaypad", "desktop")
		p.wake()
		same(t, "the source is as it is in its file", p.titlesShown(), theSeven)
		p.undoes()
		same(t, "after one Undo", p.titlesShown(), "Gear Boost Hail - Lamp - Map - Gear - - -")
		p.undoes()
		same(t, "after both", p.titlesShown(), theSeven)
		p.bar("after both", "")
	})
}

func TestUndoOfAPasteFromElsewhere(t *testing.T) {
	alongside(t)
	t.Run("another profile", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		selecting(0, 1)(p)
		p.gridKey("c")
		clicking(keyed("profile:0"))(p)
		p.setFocus(at(0))
		p.gridKey("v")
		p.bar("after Paste", undoWaits)
		p.undoes()
		same(t, "after Undo", p.titlesShown(), theSeven)
		p.bar("after Undo", "")
	})
	t.Run("another device", func(t *testing.T) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		selecting(0, 1)(p)
		p.gridKey("c")
		p.visitTab("displaypad", "displaypad:buttons")
		before := p.titlesShown()
		clicking(at(0))(p)
		p.gridKey("v")
		p.bar("after Paste", undoWaits)
		p.undoes()
		same(t, "after Undo", p.titlesShown(), before)
		p.bar("after Undo", "")
	})
}

func TestUndoWithoutTheSourceProfile(t *testing.T) {
	each(t, map[string]struct{ mode, bar, after string }{
		"move": {"move", kb7Waits, "Gear Boost Hail Gear Lamp - Map - - - - -"},
		"copy": {"copy", undoWaits, theSeven},
	}, func(t *testing.T, c struct{ mode, bar, after string }) {
		p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
		p.sends(c.mode, []int{0}, "kb7", 0)
		p.withoutSpaceTrader()
		same(t, "the profile shown", p.shownProfile(), "profile:0")
		p.bar("without the source", c.bar)
		p.setFocus(at(0))
		p.gridKey("z")
		same(t, "the buttons after Ctrl+Z", p.titlesShown(), c.after)
		same(t, "the profile after Ctrl+Z", p.shownProfile(), "profile:0")
	})
}

func TestUndoWhileAMoveWaits(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
	p.sends("move", []int{0}, "displaypad", "desktop")
	p.next("placeButton", object{"wait": true})
	p.sends("copy", []int{1}, "displaypad", "desktop")
	p.sends("move", []int{2}, "displaypad", "desktop")
	p.undoes()
	same(t, "the first one is back", p.titlesShown(), theSeven)
	p.release("placeButton", 1)
	p.forward(time.Second)
	same(t, "the last one went", p.titlesShown(), "Gear Boost - - Lamp - Map - - - - -")
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.saves()
	if len(saves) != 1 || strings.Count(saves[0], "Gear") != 1 || strings.Count(saves[0], "Boost") != 2 || strings.Count(saves[0], "Hail") != 1 {
		t.Errorf("the saves are %q", saves)
	}
}

func TestLayoutOfUndoAfterSending(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			t.Parallel()
			p := onSeveral(t, bothDevices["KB7"], screen{theme: theme, named: true, before: keepStores})
			p.sends("move", []int{0, 1, 2}, "displaypad", "desktop")
			for _, size := range frameSizes {
				p.resize(size.width, size.height)
				same(t, "Undo", p.visible(barUndo), true)
				p.layout(t, fmt.Sprintf("undo after sending %s %d", theme, size.width))
			}
		})
	}
}

func TestUndoAfterDiscard(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
	p.sends("move", []int{0, 1}, "kb7", 0)
	clicking(saveDiscard)(p)
	same(t, "the other profile", p.titlesShown(), theSeven)
	p.setFocus(at(0))
	p.gridKey("z")
	p.bar("after Discard and Ctrl+Z", "")
	p.showsKB7(1)
	same(t, "the source", p.titlesShown(), theSeven)
	p.bar("on the source", "")
}

func TestUndoOfChangesDuringASave(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{before: keepStores})
	p.deleteAt(0)
	p.next("saveDeviceProfile", object{"wait": true})
	clicking(saveButton)(p)
	p.dragAndDrop(at(1), at(0), still)
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
	same(t, "after the save", p.titlesShown(), "Boost - Hail - Lamp - Map - - - - -")
	p.bar("after the save", undoWaits)
	p.undoes()
	same(t, "after Undo", p.titlesShown(), "- Boost Hail - Lamp - Map - - - - -")
	p.bar("after Undo", "")
}
