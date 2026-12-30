// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestFailedDragOntoAProfileInView, TestFailedDragDuringTheNextDrag, TestLineOfAPlacementInView)
}

func (p *page) lineInView(when, selector string) {
	p.t.Helper()
	bottom := 600.0
	if p.visible(".savebar") {
		bottom = p.side(".savebar").Top
	}
	if line := p.side(selector); line.Top < 0 || line.Bottom > bottom {
		p.t.Errorf("%s the line stands from %.0f to %.0f, and the view ends at %.0f", when, line.Top, line.Bottom, bottom)
	}
}

func (p *page) errorInView(when string) {
	p.t.Helper()
	p.lineInView(when, ".bnote .error:not([hidden])")
}

func TestLineOfAPlacementInView(t *testing.T) {
	alongside(t)
	profiles := map[string]string{"kb7": "profile:0", "displaypad": "displaypad:game:desktop"}
	for _, on := range buttonPages[:2] {
		for how, modifiers := range byName(map[string]int{"move": 0, "copy": withCtrl}) {
			t.Run(on.name+", "+how, func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{width: 900, height: 600})
				p.buttonPage(on.name, on.page, on.tab)
				p.next("placeButton", object{"change": object{"titleCut": true}})
				p.dragWith(modifiers, at(0), keyed(profiles[on.page]), still)
				p.lineInView("after the drag", ".bnote .bsaid")
				p.setFocus(at(1))
				top := p.side(at(1)).Top
				p.wake()
				near(t, "the top of a button after another state", p.side(at(1)).Top, top)
			})
		}
	}
	t.Run("beside an error", func(t *testing.T) {
		p := open(t, screen{width: 900, height: 600})
		p.next("placeButton", object{"wait": true, "change": object{"titleCut": true}})
		p.next("placeButton", fullProfile("copy"))
		p.dragWith(withCtrl, at(0), keyed("profile:0"), still)
		p.dragWith(withCtrl, at(1), keyed("profile:2"), still)
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.errorInView("with both lines")
		p.lineInView("with both lines", ".bnote .bsaid")
	})
	t.Run("from the dialog of places", func(t *testing.T) {
		p := open(t, screen{width: 900, height: 600})
		p.sendsToThePad(copyButton, 5, object{"change": object{"titleCut": true}})
		p.lineInView("after the choice", ".bnote .bsaid")
	})
}

func fullProfile(how string) object {
	return object{"change": object{"ok": false, "error": "Could not " + how + " the button. That game profile is full."}}
}

func TestFailedDragOntoAProfileInView(t *testing.T) {
	alongside(t)
	profiles := map[string]string{"kb7": "profile:0", "displaypad": "displaypad:game:desktop"}
	for _, on := range buttonPages[:2] {
		for how, modifiers := range byName(map[string]int{"move": 0, "copy": withCtrl}) {
			t.Run(on.name+", "+how, func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{width: 900, height: 600})
				p.buttonPage(on.name, on.page, on.tab)
				p.next("placeButton", fullProfile(how))
				p.dragWith(modifiers, at(0), keyed(profiles[on.page]), still)
				same(t, "the errors", p.seen().Errors, []string{"Could not " + how + " the button. That game profile is full."})
				p.errorInView("after the drag")
			})
		}
	}
	t.Run("with changes that wait", func(t *testing.T) {
		p := open(t, screen{width: 900, height: 600})
		p.deleteAt(1)
		p.js(`document.getElementById("main").scrollTop = 0`, nil)
		p.next("placeButton", fullProfile("move"))
		p.dragAndDrop(at(0), keyed("profile:0"), still)
		p.errorInView("above the bar")
	})
}

func TestFailedDragDuringTheNextDrag(t *testing.T) {
	p := open(t, screen{width: 900, height: 600})
	p.next("placeButton", with(fullProfile("copy"), "wait", true))
	p.dragWith(withCtrl, at(0), keyed("profile:0"), still)
	var top float64
	p.dragAndDrop(at(1), at(1), func() {
		p.release("placeButton", 1)
		p.forward(time.Second)
		p.js(`document.getElementById("main").scrollTop`, &top)
	})
	same(t, "how far the page is scrolled during the drag", top, 0.0)
	p.errorInView("after the next drag")
}
