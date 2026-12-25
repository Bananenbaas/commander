// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestFailedDragOntoAProfileInView, TestFailedDragDuringTheNextDrag)
}

func (p *page) errorInView(when string) {
	p.t.Helper()
	bottom := 600.0
	if p.visible(".savebar") {
		bottom = p.side(".savebar").Top
	}
	if line := p.side(".bnote .error:not([hidden])"); line.Top < 0 || line.Bottom > bottom {
		p.t.Errorf("%s the error stands from %.0f to %.0f, and the view ends at %.0f", when, line.Top, line.Bottom, bottom)
	}
}

func fullProfile(how string) object {
	return object{"change": object{"ok": false, "error": "Could not " + how + " the button. That game profile is full."}}
}

func TestFailedDragOntoAProfileInView(t *testing.T) {
	alongside(t)
	profiles := map[string]string{"kb7": "profile:0", "displaypad": "displaypad:game:desktop"}
	for _, on := range buttonPages[:2] {
		for how, modifiers := range map[string]int{"move": 0, "copy": withCtrl} {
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
