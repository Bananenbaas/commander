// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestTypedWhileTheFileDialogIsOpen, TestFocusOnWhileYouHold, TestListenersOfTheDialogOfPlaces, TestTextThatCanNotBeMeasured, TestHoldingThatGoesOnByItselfInView, TestLabelsOfTheLookAreWhole)
}

const atDuring = `[data-key="pop:when:while"]`

func TestTypedWhileTheFileDialogIsOpen(t *testing.T) {
	fields := map[string]string{"program": ofStep("program", 2), "file": ofStep("target", 3), "folder": ofStep("target", 3)}
	alongside(t)
	for name, c := range byName(browses()) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := stepsOpen(t, screen{}, everyStep())
			p.next(c.call, object{"wait": true, "change": object{"path": `D:\new`}})
			clicking(c.button)(p)
			p.retype(fields[name], "typed")
			p.release(c.call, 1)
			p.forward(time.Second)
			same(t, "the field after the answer", p.value(fields[name]), "typed")
			same(t, "the button", p.say(c.button), c.word)
			p.next(c.call, object{"change": object{"path": `D:\new`}})
			clicking(c.button)(p)
			same(t, "the field after the next choice", p.value(fields[name]), `D:\new`)
		})
	}
}

func TestFocusOnWhileYouHold(t *testing.T) {
	p := stepsOpen(t, screen{}, object{"steps": []object{pressing("A")}})
	p.setFocus(atDuring)
	p.forward(3 * time.Second)
	p.focus("three seconds later", "pop:when:while")
	p.press("Enter", 0)
	p.forward(3 * time.Second)
	p.focus("after the choice", "pop:when:while")
	clicking(addStep, addable("wait"), ofStep("remove", 1))(p)
	var names string
	p.js(`Array.from(document.querySelectorAll('[data-key^="pop:when:"]')).map(function (n) { return n.textContent; }).join()`, &names)
	same(t, "the choices with one step again", names, "When you press it,After you hold it,While you hold it")
}

func (p *page) wholeInThePopup(what, selector string) {
	p.t.Helper()
	box, room := p.side(selector), p.side(".bpop-body")
	if box.Top < room.Top || box.Bottom > room.Bottom {
		p.t.Errorf("%s stands from %.0f to %.0f, what shows from %.0f to %.0f", what, box.Top, box.Bottom, room.Top, room.Bottom)
	}
}

func TestHoldingThatGoesOnByItselfInView(t *testing.T) {
	const howLong = ".bruns > .bfield:nth-child(2)"
	alongside(t)
	for _, size := range []struct{ width, height, steps int }{{900, 600, 2}, {1150, 950, 6}} {
		for name, begin := range byName(map[string]func(*page){
			"another step": func(p *page) { clicking(addStep, scGroup("Danger zone"), scLine("eject"))(p) },
			"another action": func(p *page) {
				clicking(addStep, scGroup("Flight"), scLine("autoland"))(p)
				p.wholeInThePopup("the field of the step", keyed(p.seen().Focus))
				clicking(keyed(p.seen().Focus))(p)
				p.searchFor("eject")
				p.press("Enter", 0)
				p.forward(time.Second)
			},
		}) {
			t.Run(fmt.Sprint(name, " ", size.width), func(t *testing.T) {
				t.Parallel()
				var steps []object
				for range size.steps {
					steps = append(steps, waiting(100))
				}
				p := onDanger(t, bothDevices["KB7"], object{"steps": steps})
				p.resize(size.width, size.height)
				clicking(at(0), changeDoes)(p)
				begin(p)
				same(t, "when it runs", p.runsNow(), heldFor+"1.5 s")
				p.wholeInThePopup("how long to hold", howLong)
				p.wholeInThePopup("the field with the focus", keyed(p.seen().Focus))
			})
		}
	}
}

func TestLabelsOfTheLookAreWhole(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{theme: theme, width: 900, height: 600})
			p.lookOf(0)
			p.setFocus(stage)
			p.press("ArrowUp", withShift)
			p.forward(time.Second)
			p.wholeInThePopup("Move the text back", moveBack)
			p.wholeInThePopup("the label Icon", ".bstyle .label-caps")
		})
	}
}

func TestListenersOfTheDialogOfPlaces(t *testing.T) {
	p := open(t, screen{before: `(function () {
		var add = document.addEventListener, remove = document.removeEventListener;
		window.listening = 0;
		document.addEventListener = function (type) { window.listening += /^(mousedown|click)$/.test(type) ? 1 : 0; return add.apply(document, arguments); };
		document.removeEventListener = function (type) { window.listening -= /^(mousedown|click)$/.test(type) ? 1 : 0; return remove.apply(document, arguments); };
	}());`})
	listening := func() (n int) {
		t.Helper()
		p.js("window.listening", &n)
		return n
	}
	first := listening()
	for _, place := range []int{8, 9, 0} {
		p.setFocus(moveButton)
		p.press("Enter", 0)
		p.forward(time.Second)
		p.setFocus(goal(place))
		p.press("Enter", 0)
		p.forward(time.Second)
		p.placesUp("after Enter", false)
	}
	same(t, "the buttons", p.titlesShown(), firstPage)
	same(t, "the listeners after three choices by keyboard", listening(), first)
}

func TestTextThatCanNotBeMeasured(t *testing.T) {
	p := open(t, screen{})
	clicking(at(8), popupNext, popupNext, addable("run"))(p)
	for range 8 {
		p.next("fitTitle", object{"error": "fitTitle: something broke"})
		p.next("renderButton", object{"change": object{"cut": true}})
	}
	p.retype(ofStep("program", 0), `C:\Games\Microsoft Flight Simulator.exe`)
	p.forward(time.Second)
	p.next("saveDeviceProfile", refusedFor(1, 8, "title", textTooLong))
	clicking(popupSave)(p)
	p.popupOpen("after the refusal", true)
	same(t, "the step", p.steps()[0], "1 What this button shows now")
	same(t, "the text", p.value(popupText), "Microsoft Flight")
	same(t, "the line at the text", p.shownErrors(), []string{textTooLong})
}
