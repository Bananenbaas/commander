// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestSaveBarNamesWhatIsOnTheScreen, TestGameProfileThatChangedAtEveryRead)
}

func TestSaveBarNamesWhatIsOnTheScreen(t *testing.T) {
	alongside(t)
	const start, end = "You have unsaved changes in ", ". / Save / Discard"
	t.Run("two tabs of the DisplayPad", func(t *testing.T) {
		p := open(t, screen{width: 1150, height: 950})
		p.visitTab("displaypad", "displaypad:screen")
		p.nudge(keyed("displaypad:brightness"))
		p.bar("after the brightness", start+"Screen"+end)
		p.click(keyed("tab:displaypad:buttons"))
		p.forward(time.Second)
		p.deleteAt(1)
		p.bar("after a button too", start+"Buttons and Screen. / Undo / Save / Discard")
	})
	t.Run("three tabs of the G703", func(t *testing.T) {
		p := open(t, screen{width: 1150, height: 950})
		p.visitTab("g703", "g703:pointer")
		p.click(keyed("mp:default:0"))
		p.forward(time.Second)
		p.bar("after the DPI", start+"Sensitivity"+end)
		p.click(keyed("tab:g703:lighting"))
		p.forward(time.Second)
		p.nudge("#main .brange")
		p.forward(time.Second)
		p.bar("after the lighting too", start+"Lighting and Sensitivity"+end)
		p.click(keyed("tab:g703:buttons"))
		p.forward(time.Second)
		p.click(".mpbtncard .seg button:nth-child(4)")
		p.forward(time.Second)
		p.bar("after a button too", start+"Buttons, Lighting, and Sensitivity"+end)
	})
	t.Run("a new game profile", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab("new", "")
		p.write("#gp-name", "Racer")
		p.forward(time.Second)
		p.bar("after the name", start+"New game profile"+end)
	})
	t.Run("the default profile", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab("desktop", "")
		p.write("#gp-name", "s")
		p.forward(time.Second)
		p.bar("after the name", start+"Desktop"+end)
	})
}

func (p *page) addProfile() {
	p.t.Helper()
	clicking(chip(4), useIt)(p)
	p.forward(time.Second)
	same(p.t, "the new profile", p.say(`.chip[aria-pressed="true"] .name`), "Profile 4")
}

func TestDeleteAfterTheGameProfileChanged(t *testing.T) {
	each(t, map[string]struct {
		files bool
	}{"files kept": {false}, "files deleted": {true}}, func(t *testing.T, c struct{ files bool }) {
		p := open(t, screen{})
		p.editShortName("ST")
		p.click(keyed("nav:game:profiles/deep-dive.toml"))
		p.forward(time.Second)
		p.bar("before the answer", leavingGame)
		p.click(".gacts .danger")
		p.forward(time.Second)
		p.press("s", withCtrl)
		p.forward(time.Second)
		if !strings.HasPrefix(p.seen().dialog(), "Delete Space Trader?") {
			return
		}
		if c.files {
			p.click("dialog[open] input[type=checkbox]")
		}
		p.fromNow()
		p.click(dialogGo)
		p.forward(time.Second)
		for _, asked := range p.asked("deleteGameProfile") {
			if !strings.Contains(asked, `"id":"profiles/space-trader.toml"`) {
				t.Errorf("the question was about Space Trader, and Delete sent %s", asked)
			}
		}
	})
}

func TestQuestionAfterTheProfileChanged(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	clicking(keyed("nav:game:profiles/deep-dive.toml"), ".gplace button.bsmall")(p)
	if p.seen().dialog() == "" {
		t.Fatal("no question opened")
	}
	p.press("s", withCtrl)
	p.forward(time.Second)
	if !p.saved() {
		t.Fatal("Ctrl+S did not save")
	}
	p.fromNow()
	if p.seen().dialog() != "" {
		p.click("dialog[open] button:not(:disabled)")
		p.forward(time.Second)
	}
	same(t, "the calls for a profile the question was not about", p.asked("saveGameProfile"), []string{})
}

func TestDeleteAProfileWithOtherChangesWaiting(t *testing.T) {
	each(t, map[string]func(*page){
		"a copy to the DisplayPad": func(p *page) {
			clicking(keyed("tab:buttons"))(p)
			p.sendsToThePad(copyButton, 5, nil)
		},
		"another profile's button": func(p *page) {
			clicking(keyed("profile:1"), keyed("tab:buttons"))(p)
			p.deleteAt(1)
			clicking(at(0), moveButton)(p)
			p.pick(targetGame, 2)
			clicking(goal(8))(p)
			same(p.t, "the profile after the move", p.say(`.chip[aria-pressed="true"] .name`), "Profile 4")
		},
	}, func(t *testing.T, change func(*page)) {
		p := open(t, screen{})
		p.addProfile()
		change(p)
		p.bar("before the delete", undoWaits)
		p.fromNow()
		clicking(keyed("nav:game:profiles/profile-4.toml"))(p)
		same(t, "the page while the changes wait", p.seen().Page, "kb7")
		clicking(saveButton, ".gacts .danger", dialogGo)(p)
		if saves := p.savesAsked(); !strings.Contains(saves, "saveDeviceProfile") {
			t.Errorf("the saves are %q", saves)
		}
		if got := p.asked("deleteGameProfile"); len(got) != 1 || !strings.Contains(got[0], `"id":"profiles/profile-4.toml"`) {
			t.Fatalf("the deletes are %q", got)
		}
	})
}

func TestEditDuringASaveOfAScreen(t *testing.T) {
	each(t, map[string]struct{ page, tab, field, call, bar string }{
		"KB7 timeout":           {"kb7", "screen", "#sc-off", "saveScreen", "You have unsaved changes in Screen. / Save / Discard"},
		"DisplayPad brightness": {"displaypad", "displaypad:screen", "#dp-bright", "saveDisplayPad", "You have unsaved changes in Screen. / Save / Discard"},
	}, func(t *testing.T, c struct{ page, tab, field, call, bar string }) {
		p := open(t, screen{})
		if c.page != "kb7" {
			p.visitTab(c.page, "")
		}
		p.click(keyed("tab:" + c.tab))
		p.forward(time.Second)
		p.setFocus(c.field)
		p.press("ArrowDown", 0)
		p.forward(time.Second)
		p.bar("after the first change", c.bar)
		p.next(c.call, object{"wait": true})
		p.click(saveButton)
		p.forward(time.Second)
		p.setFocus(c.field)
		first := p.value(c.field)
		p.press("ArrowDown", 0)
		p.forward(time.Second)
		second := p.value(c.field)
		if second == first {
			t.Fatalf("the field is still %s", first)
		}
		p.release(c.call, 1)
		p.setFocus(keyed("tab:" + c.tab))
		p.forward(time.Second)
		same(t, "the value chosen during the save", p.value(c.field), second)
		p.bar("after the save of the first value", c.bar)
	})
}

func TestOlderReadAnswersLast(t *testing.T) {
	each(t, map[string]struct {
		read, field string
		open        func(*page)
		edit        func(*page)
	}{
		"game profile": {"gameProfile", "#gp-short", func(p *page) { p.visitTab(aGame, "") }, func(p *page) { p.write("#gp-short", "ST") }},
		"lighting": {"deviceLight", brightness, func(p *page) {
			p.click(keyed("tab:lighting"))
		}, func(p *page) { p.setFocus(brightness); p.press("Home", 0) }},
	}, func(t *testing.T, c struct {
		read, field string
		open        func(*page)
		edit        func(*page)
	}) {
		p := open(t, screen{})
		c.open(p)
		p.forward(time.Second)
		p.next(c.read, object{"wait": true, "early": true})
		p.become("saved")
		p.forward(time.Second)
		before := p.value(c.field)
		c.edit(p)
		p.forward(time.Second)
		saved := p.value(c.field)
		if saved == before {
			t.Fatalf("the field is still %q", before)
		}
		p.click(saveButton)
		p.forward(time.Second)
		p.bar("after the save", "")
		same(t, "the value after the save", p.value(c.field), saved)
		p.release(c.read, 1)
		p.setFocus(keyed("nav:new"))
		p.forward(time.Second)
		same(t, "the value after the older read answered", p.value(c.field), saved)
	})
}

func TestOlderReadAnswersDuringTheNextEdit(t *testing.T) {
	each(t, map[string]struct {
		read string
		open func(*page)
		edit func(p *page, key string)
	}{
		"game profile": {"gameProfile", func(p *page) { p.visitTab(aGame, "") }, func(p *page, _ string) { p.write("#gp-short", "ST") }},
		"lighting":     {"deviceLight", clicking(keyed("tab:lighting")), func(p *page, key string) { p.setFocus(brightness); p.press(key, 0) }},
	}, func(t *testing.T, c struct {
		read string
		open func(*page)
		edit func(p *page, key string)
	}) {
		p := open(t, screen{})
		c.open(p)
		p.forward(time.Second)
		c.edit(p, "Home")
		p.forward(time.Second)
		p.next(c.read, object{"wait": true, "early": true})
		p.become("saved")
		p.forward(time.Second)
		clicking(saveButton)(p)
		c.edit(p, "ArrowUp")
		p.forward(time.Second)
		if p.saved() {
			t.Fatal("the next edit does not show as unsaved")
		}
		p.release(c.read, 1)
		p.forward(time.Second)
		if said := p.say("#main"); strings.Contains(said, "changed outside Commander") {
			t.Errorf("the window takes its own save for a change from outside: %s", said)
		}
	})
}

func TestGameProfileThatChangedAtEveryRead(t *testing.T) {
	const outside = "This game profile was changed outside Commander since you opened it. Select Save to keep your version, or Discard to load the outside changes."
	each(t, map[string]struct {
		page, field string
		first, next object
		says        bool
	}{
		"and then stays still":            {aGame, "#gp-short", object{"version": ""}, object{"version": "g2", "name": "Theirs"}, true},
		"and still changes":               {aGame, "#gp-short", object{"version": "g1"}, object{"version": "", "name": "Theirs"}, true},
		"never, for one that is not made": {"new", "#gp-name", object{"version": ""}, object{"version": ""}, false},
	}, func(t *testing.T, c struct {
		page, field string
		first, next object
		says        bool
	}) {
		p := open(t, screen{})
		p.next("gameProfile", object{"change": c.first})
		p.visitTab(c.page, "")
		p.write(c.field, "ST")
		p.next("gameProfile", object{"change": c.next})
		p.wake()
		if said := p.say("#main"); strings.Contains(said, outside) != c.says {
			t.Errorf("the page says %q, want the line about the change: %v", said, c.says)
		}
	})
}

func TestEditDuringTheSaveBeforeLeaving(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	clicking(keyed("nav:updates"))(p)
	p.next("saveGameProfile", object{"wait": true})
	clicking(saveButton)(p)
	p.write("#gp-short", "AR")
	p.forward(time.Second)
	p.release("saveGameProfile", 1)
	p.forward(time.Second)
	same(t, "the page after the save", p.seen().Page, aGame)
	same(t, "the short name after the save", p.value("#gp-short"), "STAR")
	p.bar("after the save", leavingGame)
	p.fromNow()
	clicking(saveButton)(p)
	same(t, "the page after the next save", p.seen().Page, "updates")
	if saves := p.asked("saveGameProfile"); len(saves) != 1 || !strings.Contains(saves[0], `"shortName":"STAR"`) {
		t.Errorf("the next saves are %q", saves)
	}
}

func TestLightingEditedWhileAProfileIsMade(t *testing.T) {
	const waits = "You have unsaved changes in Lighting. / Save / Discard"
	p := open(t, screen{})
	p.next("newProfile", object{"wait": true})
	clicking(chip(4), useIt, chip(2), keyed("tab:lighting"))(p)
	p.setFocus(brightness)
	p.press("Home", 0)
	p.forward(time.Second)
	p.bar("before the answer", waits)
	p.release("newProfile", 1)
	p.forward(time.Second)
	p.bar("after the answer", waits)
	same(t, "the tab after the answer", p.seen().Tab, "lighting")
	same(t, "the profile after the answer", p.say(`.chip[aria-pressed="true"] .name`), "Space Trader")
	same(t, "the brightness after the answer", p.value(brightness), "0")
	if !strings.Contains(p.say("#main"), "Profile 4") {
		t.Error("the new profile is not in the row")
	}
}

func TestTypedWhileAKeptGameProfileLoads(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("new", "")
	p.next("loadGameProfile", object{"wait": true})
	clicking(`[data-kept="night-race"]`)(p)
	p.write("#gp-name", "My new game")
	p.forward(time.Second)
	p.release("loadGameProfile", 1)
	p.forward(time.Second)
	same(t, "the page after the answer", p.seen().Page, "new")
	same(t, "the name after the answer", p.value("#gp-name"), "My new game")
	p.bar("after the answer", "You have unsaved changes in New game profile. / Save / Discard")
	if !slices.Contains(p.seen().Nav, "nav:game:profiles/night-race.toml") && !slices.Contains(p.seen().Nav, "game:profiles/night-race.toml") {
		t.Errorf("the sidebar has %q", p.seen().Nav)
	}
	var kept int
	if p.js(`document.querySelectorAll("[data-kept]").length`, &kept); kept != 0 {
		t.Error("the game profile that was put back is still offered")
	}
}

func TestTypedWhileItBecomesTheDefaultProfile(t *testing.T) {
	p := open(t, screen{})
	p.visitTab(aGame, "")
	p.next("setDefaultProfile", object{"wait": true})
	clicking(".gacts .bsmall:not(.danger)", dialogGo)(p)
	p.write("#gp-short", "ST")
	p.forward(time.Second)
	p.release("setDefaultProfile", 1)
	p.forward(time.Second)
	same(t, "the page after the answer", p.seen().Page, "desktop")
	same(t, "the short name after the answer", p.value("#gp-short"), "ST")
	p.bar("after the answer", unsavedGame)
	p.fromNow()
	clicking(saveButton)(p)
	p.bar("after the save", "")
	if saves := p.asked("saveGameProfile"); len(saves) != 1 || !strings.Contains(saves[0], `"id":"desktop"`) || !strings.Contains(saves[0], `"shortName":"ST"`) || !strings.Contains(saves[0], `"program":""`) {
		t.Errorf("the saves are %q", saves)
	}
}
