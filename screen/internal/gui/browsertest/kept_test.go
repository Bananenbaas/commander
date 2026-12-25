// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestRestoreThatIsRefused, TestRestoreTakesThePlaceOfANewGameProfile, TestPlaceTakenWhileANewGameProfileIsSaved, TestFocusAfterAGameProfileGoes, TestFocusAfterRename, TestChoiceMadeWhileASaveEnds, TestAnotherProfileWhileOneIsAdded,
	)
}

const keptGame = `[data-kept="night-race"]`

func TestRestoreThatIsRefused(t *testing.T) {
	const why = "Could not restore. The drive is full."
	each(t, map[string]object{
		"refused":  {"file": "save.failed"},
		"an error": {"error": "loadGameProfile: the drive is full"},
	}, func(t *testing.T, plan object) {
		p := open(t, screen{})
		p.visitTab("new", "")
		p.next("loadGameProfile", plan)
		p.next("keptGameProfiles", object{"after": 400})
		clicking(keptGame)(p)
		same(t, "the errors", p.seen().Errors, []string{why})
		same(t, "it is read out", p.attribute(".gedit .section:last-child .error", "role"), "status")
		same(t, "the page", p.seen().Page, "new")
		clicking(keptGame)(p)
		same(t, "the page after another try", p.seen().Page, "game:profiles/night-race.toml")
	})
	t.Run("and the list can't be read after it", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab("new", "")
		p.next("loadGameProfile", object{"file": "save.failed"})
		p.next("keptGameProfiles", object{"error": "keptGameProfiles: something broke"})
		clicking(keptGame)(p)
		same(t, "the errors", p.seen().Errors, []string{why})
	})
}

func TestRestoreTakesThePlaceOfANewGameProfile(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("new", "")
	p.next("loadGameProfile", object{"wait": true})
	clicking(keptGame)(p)
	p.write("#gp-name", "My new game")
	p.js(`document.getElementById("gp-program").selectedIndex = 1, document.getElementById("gp-program").dispatchEvent(new Event("change")), 0`, nil)
	p.forward(time.Second)
	p.release("loadGameProfile", 1)
	p.js("chrome.webview.postMessage(JSON.stringify({ id: 99999, call: \"newProfile\", args: {} })), 0", nil)
	p.forward(time.Second)
	p.fromNow()
	clicking(saveButton)(p)
	saves := p.asked("saveGameProfile")
	if len(saves) != 1 || !strings.Contains(saves[0], `"kb7":4`) {
		t.Errorf("the saves are %q, want one at a place that is free", saves)
	}
}

func TestPlaceTakenWhileANewGameProfileIsSaved(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("new", "")
	p.write("#gp-name", "My new game")
	p.next("saveGameProfile", object{"wait": true, "file": "save.failed"})
	p.fromNow()
	clicking(saveButton)(p)
	p.js("chrome.webview.postMessage(JSON.stringify({ id: 99999, call: \"newProfile\", args: {} })), 0", nil)
	p.forward(time.Second)
	p.release("saveGameProfile", 1)
	p.forward(time.Second)
	same(t, "the errors", p.seen().Errors, []string{"Could not save. The drive is full."})
	clicking(saveButton)(p)
	saves := p.asked("saveGameProfile")
	if len(saves) != 2 || !strings.Contains(saves[0], `"kb7":3`) || !strings.Contains(saves[1], `"kb7":4`) {
		t.Errorf("the saves are %q, want the second one at a place that is free", saves)
	}
}

func (p *page) focusIn() string {
	p.t.Helper()
	var at string
	p.js(`(function (n) { return n === document.body ? "" : n.tagName + " " + n.textContent; }(document.activeElement))`, &at)
	return at
}

func (p *page) byEnter(selectors ...string) {
	p.t.Helper()
	for _, s := range selectors {
		p.setFocus(s)
		p.press("Enter", 0)
		p.forward(time.Second)
	}
}

func TestFocusAfterAGameProfileGoes(t *testing.T) {
	each(t, map[string]struct {
		page, focus, next string
		press             []string
	}{
		"Delete":                        {aGame, "H1 Desktop", "gp-name", []string{".gacts .danger", dialogGo}},
		"Make this the default profile": {aGame, "H1 Space Trader", "gp-name", []string{".gacts .bsmall", dialogGo}},
		"Restore":                       {"new", "H1 Night Race", "gp-name", []string{keptGame}},
	}, func(t *testing.T, c struct {
		page, focus, next string
		press             []string
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, "")
		p.byEnter(c.press...)
		same(t, "the focus", p.focusIn(), c.focus)
		p.press("Tab", 0)
		same(t, "the focus after Tab", p.seen().Focus, c.next)
	})
	t.Run("a field in use keeps it", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab(aGame, "")
		p.next("setDefaultProfile", object{"wait": true})
		p.byEnter(".gacts .bsmall", dialogGo)
		p.write("#gp-short", "ST")
		p.release("setDefaultProfile", 1)
		p.forward(time.Second)
		same(t, "the focus", p.seen().Focus, "gp-short")
	})
}

func TestFocusAfterRename(t *testing.T) {
	each(t, map[string]struct {
		page string
		save func(*page)
	}{
		"KB7, Enter":        {"kb7", func(p *page) { p.press("Enter", 0) }},
		"G703, Enter":       {"g703", func(p *page) { p.press("Enter", 0) }},
		"DisplayPad, Save":  {"displaypad", func(p *page) { p.byEnter(".rename .btn.primary") }},
		"G703, a bad reply": {"g703", nil},
	}, func(t *testing.T, c struct {
		page string
		save func(*page)
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, "")
		p.byEnter(keyed("rename:" + c.page))
		p.write(keyed("rename:"+c.page+":name"), "My board")
		p.setFocus(keyed("rename:" + c.page + ":name"))
		if c.save == nil {
			p.next("renameDevice", object{"error": "renameDevice: busy"})
			p.press("Enter", 0)
			p.forward(time.Second)
			p.focus("after a rename that failed", "rename:"+c.page+":name")
			return
		}
		c.save(p)
		p.forward(time.Second)
		same(t, "the heading", p.say("#main h1"), "My board")
		p.focus("after the rename", "rename:"+c.page)
	})
}

func TestChoiceMadeWhileASaveEnds(t *testing.T) {
	const other = "game:profiles/deep-dive.toml"
	begin := func(t *testing.T, first string) *page {
		p := open(t, screen{})
		p.editShortName("ST")
		p.next("saveEnd", object{"wait": true})
		clicking(first, saveButton)(p)
		return p
	}
	alongside(t)
	t.Run("another page than the one to copy", func(t *testing.T) {
		p := begin(t, duplicate)
		clicking(keyed("nav:" + other))(p)
		p.release("saveEnd", 1)
		p.forward(time.Second)
		same(t, "the page", p.seen().Page, other)
		same(t, "the copies", p.asked("duplicateGameProfile"), []string{})
	})
	t.Run("another page than the one that was chosen first", func(t *testing.T) {
		p := begin(t, keyed("nav:g703"))
		clicking(keyed("nav:" + other))(p)
		p.release("saveEnd", 1)
		p.forward(time.Second)
		same(t, "the page", p.seen().Page, other)
	})
	t.Run("Delete", func(t *testing.T) {
		p := begin(t, duplicate)
		clicking(".gacts .danger", dialogGo)(p)
		same(t, "the page after Delete", p.seen().Page, "desktop")
		p.release("saveEnd", 1)
		p.forward(time.Second)
		same(t, "the page", p.seen().Page, "desktop")
		same(t, "the copies", p.asked("duplicateGameProfile"), []string{})
	})
	t.Run("nothing else", func(t *testing.T) {
		p := begin(t, duplicate)
		p.release("saveEnd", 1)
		p.forward(time.Second)
		same(t, "the page", p.seen().Page, theCopy)
	})
	t.Run("before the save itself is done", func(t *testing.T) {
		p := open(t, screen{})
		p.editShortName("ST")
		p.next("saveGameProfile", object{"wait": true})
		clicking(keyed("nav:g703"), saveButton, keyed("nav:"+other))(p)
		p.release("saveGameProfile", 1)
		p.forward(time.Second)
		same(t, "the page", p.seen().Page, other)
	})
}

func TestAnotherProfileWhileOneIsAdded(t *testing.T) {
	const shown = `.chip[aria-pressed="true"] .name`
	p := open(t, screen{})
	p.next("newProfile", object{"wait": true})
	clicking(keyed("profile:new"), keyed("profile:0"))(p)
	p.release("newProfile", 1)
	p.forward(time.Second)
	same(t, "the profile", p.say(shown), "Desktop")
	clicking(keyed("profile:new"))(p)
	same(t, "the next one that is added", p.say(shown), "Profile 5")
}
