// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	duplicate  = ".gacts .bsmall:nth-of-type(2)"
	theCopy    = "game:profiles/space-trader-copy.toml"
	copiesAll  = "Duplicate copies everything in this game profile except the program that starts it."
	copiesIt   = "Duplicate copies everything in this game profile."
	noPlace    = "The KB7 already has 5 profiles, so the copy won't be on it. Take one off, then put the copy on."
	copyOfGame = "This is a copy of Space Trader."
)

func (p *page) fillKB7() {
	p.t.Helper()
	p.visitTab("kb7", "buttons")
	clicking(keyed("profile:new"), keyed("profile:new"))(p)
}

func (p *page) acts() string {
	p.t.Helper()
	return p.say(".gacts") + " | " + p.say("#gp-copy-hint")
}

func (p *page) notShown(what, words string) {
	p.t.Helper()
	if said := p.say("#main"); strings.Contains(said, words) {
		p.t.Errorf("%s: the page says %q: %s", what, words, said)
	}
}

func TestDuplicateStandsOnEveryGameProfile(t *testing.T) {
	p := open(t, screen{})
	const all = "Make this the default profile / Duplicate / Delete | "
	p.visitTab(aGame, "")
	same(t, "a game profile", p.acts(), all+copiesAll)
	same(t, "what a screen reader hears with Duplicate", p.attribute(duplicate, "aria-describedby"), "gp-copy-hint")
	p.visitTab("game:profiles/music.toml", "")
	same(t, "one that isn't on the KB7", p.acts(), "Duplicate / Delete | "+copiesAll)
	p.visitTab("desktop", "")
	same(t, "the default profile", p.acts(), "Duplicate | "+copiesIt)
	p.visitTab("new", "")
	same(t, "a new one", p.acts(), " | ")
	p.fillKB7()
	p.visitTab(aGame, "")
	same(t, "with every place in use", p.acts(), all+noPlace)
	clicking(".gplace button.bsmall", dialogGo)(p)
	same(t, "with a place free again", p.acts(), "Duplicate / Delete | "+copiesAll)
}

func TestDuplicate(t *testing.T) {
	each(t, map[string]struct {
		page, from, copy, kb7 string
		full                  bool
	}{
		"a game profile":      {aGame, "Space Trader", "Space Trader copy", "Take off the KB7", false},
		"the default profile": {"desktop", "Desktop", "Desktop copy", "Take off the KB7", false},
		"off the KB7":         {"game:profiles/music.toml", "Music", "Music copy", "Put on the KB7", false},
		"without a place":     {aGame, "Space Trader", "Space Trader copy", "Put on the KB7", true},
	}, func(t *testing.T, c struct {
		page, from, copy, kb7 string
		full                  bool
	}) {
		p := open(t, screen{width: 900, height: 600})
		if c.full {
			p.fillKB7()
		}
		p.visitTab(c.page, "")
		p.fromNow()
		button := duplicate
		clicking(button)(p)
		if got := p.asked("duplicateGameProfile"); len(got) != 1 || got[0] != `duplicateGameProfile {"id":"`+strings.TrimPrefix(c.page, "game:")+`"}` {
			t.Fatalf("the calls are %q", got)
		}
		same(t, "the page", p.seen().Page, "game:profiles/"+strings.ToLower(strings.ReplaceAll(c.copy, " ", "-"))+".toml")
		same(t, "the name", p.value("#gp-name"), c.copy)
		same(t, "the program", p.value("#gp-program"), "")
		same(t, "the line at the top", p.say("#main .bbar"), "This is a copy of "+c.from+".")
		p.focus("on the copy", "gp-name")
		var picked string
		p.js(`(function (n) { return n.value.slice(n.selectionStart, n.selectionEnd); }(document.getElementById("gp-name")))`, &picked)
		same(t, "what typing replaces", picked, c.copy)
		var top float64
		if p.js(`document.getElementById("main").scrollTop`, &top); top != 0 {
			t.Errorf("the page of the copy starts %.0f px down", top)
		}
		if said := p.say(".gplace"); !strings.Contains(said, c.kb7) {
			t.Errorf("the KB7's row says %s, want %s", said, c.kb7)
		}
		p.bar("on the copy", "")
		p.do("Input.insertText", object{"text": "Night flight"})
		p.forward(time.Second)
		clicking(saveButton)(p)
		same(t, "the page after a new name", p.say("#nav [aria-current=page]"), "Night flight")
	})
}

func TestDuplicateWithUnsavedChanges(t *testing.T) {
	each(t, map[string]struct{ answer, saves, short string }{
		"Save":         {saveButton, "saveBegin saveGameProfile saveEnd", "ST copy"},
		"Discard":      {saveDiscard, "", ""},
		"Keep editing": {saveKeep, "", ""},
	}, func(t *testing.T, c struct{ answer, saves, short string }) {
		p := open(t, screen{})
		p.editShortName("ST")
		p.fromNow()
		clicking(duplicate)(p)
		p.bar("before the answer", leavingGame)
		same(t, "the copies before the answer", p.asked("duplicateGameProfile"), []string{})
		clicking(c.answer)(p)
		same(t, "the saves", p.savesAsked(), c.saves)
		if c.answer == saveKeep {
			same(t, "the copies", p.asked("duplicateGameProfile"), []string{})
			same(t, "the short name", p.value("#gp-short"), "ST")
			return
		}
		same(t, "the copies", len(p.asked("duplicateGameProfile")), 1)
		same(t, "the page", p.seen().Page, theCopy)
		same(t, "the short name of the copy", p.value("#gp-short"), c.short)
	})
}

func TestDuplicateTwice(t *testing.T) {
	t.Run("a double click", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab(aGame, "")
		at := p.middle(duplicate)
		p.mouse("Pressed", at, 1)
		p.mouse("Released", at, 1)
		p.forward(time.Second)
		same(t, "the page after the first click", p.seen().Page, theCopy)
		at = p.middle(duplicate)
		p.mouse("Pressed", at, 2)
		p.mouse("Released", at, 2)
		p.forward(time.Second)
		same(t, "the copies", len(p.asked("duplicateGameProfile")), 1)
	})
	t.Run("while the first runs", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab(aGame, "")
		p.next("duplicateGameProfile", object{"wait": true})
		clicking(duplicate, duplicate)(p)
		p.setFocus(duplicate)
		p.press("Enter", 0)
		same(t, "the buttons", p.say(".gacts"), "Make this the default profile / Duplicating / Delete")
		clicking(".gacts .danger")(p)
		p.dialog("after Delete", "")
		p.release("duplicateGameProfile", 1)
		p.forward(time.Second)
		same(t, "the copies", len(p.asked("duplicateGameProfile")), 1)
		same(t, "what is busy after the answer", p.seen().Busy, []string{})
	})
	t.Run("one after the other", func(t *testing.T) {
		p := open(t, screen{})
		p.visitTab(aGame, "")
		clicking(duplicate)(p)
		p.visitTab(aGame, "")
		clicking(duplicate)(p)
		same(t, "the second copy", p.value("#gp-name"), "Space Trader copy 2")
	})
}

func TestDuplicateFails(t *testing.T) {
	each(t, map[string]struct {
		plan object
		want string
	}{
		"refused": {object{"file": "save.failed", "change": object{"error": "The drive is full."}}, "Could not duplicate. The drive is full."},
		"changed": {object{"file": "save.changed", "change": object{"error": "This game profile was changed outside Commander since you opened it."}}, "Could not duplicate. This game profile was changed outside Commander since you opened it."},
		"error":   {object{"error": "duplicateGameProfile: busy"}, "Could not duplicate. Busy."},
	}, func(t *testing.T, c struct {
		plan object
		want string
	}) {
		p := open(t, screen{})
		p.visitTab(aGame, "")
		p.next("duplicateGameProfile", c.plan)
		clicking(duplicate)(p)
		same(t, "the page", p.seen().Page, aGame)
		same(t, "the errors", p.seen().Errors, []string{c.want})
		same(t, "the buttons", p.say(".gacts"), "Make this the default profile / Duplicate / Delete")
		p.visitTab("game:profiles/deep-dive.toml", "")
		same(t, "the errors on another page", p.seen().Errors, []string{})
		p.visitTab(aGame, "")
		same(t, "the errors back on the page", p.seen().Errors, []string{c.want})
		clicking(duplicate)(p)
		same(t, "the page after another try", p.seen().Page, theCopy)
		same(t, "the errors after another try", p.seen().Errors, []string{})
	})
}

func TestDuplicateFailsElsewhere(t *testing.T) {
	const line = "Could not duplicate Space Trader. The drive is full."
	each(t, map[string]string{"another game profile": "game:profiles/deep-dive.toml", "the default profile": "desktop", "a device": "g703", "settings": "settings"}, func(t *testing.T, away string) {
		p := open(t, screen{})
		p.visitTab(aGame, "")
		p.next("duplicateGameProfile", object{"wait": true, "error": "duplicateGameProfile: the drive is full"})
		clicking(duplicate, keyed("nav:"+away))(p)
		if strings.HasPrefix(away, "game:") {
			same(t, "the buttons of a game profile that isn't copied", p.say(".gacts"), "Make this the default profile / Duplicate / Delete")
			same(t, "its Duplicate button", p.attribute(duplicate, "aria-disabled")+" "+p.attribute(duplicate, "aria-busy"), "true ")
		}
		p.release("duplicateGameProfile", 1)
		p.forward(time.Second)
		same(t, "the page", p.seen().Page, away)
		same(t, "the errors on the open page", p.seen().Errors, []string{line})
		same(t, "the line at the top of the page", p.say("#main > .error:not([hidden])"), line)
		p.visitTab("displaypad", "")
		same(t, "the errors on the page after it", p.seen().Errors, []string{})
		p.visitTab(away, "")
		same(t, "the errors back on that page", p.seen().Errors, []string{})
		p.visitTab(aGame, "")
		same(t, "the errors on the game profile", p.seen().Errors, []string{"Could not duplicate. The drive is full."})
	})
}

func TestDeletedFilesSayWhereTheyWent(t *testing.T) {
	const deleted = "Space Trader was deleted."
	each(t, map[string]struct {
		files bool
		moved []string
		want  string
	}{
		"files kept":   {false, nil, deleted},
		"one file":     {true, []string{"backup/changed/profiles-a.toml"}, deleted + " / Its file is now in backup/changed/profiles-a.toml, in case you want it back."},
		"several":      {true, nil, deleted + " / Its files are now in backup/changed, in case you want them back."},
		"none to move": {true, []string{}, deleted},
	}, func(t *testing.T, c struct {
		files bool
		moved []string
		want  string
	}) {
		p := open(t, screen{})
		p.visitTab(aGame, "")
		if c.moved != nil {
			p.next("deleteGameProfile", object{"change": object{"moved": c.moved}})
		}
		clicking(".gacts .danger")(p)
		if c.files {
			clicking("dialog[open] input[type=checkbox]")(p)
		}
		clicking(dialogGo)(p)
		same(t, "the page", p.seen().Page, "desktop")
		same(t, "the lines", p.say("#main .bbar"), c.want)
	})
}

func TestElsewhereWhileItDuplicates(t *testing.T) {
	each(t, map[string]struct {
		away func(*page)
		page string
	}{
		"another game profile": {clicking(keyed("nav:game:profiles/deep-dive.toml")), "game:profiles/deep-dive.toml"},
		"a device":             {clicking(keyed("nav:g703")), "g703"},
		"typing":               {func(p *page) { p.write("#gp-short", "ST"); p.forward(time.Second) }, aGame},
	}, func(t *testing.T, c struct {
		away func(*page)
		page string
	}) {
		p := open(t, screen{})
		p.visitTab(aGame, "")
		p.next("duplicateGameProfile", object{"wait": true})
		clicking(duplicate)(p)
		c.away(p)
		p.release("duplicateGameProfile", 1)
		p.forward(time.Second)
		same(t, "the page", p.seen().Page, c.page)
		p.notShown("the game profile that was copied", copyOfGame)
		same(t, "what is busy", p.seen().Busy, []string{})
		if nav := fmt.Sprint(p.seen().Nav); !strings.Contains(nav, theCopy) {
			t.Errorf("the sidebar has no copy: %s", nav)
		}
		if c.page == aGame {
			same(t, "what was typed", p.value("#gp-short"), "ST")
			p.bar("after the answer", unsavedGame)
		}
	})
}

func TestNewKB7ProfileStaysOnTheTab(t *testing.T) {
	p := open(t, screen{})
	for _, tab := range []string{"mixer", "buttons"} {
		p.visitTab("kb7", tab)
		clicking(keyed("profile:new"))(p)
		same(t, "the tab after "+tab, p.seen().Tab, tab)
	}
	same(t, "the profile", p.say(`.chip[aria-pressed="true"] .name`), "Profile 5")
}
