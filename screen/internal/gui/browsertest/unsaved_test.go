// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	oldButton    = ".bplace:not(.empty)"
	copyTo       = ".bsel-acts [aria-haspopup=dialog]:nth-of-type(1)"
	moveTo       = ".bsel-acts [aria-haspopup=dialog]:nth-of-type(2)"
	buttonTitle  = "#bp-title"
	waitsButtons = "You have unsaved changes in Buttons. / Save / Discard"
)

func (p *page) send(from string, device, profile int) {
	p.t.Helper()
	p.setFocus(from)
	p.press("Enter", 0)
	p.forward(time.Second)
	for _, list := range []struct {
		id   string
		down int
	}{{"#bp-dlg-device", device}, {"#bp-dlg-game", profile}} {
		p.setFocus(list.id)
		for range list.down {
			p.press("ArrowDown", 0)
		}
	}
	p.click(dialogGo)
	p.forward(time.Second)
	p.dialog("after the choice", "")
}

func (p *page) editTitle(add string) string {
	p.t.Helper()
	before := p.value(buttonTitle)
	p.write(buttonTitle, add)
	p.forward(time.Second)
	after := p.value(buttonTitle)
	if after == before {
		p.t.Fatalf("the title is still %q", before)
	}
	return after
}

func (p *page) addProfile() {
	p.t.Helper()
	p.click(keyed("profile:new"))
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
	each(t, map[string]struct {
		open func(*page)
		call string
	}{
		"take a game profile off": {func(p *page) {
			p.editShortName("ST")
			clicking(keyed("nav:game:profiles/deep-dive.toml"), ".gplace button.bsmall")(p)
		}, "saveGameProfile"},
		"delete a KB7 profile": {func(p *page) {
			p.addProfile()
			clicking(keyed("tab:buttons"), oldButton)(p)
			p.editTitle("X")
			clicking(keyed("profile:1"), keyed("tab:profile"), ".pacts .danger")(p)
		}, "deleteProfile"},
		"copy a button": {func(p *page) {
			clicking(oldButton)(p)
			p.editTitle("X")
			clicking(keyed("profile:0"))(p)
			p.setFocus(copyTo)
			p.press("Enter", 0)
			p.forward(time.Second)
		}, "placeButton"},
	}, func(t *testing.T, c struct {
		open func(*page)
		call string
	}) {
		p := open(t, screen{oldButtons: c.call != "saveGameProfile"})
		c.open(p)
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
		same(t, "the calls for a profile the question was not about", p.asked(c.call), []string{})
	})
}

func TestDeleteAProfileWithOtherChangesWaiting(t *testing.T) {
	each(t, map[string]func(*page){
		"a copy to the DisplayPad": func(p *page) {
			p.click(keyed("tab:buttons"))
			p.forward(time.Second)
			p.click(oldButton)
			p.forward(time.Second)
			p.send(copyTo, 1, 0)
		},
		"another profile's button": func(p *page) {
			p.click(keyed("profile:1"))
			p.forward(time.Second)
			p.click(keyed("tab:buttons"))
			p.forward(time.Second)
			p.click(".bplace:nth-child(2)")
			p.forward(time.Second)
			p.editTitle("X")
			p.click(".bplace:nth-child(1)")
			p.forward(time.Second)
			p.send(moveTo, 0, 2)
			same(p.t, "the profile after the move", p.say(`.chip[aria-pressed="true"] .name`), "Profile 4")
		},
	}, func(t *testing.T, change func(*page)) {
		p := open(t, screen{oldButtons: true})
		p.addProfile()
		change(p)
		p.bar("before the delete", waitsButtons)
		p.fromNow()
		p.click(keyed("tab:profile"))
		p.forward(time.Second)
		p.click(".pacts .danger")
		p.forward(time.Second)
		p.click(dialogGo)
		p.forward(time.Second)
		if got := p.asked("deleteProfile"); len(got) != 1 || !strings.Contains(got[0], `"profile":3`) {
			t.Fatalf("the deletes are %q", got)
		}
		if p.savesAsked() == "" {
			p.bar("after the delete, with nothing saved", waitsButtons)
		}
	})
}

func TestDeleteAProfileThatWaitsForAButtonOnTheDisplayPad(t *testing.T) {
	p := open(t, screen{oldButtons: true})
	p.addProfile()
	clicking(keyed("tab:buttons"), oldButton)(p)
	p.send(copyTo, 1, 4)
	p.send(copyTo, 1, 0)
	clicking(keyed("tab:profile"), ".pacts .danger", dialogGo)(p)
	p.bar("after the delete", waitsButtons)
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.asked("saveDeviceProfiles")
	if len(saves) != 1 || !strings.Contains(saves[0], `{"sides":[{"device":"displaypad","profile":"desktop",`) || strings.Count(saves[0], `"device"`) != 1 {
		t.Errorf("the saves after the delete are %q", saves)
	}
}

func TestEditWhileAButtonIsPlaced(t *testing.T) {
	each(t, map[string]string{"copy": copyTo, "move": moveTo}, func(t *testing.T, how string) {
		p := open(t, screen{oldButtons: true})
		p.click(oldButton)
		p.forward(time.Second)
		p.next("placeButton", object{"wait": true, "early": true})
		p.send(how, 1, 0)
		p.click(".bplace:nth-child(2)")
		p.forward(time.Second)
		title := p.editTitle("X")
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.click(".bplace:nth-child(3)")
		p.forward(time.Second)
		p.click(".bplace:nth-child(2)")
		p.forward(time.Second)
		same(t, "the title typed meanwhile", p.value(buttonTitle), title)
	})
}

func TestBarWhileAButtonIsPlaced(t *testing.T) {
	each(t, map[string]struct{ answer, saved, bar, title string }{
		"Save":    {saveButton, "saveBegin saveDeviceProfiles saveEnd", "", "HornX"},
		"Discard": {saveDiscard, "", "", "Horn"},
	}, func(t *testing.T, c struct{ answer, saved, bar, title string }) {
		p := open(t, screen{oldButtons: true})
		clicking(".bplace:nth-child(2)")(p)
		p.editTitle("X")
		clicking(oldButton)(p)
		p.next("placeButton", object{"wait": true, "early": true})
		p.send(copyTo, 1, 0)
		p.fromNow()
		clicking(c.answer)(p)
		p.release("placeButton", 1)
		p.forward(time.Second)
		same(t, "the saves", p.savesAsked(), c.saved)
		p.bar("in the end", c.bar)
		clicking(".bplace:nth-child(2)")(p)
		same(t, "the title in the end", p.value(buttonTitle), c.title)
	})
}

func TestDraggedWhileItIsMoved(t *testing.T) {
	p := open(t, screen{oldButtons: true})
	clicking(oldButton)(p)
	title := p.value(buttonTitle)
	p.next("placeButton", object{"wait": true, "early": true})
	p.send(moveTo, 1, 0)
	p.dragAndDrop(".bplace:nth-child(1)", ".bplace:nth-child(2)", func() {})
	p.forward(time.Second)
	p.release("placeButton", 1)
	p.forward(time.Second)
	clicking(".bplace:nth-child(1)")(p)
	if got := p.value(buttonTitle); got == title {
		t.Errorf("%s is still there after it moved away", got)
	}
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.asked("saveDeviceProfiles")
	if len(saves) != 1 || strings.Count(saves[0], `"title":"`+title+`"`) != 1 {
		t.Errorf("%s has to be saved once: %q", title, saves)
	}
}

func TestEditDuringASaveOfAScreen(t *testing.T) {
	each(t, map[string]struct{ page, tab, field, call, bar string }{
		"KB7 timeout":           {"kb7", "screen", "#sc-off", "saveScreen", "You have unsaved changes in Screen. / Save / Discard"},
		"DisplayPad brightness": {"displaypad", "displaypad:screen", "#dp-bright", "saveDisplayPad", "You have unsaved changes in DisplayPad. / Save / Discard"},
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
		"buttons": {"deviceProfile", buttonTitle, func(p *page) {
			p.click(oldButton)
		}, func(p *page) { p.write(buttonTitle, "X") }},
		"lighting": {"deviceLight", brightness, func(p *page) {
			p.click(keyed("tab:lighting"))
		}, func(p *page) { p.setFocus(brightness); p.press("Home", 0) }},
	}, func(t *testing.T, c struct {
		read, field string
		open        func(*page)
		edit        func(*page)
	}) {
		p := open(t, screen{oldButtons: c.read == "deviceProfile"})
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
		"buttons":      {"deviceProfile", clicking(oldButton), func(p *page, _ string) { p.write(buttonTitle, "X") }},
		"lighting":     {"deviceLight", clicking(keyed("tab:lighting")), func(p *page, key string) { p.setFocus(brightness); p.press(key, 0) }},
	}, func(t *testing.T, c struct {
		read string
		open func(*page)
		edit func(p *page, key string)
	}) {
		p := open(t, screen{oldButtons: c.read == "deviceProfile"})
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

func TestOlderReadOfAKB7ProfileAnswersLast(t *testing.T) {
	const duplicate = `document.querySelector(".pacts .btn").getAttribute("aria-disabled") === "true"`
	p := open(t, screen{})
	clicking(keyed("tab:profile"))(p)
	p.next("profileInfo", object{"wait": true})
	p.become("saved")
	p.forward(time.Second)
	p.next("profileInfo", object{"change": object{"canDuplicate": false}})
	p.become(calm)
	p.forward(time.Second)
	var full bool
	if p.js(duplicate, &full); !full {
		t.Fatal("Duplicate is offered with every place in use")
	}
	p.release("profileInfo", 1)
	p.forward(time.Second)
	if p.js(duplicate, &full); !full {
		t.Error("the older read offers Duplicate again")
	}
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

const locked = `deviceProfile: open C:\Example\Commander\devices\kb7\profiles\desktop.toml: The process cannot access the file because it is being used by another process.`

func TestMovedToAProfileThatDoesNotLoad(t *testing.T) {
	each(t, map[string]string{"Save": saveButton, "Discard": saveDiscard}, func(t *testing.T, answer string) {
		p := open(t, screen{oldButtons: true})
		p.click(oldButton)
		p.forward(time.Second)
		p.next("deviceProfile", object{"error": locked})
		p.send(moveTo, 0, 0)
		same(t, "the profile after the move", p.say(`.chip[aria-pressed="true"] .name`), "Desktop")
		if got := p.seen().Errors; !slices.ContainsFunc(got, func(e string) bool { return strings.HasPrefix(e, "Could not read this profile.") }) {
			t.Fatalf("the errors after the move are %q", got)
		}
		p.bar("after the move", waitsButtons)
		p.fromNow()
		p.click(answer)
		p.forward(time.Second)
		p.bar("after the click", "")
		if saves := p.savesAsked(); (answer == saveButton) != strings.Contains(saves, "saveDeviceProfile") {
			t.Errorf("the saves are %q", saves)
		}
	})
}

func TestLightingEditedWhileAProfileIsMade(t *testing.T) {
	const waits = "You have unsaved changes in Lighting. / Save / Discard"
	each(t, map[string]struct {
		call string
		make func(*page)
	}{
		"Duplicate":     {"duplicateProfile", clicking(keyed("tab:profile"), ".pacts .btn")},
		"Add a profile": {"newProfile", clicking(keyed("profile:new"))},
	}, func(t *testing.T, c struct {
		call string
		make func(*page)
	}) {
		p := open(t, screen{})
		p.next(c.call, object{"wait": true})
		c.make(p)
		clicking(keyed("tab:lighting"))(p)
		p.setFocus(brightness)
		p.press("Home", 0)
		p.forward(time.Second)
		p.bar("before the answer", waits)
		p.release(c.call, 1)
		p.forward(time.Second)
		p.bar("after the answer", waits)
		same(t, "the tab after the answer", p.seen().Tab, "lighting")
		same(t, "the profile after the answer", p.say(`.chip[aria-pressed="true"] .name`), "Space Trader")
		same(t, "the brightness after the answer", p.value(brightness), "0")
		if !strings.Contains(p.say("#main"), "Profile 4") {
			t.Error("the new profile is not in the row")
		}
		clicking(keyed("tab:profile"))(p)
		if said := p.say("#main"); strings.Contains(said, "This is a copy of") {
			t.Errorf("the profile that was copied is called the copy: %s", said)
		}
	})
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
	p.bar("after the answer", unsavedGame)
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

func TestPickedForAButtonThatMoves(t *testing.T) {
	const second, third = ".bplace:nth-child(2)", ".bplace:nth-child(3)"
	swap := func(p *page) {
		p.dragAndDrop(second, third, func() {})
		p.forward(time.Second)
	}
	swapBack := func(p *page) {
		p.dragAndDrop(third, second, func() {})
		p.forward(time.Second)
	}
	each(t, map[string]struct {
		pick, call, button, path string
		then                     func(*page)
		want                     int
	}{
		"symbol":                  {"__pickPicture", "importPicture", "Choose symbol", "media/pictures/example.png", swap, 1},
		"picture":                 {"__pickPicture", "importPicture", "Choose picture", "media/pictures/example.png", swap, 1},
		"font":                    {"__pickFont", "importFont", "Choose font", "media/fonts/example.ttf", swap, 1},
		"symbol, then Discard":    {"__pickPicture", "importPicture", "Choose symbol", "media/pictures/example.png", func(p *page) { swap(p); clicking(saveDiscard)(p) }, 0},
		"symbol, then moved away": {"__pickPicture", "importPicture", "Choose symbol", "media/pictures/example.png", func(p *page) { p.send(moveTo, 1, 0); swapBack(p) }, 0},
	}, func(t *testing.T, c struct {
		pick, call, button, path string
		then                     func(*page)
		want                     int
	}) {
		p := open(t, screen{oldButtons: true})
		clicking(second)(p)
		title := p.editTitle("Y")
		clicking(saveButton)(p)
		p.next(c.pick, object{"change": object{"path": `C:\Example\example`}})
		p.next(c.call, object{"wait": true})
		p.js(`Array.from(document.querySelectorAll(".bdock button")).filter(function (b) { return b.textContent === `+text(t, c.button)+`; })[0].click()`, nil)
		p.forward(time.Second)
		c.then(p)
		p.release(c.call, 1)
		p.forward(time.Second)
		if !p.saved() {
			p.fromNow()
			clicking(saveButton)(p)
		}
		with, got := 0, p.asked("saveDeviceProfile", "saveDeviceProfiles")
		for _, save := range got {
			for _, b := range strings.Split(save, `"page"`) {
				if !strings.Contains(b, c.path) {
					continue
				}
				with++
				if !strings.Contains(b, `"title":"`+title+`"`) {
					t.Errorf("it is on another button than %s: %s", title, b)
				}
			}
		}
		if with != c.want {
			t.Errorf("%d buttons have it, want %d: %q", with, c.want, got)
		}
		same(t, "what is busy in the end", p.seen().Busy, []string{})
	})
}
