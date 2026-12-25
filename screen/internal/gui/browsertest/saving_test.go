// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const (
	saveDiscard = `[data-key="save:discard"]`
	saveKeep    = `[data-key="save:keep"]`
	unsavedGame = "You have unsaved changes in Game profile. / Save / Discard"
	leavingGame = "You have unsaved changes in Game profile. Save or discard them to go on. / Save / Discard / Keep editing"
	savingGame  = "You have unsaved changes in Game profile. / Saving / Discard"
	brightness  = `input[aria-label="Brightness"]`
)

var everySave = []string{"saveBegin", "saveDeviceProfile", "saveDeviceProfiles", "saveDeviceLight", "saveGameProfile", "saveScreen", "saveMouse", "saveDisplayPad", "saveMotherboard", "saveEnd"}

func (p *page) savesAsked() string {
	p.t.Helper()
	var names []string
	for _, c := range p.asked(everySave...) {
		name, _, _ := strings.Cut(c, " ")
		names = append(names, name)
	}
	return strings.Join(names, " ")
}

func (p *page) bar(when, want string) {
	p.t.Helper()
	same(p.t, "the save bar "+when, p.seen().Bar, want)
}

func (p *page) value(selector string) string {
	p.t.Helper()
	var out string
	p.js("document.querySelector("+text(p.t, selector)+").value", &out)
	return out
}

func (p *page) editTwoTabs() {
	p.t.Helper()
	p.click(".bplace:not(.empty)")
	p.forward(time.Second)
	p.write("#bp-title", "X")
	p.forward(time.Second)
	p.bar("after a button changed", "You have unsaved changes in Buttons. / Save / Discard")
	p.click(keyed("tab:lighting"))
	p.forward(time.Second)
	p.setFocus(brightness)
	p.press("Home", 0)
	p.forward(time.Second)
	p.bar("after the lighting changed", "You have unsaved changes in Buttons and Lighting. / Save / Discard")
}

func TestSecondOfTwoTabsFails(t *testing.T) {
	p := open(t, screen{oldButtons: true})
	p.editTwoTabs()
	p.click(keyed("tab:mixer"))
	p.forward(time.Second)
	p.next("saveDeviceLight", object{"file": "save.failed"})
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	got := p.seen()
	same(t, "the calls", p.savesAsked(), "saveBegin saveDeviceProfile saveDeviceLight saveEnd")
	same(t, "the tab", got.Tab, "lighting")
	same(t, "the bar", got.Bar, "You have unsaved changes in Lighting. / Save / Discard")
	same(t, "the errors", got.Errors, []string{"Could not save. The drive is full."})
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "the calls of the next save", p.savesAsked(), "saveBegin saveDeviceLight saveEnd")
	p.bar("after the next save", "")
	same(t, "the errors after the next save", p.seen().Errors, []string{})
}

func TestFirstOfTwoTabsFails(t *testing.T) {
	p := open(t, screen{oldButtons: true})
	p.editTwoTabs()
	p.next("saveDeviceProfile", object{"error": "saveDeviceProfile: something broke"})
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	got := p.seen()
	same(t, "the calls", p.savesAsked(), "saveBegin saveDeviceProfile saveEnd")
	same(t, "the tab", got.Tab, "buttons")
	same(t, "the bar", got.Bar, "You have unsaved changes in Buttons and Lighting. / Save / Discard")
	same(t, "the errors", got.Errors, []string{"Could not save. Something broke."})
}

func TestLeavingWithChanges(t *testing.T) {
	each(t, map[string]struct {
		answer                       string
		page, bar, asked, storedName string
	}{
		"Save":         {saveButton, "updates", "", "saveBegin saveGameProfile saveEnd", "ST"},
		"Discard":      {saveDiscard, "updates", "", "", ""},
		"Keep editing": {saveKeep, "game:profiles/space-trader.toml", unsavedGame, "", ""},
	}, func(t *testing.T, c struct {
		answer                       string
		page, bar, asked, storedName string
	}) {
		p := open(t, screen{})
		p.editShortName("ST")
		p.fromNow()
		p.click(keyed("nav:updates"))
		p.forward(time.Second)
		p.bar("before the answer", leavingGame)
		p.focus("before the answer", "save:all")
		same(t, "the page before the answer", p.seen().Page, "game:profiles/space-trader.toml")
		p.click(c.answer)
		p.forward(time.Second)
		got := p.seen()
		same(t, "the page", got.Page, c.page)
		same(t, "the bar", got.Bar, c.bar)
		same(t, "the saves", p.savesAsked(), c.asked)
		if c.answer == saveKeep {
			same(t, "the name kept", p.value("#gp-short"), "ST")
			return
		}
		p.visitTab(aGame, "")
		same(t, "the name when the page is opened again", p.value("#gp-short"), c.storedName)
	})
}

func TestLeavingWithASaveThatFails(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	p.next("saveGameProfile", object{"file": "save.failed"})
	p.click(keyed("nav:updates"))
	p.forward(time.Second)
	p.click(saveButton)
	p.forward(time.Second)
	got := p.seen()
	same(t, "the page", got.Page, aGame)
	same(t, "the bar", got.Bar, unsavedGame)
	same(t, "the errors", got.Errors, []string{"Could not save. The drive is full."})
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "the page after the next save", p.seen().Page, aGame)
	p.bar("after the next save", "")
}

func (p *page) closeWindow() {
	p.t.Helper()
	p.js(`standIn.emit("__close", null)`, nil)
	p.forward(time.Second)
}

func TestClosingTheWindow(t *testing.T) {
	const saves = "saveBegin saveGameProfile saveEnd"
	each(t, map[string]struct {
		answer, bar, asked, name string
		closes, told             []string
	}{
		"Save":         {saveButton, "", saves, "ST", []string{"__close"}, []string{"__unsaved true", "__unsaved true", "__unsaved false"}},
		"Discard":      {saveDiscard, "", "", "", []string{"__close"}, []string{"__unsaved true", "__unsaved true", "__unsaved false"}},
		"Keep editing": {saveKeep, unsavedGame, "", "ST", nil, []string{"__unsaved true", "__unsaved true"}},
	}, func(t *testing.T, c struct {
		answer, bar, asked, name string
		closes, told             []string
	}) {
		p := open(t, screen{})
		p.fromNow()
		p.editShortName("ST")
		p.closeWindow()
		p.bar("after the click on the close button", leavingGame)
		p.focus("after the click on the close button", "save:all")
		same(t, "closed before the answer", p.asked("__close"), []string{})
		clicking(c.answer)(p)
		p.bar("after the answer", c.bar)
		same(t, "the saves", p.savesAsked(), c.asked)
		same(t, "the page", p.seen().Page, aGame)
		same(t, "the short name", p.value("#gp-short"), c.name)
		same(t, "closed after the answer", p.asked("__close"), c.closes)
		same(t, "what the window was told", p.asked("__unsaved"), c.told)
	})
}

func TestClosingTheWindowWithASaveThatFails(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	p.next("saveGameProfile", object{"file": "save.failed"})
	p.closeWindow()
	clicking(saveButton)(p)
	same(t, "closed after the failed save", p.asked("__close"), []string{})
	p.bar("after the failed save", unsavedGame)
	same(t, "the errors", p.seen().Errors, []string{"Could not save. The drive is full."})
	p.closeWindow()
	clicking(saveButton)(p)
	same(t, "closed after the next save", p.asked("__close"), []string{"__close"})
}

func TestClosingTheWindowWithNothingChanged(t *testing.T) {
	p := open(t, screen{})
	same(t, "what the window was told", p.asked("__unsaved"), []string{})
	p.closeWindow()
	same(t, "closed", p.asked("__close"), []string{"__close"})
}

func TestAnotherRowWhileItSaves(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	p.next("saveGameProfile", object{"wait": true})
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	p.bar("during the save", savingGame)
	p.click(saveButton)
	p.click(saveDiscard)
	p.click(keyed("nav:updates"))
	p.forward(time.Second)
	got := p.seen()
	same(t, "the page during the save", got.Page, aGame)
	same(t, "the bar after the click", got.Bar, "You have unsaved changes in Game profile. Save or discard them to go on. / Saving / Discard / Keep editing")
	p.release("saveGameProfile", 1)
	p.forward(time.Second)
	same(t, "the page after the save", p.seen().Page, aGame)
	p.bar("after the save", "")
	same(t, "the calls", p.savesAsked(), "saveBegin saveGameProfile saveEnd")
	p.click(keyed("nav:updates"))
	p.forward(time.Second)
	same(t, "the page after another click", p.seen().Page, "updates")
}

func TestStateDuringASave(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	p.next("saveGameProfile", object{"wait": true})
	p.click(saveButton)
	p.forward(time.Second)
	p.become("owed")
	p.forward(time.Second)
	p.bar("after the state", savingGame)
	same(t, "the name after the state", p.value("#gp-short"), "ST")
	p.release("saveGameProfile", 1)
	p.forward(time.Second)
	p.bar("after the save", "")
	same(t, "the name after the save", p.value("#gp-short"), "ST")
}

func TestNewGameProfileGetsItsID(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("new", "")
	p.write("#gp-name", "Night Race 2")
	p.forward(time.Second)
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	var sent struct {
		ID, Name, Program string
		KB7               *int
	}
	asked := p.asked("saveGameProfile")
	if len(asked) != 1 {
		t.Fatalf("the saves are %q", asked)
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(asked[0], "saveGameProfile ")), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.ID != "" || sent.Name != "Night Race 2" || sent.KB7 == nil || *sent.KB7 != 3 {
		t.Errorf("the save has %s", asked[0])
	}
	got := p.seen()
	same(t, "the page", got.Page, "game:profiles/night-race-2.toml")
	same(t, "the bar", got.Bar, "")
	same(t, "the heading", p.say("h1"), "Night Race 2")
	p.fromNow()
	p.write("#gp-short", "NR")
	p.forward(time.Second)
	p.click(saveButton)
	p.forward(time.Second)
	if asked := p.asked("saveGameProfile"); len(asked) != 1 || !strings.Contains(asked[0], `"id":"profiles/night-race-2.toml"`) {
		t.Errorf("the next saves are %q", asked)
	}
}

func TestCtrlS(t *testing.T) {
	const saves = "saveBegin saveGameProfile saveEnd"
	each(t, map[string]struct {
		before      func(*page)
		asked, says string
	}{
		"on the page":   {func(*page) {}, saves, ""},
		"with no edits": {func(p *page) { p.click(saveDiscard); p.forward(time.Second) }, "", ""},
		"behind the work dialog": {func(p *page) {
			p.become("applying")
			p.forward(time.Second)
		}, "", atWork},
		"behind a failed save": {func(p *page) { p.become("not saved") }, "", notSaved},
		"with a question open": {func(p *page) {
			p.click(".gacts .danger")
			p.forward(time.Second)
		}, saves, "Delete Space Trader? It's removed from Commander and from every device. / Also delete its files from the disk / If you leave this off, its files stay on the disk, and you can load the game profile again from New. / Delete / Keep"},
	}, func(t *testing.T, c struct {
		before      func(*page)
		asked, says string
	}) {
		p := open(t, screen{})
		p.editShortName("ST")
		c.before(p)
		p.fromNow()
		p.press("s", withCtrl)
		p.forward(time.Second)
		same(t, "the calls", p.savesAsked(), c.asked)
		p.dialog("after Ctrl+S", c.says)
	})
}

func TestDeviceWithChangesGoesAway(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:screen")
	p.setFocus("#dp-bright")
	p.press("Home", 0)
	p.forward(time.Second)
	p.bar("after the change", "You have unsaved changes in DisplayPad. / Save / Discard")
	p.become("without pad")
	p.forward(time.Second)
	got := p.seen()
	same(t, "the page without the DisplayPad", got.Page, "kb7")
	same(t, "the bar without the DisplayPad", got.Bar, "You have unsaved changes in DisplayPad. / Save / Discard")
	p.become(calm)
	p.forward(time.Second)
	same(t, "the page with the DisplayPad back", p.seen().Page, "kb7")
	p.fromNow()
	p.click(saveButton)
	p.forward(time.Second)
	same(t, "the calls", p.savesAsked(), "saveBegin saveDisplayPad saveEnd")
	p.bar("after the save", "")
}
