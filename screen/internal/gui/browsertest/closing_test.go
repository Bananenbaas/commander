// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

const nameField = `[data-key="rename:kb7:name"]`

func TestClosingTheWindowDuringASave(t *testing.T) {
	each(t, map[string]struct {
		plan   object
		edit   string
		closes []string
		bar    string
	}{
		"that goes through":        {object{"wait": true}, "", []string{"__close"}, ""},
		"that fails":               {object{"wait": true, "file": "save.failed"}, "", nil, unsavedGame},
		"with an edit made in it":  {object{"wait": true}, "AR", nil, leavingGame},
		"with an error at the end": {object{"wait": true, "error": "busy"}, "", nil, unsavedGame},
	}, func(t *testing.T, c struct {
		plan   object
		edit   string
		closes []string
		bar    string
	}) {
		p := open(t, screen{})
		p.editShortName("ST")
		p.next("saveGameProfile", c.plan)
		clicking(saveButton)(p)
		if c.edit != "" {
			p.write("#gp-short", c.edit)
			p.forward(time.Second)
		}
		p.closeWindow()
		p.bar("during the save", savingGame)
		same(t, "closed during the save", p.asked("__close"), []string{})
		p.release("saveGameProfile", 1)
		p.forward(time.Second)
		same(t, "closed after the save", p.asked("__close"), c.closes)
		p.bar("after the save", c.bar)
	})
}

func TestClosingTheWindowDuringASaveWithoutAnAnswer(t *testing.T) {
	each(t, map[string]func(*page){
		"asked for on the page": func(*page) {},
		"asked for on the way out": func(p *page) {
			p.closeWindow()
			p.forward(time.Minute)
		},
	}, func(t *testing.T, before func(*page)) {
		p := open(t, screen{})
		p.editShortName("ST")
		before(p)
		p.next("saveGameProfile", object{"wait": true})
		clicking(saveButton)(p)
		p.forward(time.Minute)
		p.closeWindow()
		p.closeWindow()
		same(t, "closed after two clicks in a second", p.asked("__close"), []string{})
		p.forward(3 * time.Second)
		same(t, "closed without another click", p.asked("__close"), []string{})
		p.closeWindow()
		same(t, "closed after a click five seconds later", p.asked("__close"), []string{"__close"})
	})
}

func TestClosingTheWindowIsAnswered(t *testing.T) {
	p := open(t, screen{})
	p.editShortName("ST")
	p.fromNow()
	p.closeWindow()
	same(t, "what the window is told on the click", p.asked("__unsaved"), []string{"__unsaved true"})
	p.next("saveGameProfile", object{"wait": true})
	clicking(saveButton)(p)
	p.fromNow()
	p.closeWindow()
	same(t, "what the window is told during the save", p.asked("__unsaved"), []string{"__unsaved true"})
}

func TestFocusAfterTheSaveBar(t *testing.T) {
	leave := clicking(keyed("nav:updates"))
	each(t, map[string]struct {
		before      func(*page)
		press, want string
	}{
		"Save":                               {nil, saveButton, "gp-short"},
		"Discard":                            {nil, saveDiscard, "gp-short"},
		"Save before another page":           {leave, saveButton, "nav:updates"},
		"Discard before another page":        {leave, saveDiscard, "nav:updates"},
		"Keep editing":                       {leave, saveKeep, "nav:updates"},
		"Keep editing instead of closing it": {(*page).closeWindow, saveKeep, "gp-short"},
	}, func(t *testing.T, c struct {
		before      func(*page)
		press, want string
	}) {
		p := open(t, screen{})
		p.editShortName("ST")
		if c.before != nil {
			c.before(p)
		}
		p.setFocus(c.press)
		p.press("Enter", 0)
		p.forward(time.Second)
		p.focus("after Enter", c.want)
	})
}

func TestFocusAfterTheFieldBeforeTheSaveBarIsGone(t *testing.T) {
	p := open(t, screen{oldButtons: true})
	clicking(oldButton)(p)
	p.editTitle("X")
	p.js(`document.activeElement.blur()`, nil)
	p.setFocus(saveButton)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("after Enter", "tab:buttons")
}

func TestClosingTheWindowWithANameTyped(t *testing.T) {
	const (
		asks  = "You have unsaved changes in KB7. Save or discard them to continue. / Save / Discard / Keep editing"
		named = `renameDevice {"id":"kb7","name":"My board"}`
	)
	each(t, map[string]struct {
		plan          object
		answer        string
		closes, saves []string
		focus         string
	}{
		"Save":          {nil, saveButton, []string{"__close"}, []string{named}, ""},
		"Save, refused": {object{"error": "renameDevice: the drive is full"}, saveButton, nil, []string{named}, "rename:kb7:name"},
		"Discard":       {nil, saveDiscard, []string{"__close"}, nil, ""},
		"Keep editing":  {nil, saveKeep, nil, nil, "rename:kb7:name"},
	}, func(t *testing.T, c struct {
		plan          object
		answer        string
		closes, saves []string
		focus         string
	}) {
		p := open(t, screen{})
		if c.plan != nil {
			p.next("renameDevice", c.plan)
		}
		p.fromNow()
		clicking(keyed("rename:kb7"))(p)
		p.write(nameField, "My board")
		p.forward(time.Second)
		p.bar("while the name is typed", "")
		p.visitTab("updates", "")
		p.bar("on another page", "")
		p.visitTab("kb7", "")
		same(t, "what the window is told", p.asked("__unsaved"), []string{"__unsaved true"})
		p.setFocus(nameField)
		p.closeWindow()
		p.bar("after the click on the close button", asks)
		same(t, "closed before the answer", p.asked("__close"), []string{})
		clicking(c.answer)(p)
		same(t, "closed after the answer", p.asked("__close"), c.closes)
		same(t, "the names saved", p.asked("renameDevice"), c.saves)
		p.bar("after the answer", "")
		if c.focus != "" {
			p.focus("after the answer", c.focus)
			same(t, "the name in the field", p.value(nameField), "My board")
		}
	})
}

func TestClosingTheWindowWithTheNameNotSavedOnAnotherPage(t *testing.T) {
	p := open(t, screen{})
	p.next("renameDevice", object{"error": "renameDevice: the drive is full"})
	clicking(keyed("rename:kb7"))(p)
	p.write(nameField, "My board")
	p.editShortName("ST")
	p.closeWindow()
	p.bar("after the click on the close button", "You have unsaved changes in Game profile and KB7. Save or discard them to continue. / Save / Discard / Keep editing")
	clicking(saveButton)(p)
	same(t, "closed after the failed save", p.asked("__close"), []string{})
	same(t, "the page after the failed save", p.seen().Page, "kb7")
	same(t, "the errors", p.seen().Errors, []string{"Could not save. The drive is full."})
}

func TestClosingTheWindowWithTheNameTakenBack(t *testing.T) {
	each(t, map[string]func(*page){
		"Cancel": clicking(".rename .btn:not(.primary)"),
		"Enter":  func(p *page) { p.press("Enter", 0) },
		"no name": func(p *page) {
			p.js(`(function (n) { n.value = " "; n.dispatchEvent(new Event("input", { bubbles: true })); }(document.querySelector('`+nameField+`')))`, nil)
		},
	}, func(t *testing.T, end func(*page)) {
		p := open(t, screen{})
		clicking(keyed("rename:kb7"))(p)
		p.write(nameField, "My board")
		p.forward(time.Second)
		p.fromNow()
		end(p)
		p.forward(time.Second)
		same(t, "what the window is told", p.asked("__unsaved"), []string{"__unsaved false"})
		p.closeWindow()
		same(t, "closed", p.asked("__close"), []string{"__close"})
	})
}
