// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestTypedWhileTheFileDialogIsOpen, TestFocusOnWhileYouHold, TestListenersOfTheDialogOfPlaces, TestTextThatCanNotBeMeasured)
}

const atDuring = `[data-key="pop:when:while"]`

func TestTypedWhileTheFileDialogIsOpen(t *testing.T) {
	fields := map[string]string{"program": ofStep("program", 2), "file": ofStep("target", 3), "folder": ofStep("target", 3)}
	alongside(t)
	for name, c := range browses() {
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
