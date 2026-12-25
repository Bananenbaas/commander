// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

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
	p := open(t, screen{})
	clicking(aButton)(p)
	p.editTitle("X")
	p.js(`document.activeElement.blur()`, nil)
	p.setFocus(saveButton)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("after Enter", "tab:buttons")
}
