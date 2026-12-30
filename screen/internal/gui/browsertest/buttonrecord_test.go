// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestRecordingInsideThePopup, TestKeysThatEndTheRecording, TestKeyFromTheList, TestTimeInTheListOfKeys, TestRecordingThatIsLeft, TestRecordKeys, TestEndOfRecordKeys,
		TestSkippedKeys, TestDialogDuringARecording, TestRecordingOnTheMousePage, TestLayoutOfARecording,
	)
}

const (
	recordBox    = `[data-key="pop:record"]`
	recordList   = `[data-key="pop:record:list"]`
	recordDone   = `[data-key="pop:record:done"]`
	recordCancel = `[data-key="pop:record:cancel"]`
	recordStop   = `[data-key="pop:record:stop"]`
	pressTheKeys = "Press the keys for this step together, or add them from the list."
	recordingNow = "Recording. A pause between keys becomes a Wait step. Recording stops when you select Stop or don't press a key for 10 seconds."
	windowsKeeps = "Some keys can't be recorded because Windows uses them, such as Print Screen and shortcuts with the Windows key. Add those with Add step."
)

var modifiers = map[string]struct {
	key  string
	flag int
}{"AltLeft": {"Alt", 1}, "ControlLeft": {"Control", 2}, "MetaLeft": {"Meta", 4}, "ShiftLeft": {"Shift", 8}}

func (p *page) down(codes ...string) {
	p.t.Helper()
	flags := 0
	for _, code := range codes {
		key := code
		if m, ok := modifiers[code]; ok {
			key, flags = m.key, flags|m.flag
		}
		params := object{"type": "rawKeyDown", "key": key, "code": code, "windowsVirtualKeyCode": keyCodes[key], "modifiers": flags}
		if key == "Enter" {
			params["type"], params["text"] = "keyDown", "\r"
		}
		p.do("Input.dispatchKeyEvent", params)
		p.forward(0)
	}
}

func (p *page) up(codes ...string) {
	p.t.Helper()
	flags := 0
	for _, code := range codes {
		flags |= modifiers[code].flag
	}
	for i := len(codes) - 1; i >= 0; i-- {
		key := codes[i]
		if m, ok := modifiers[codes[i]]; ok {
			key, flags = m.key, flags&^m.flag
		}
		p.do("Input.dispatchKeyEvent", object{"type": "keyUp", "key": key, "code": codes[i], "windowsVirtualKeyCode": keyCodes[key], "modifiers": flags})
		p.forward(0)
	}
	p.forward(ms(60))
}

func (p *page) chord(codes ...string) {
	p.t.Helper()
	p.down(codes...)
	p.up(codes...)
}

func TestRecordingInsideThePopup(t *testing.T) {
	each(t, map[string]struct {
		codes []string
		saved string
	}{
		"Ctrl Shift F9":     {[]string{"ControlLeft", "ShiftLeft", "F9"}, `[{"keys":["LCtrl","LShift","F9"]}]`},
		"Tab with Alt":      {[]string{"AltLeft", "Tab"}, `[{"keys":["LAlt","Tab"]}]`},
		"Escape with Ctrl":  {[]string{"ControlLeft", "Escape"}, `[{"keys":["LCtrl","Escape"]}]`},
		"Tab with Shift":    {[]string{"ShiftLeft", "Tab"}, `[{"keys":["LShift","Tab"]}]`},
		"Enter":             {[]string{"Enter"}, `[{"keys":["Enter"]}]`},
		"Ctrl S":            {[]string{"ControlLeft", "KeyS"}, `[{"keys":["LCtrl","S"]}]`},
		"a modifier only":   {[]string{"ControlLeft"}, `[{"keys":["LCtrl"]}]`},
		"Escape with a key": {[]string{"KeyA", "Escape"}, `[{"keys":["A","Escape"]}]`},
	}, func(t *testing.T, c struct {
		codes []string
		saved string
	}) {
		p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H")}})
		p.fromNow()
		clicking(ofStep("keys", 0))(p)
		same(t, "the box", strings.HasPrefix(p.say(recordBox), pressTheKeys), true)
		same(t, "Add step while recording", p.visible(addStep), false)
		same(t, "the choice of when it runs while recording", p.visible(atPress), false)
		same(t, "the step while recording", p.stepRows()[0], "Press keys H |  | remove")
		p.focus("while recording", "pop:record")
		p.down(c.codes...)
		same(t, "the calls that save while keys are held", p.savesAsked(), "")
		p.popupOpen("while keys are held", true)
		p.up(c.codes...)
		same(t, "the box after the keys are up", p.visible(recordBox), false)
		p.focus("after the keys are up", "pop:keys:0")
		p.popupOpen("after the keys are up", true)
		same(t, "the calls that save", p.savesAsked(), "")
		p.press("Tab", 0)
		p.focus("Tab goes on after a recording", "pop:remove:0")
		clicking(popupSave)(p)
		same(t, "the steps that are saved", p.sentSteps(), c.saved)
	})
}

func TestKeysThatEndTheRecording(t *testing.T) {
	p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H")}})
	clicking(ofStep("keys", 0))(p)
	p.press("Escape", 0)
	same(t, "the box after Escape", p.visible(recordBox), false)
	p.popupOpen("after Escape", true)
	p.focus("after Escape", "pop:keys:0")
	same(t, "the step after Escape", p.stepRows()[0], "Press keys H |  | remove")
	clicking(ofStep("keys", 0), recordCancel)(p)
	same(t, "the box after Cancel", p.visible(recordBox), false)
	p.focus("after Cancel", "pop:keys:0")
	p.press("Escape", 0)
	p.popupOpen("after Escape without a recording", false)

	clicking(changeDoes, addStep, addable("keys"))(p)
	p.focus("a new step", "pop:record")
	p.press("Escape", 0)
	same(t, "the steps after Escape", p.order(), "H")
	p.focus("a new step that was given up", "pop:add")
	clicking(addStep, addable("keys"))(p)
	p.chord("KeyB")
	same(t, "the steps after a new one", p.order(), "HB")
	p.focus("after a new step", "pop:keys:1")
	clicking(ofStep("keys", 0))(p)
	p.forward(10 * time.Second)
	same(t, "the box after 10 seconds", p.visible(recordBox), false)
	same(t, "the steps after 10 seconds", p.order(), "HB")
}

func TestKeyFromTheList(t *testing.T) {
	p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H")}})
	p.fromNow()
	clicking(ofStep("keys", 0))(p)
	same(t, "Done without a key from the list", p.visible(recordDone), false)
	p.press("Tab", 0)
	p.focus("after Tab", "pop:record:list")
	pick := func(downs int) {
		t.Helper()
		p.setFocus(recordList)
		for range downs + 1 {
			p.press("ArrowDown", 0)
		}
		p.press("Enter", 0)
		p.forward(time.Second)
	}
	pick(1)
	same(t, "the keys after one from the list", p.say(recordBox+" .bcaps"), "Ctrl")
	p.focus("after a key from the list", "pop:record:done")
	p.press("Tab", withShift)
	p.focus("back to the list", "pop:record:list")
	pick(2)
	same(t, "the keys after another one", p.say(recordBox+" .bcaps"), "Ctrl / Shift")
	p.press("Enter", 0)
	same(t, "the box after Done", p.visible(recordBox), false)
	same(t, "the calls that save after Done", p.savesAsked(), "")
	p.focus("after Done", "pop:keys:0")
	clicking(popupSave)(p)
	same(t, "the steps that are saved", p.sentSteps(), `[{"keys":["LCtrl","LShift"]}]`)

	clicking(changeDoes, ofStep("keys", 0))(p)
	pick(1)
	p.click(".brecord-text")
	p.focus("after a click in the box", "pop:record")
	p.chord("F9")
	same(t, "a key from the list and a pressed one", p.stepRows()[0], "Press keys Ctrl F9 |  | remove")
	clicking(ofStep("keys", 0))(p)
	pick(1)
	p.press("Escape", 0)
	same(t, "the step after Escape on Done", p.stepRows()[0], "Press keys Ctrl F9 |  | remove")
	p.popupOpen("after Escape on Done", true)
	var unlabeled []string
	clicking(ofStep("keys", 0))(p)
	p.js("testLayout.unlabeled()", &unlabeled)
	same(t, "the fields without a visible label", unlabeled, []string{})
}

func TestTimeInTheListOfKeys(t *testing.T) {
	p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H")}})
	clicking(addStep, addable("keys"))(p)
	p.press("Tab", 0)
	p.focus("after Tab", "pop:record:list")
	p.forward(time.Minute)
	same(t, "the box after a minute in the list", p.visible(recordBox), true)
	p.press("ArrowDown", 0)
	p.forward(11 * time.Second)
	p.press("ArrowDown", 0)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("after a key from the list", "pop:record:done")
	p.forward(time.Minute)
	same(t, "the box after a minute at Done", p.visible(recordBox), true)
	p.press("Enter", 0)
	same(t, "the steps", p.stepRows(), []string{"1 Press keys H |  | ", "2 Press keys Ctrl |  | up, down off, remove | chosen"})

	clicking(ofStep("keys", 0))(p)
	p.setFocus(recordList)
	p.forward(time.Minute)
	p.click(".brecord-text")
	p.forward(9 * time.Second)
	same(t, "the box 9 seconds after leaving the list", p.visible(recordBox), true)
	p.forward(time.Second)
	same(t, "the box after 10 seconds", p.visible(recordBox), false)
	p.focus("after 10 seconds", "pop:keys:0")
}

func TestRecordingThatIsLeft(t *testing.T) {
	p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H"), pressing("I")}})
	p.fromNow()
	clicking(ofStep("keys", 0))(p)
	p.press("Tab", 0)
	p.press("ArrowDown", 0)
	p.press("ArrowDown", 0)
	p.press("Enter", 0)
	clicking(popupSave)(p)
	p.popupOpen("after Save", false)
	same(t, "the steps that are saved", p.sentSteps(), `[{"keys":["LCtrl"]},{"keys":["I"]}]`)

	clicking(changeDoes, ofStep("keys", 0), ofStep("keys", 1))(p)
	same(t, "the box for the other step", p.visible(recordBox), true)
	p.chord("KeyB")
	same(t, "the steps", p.stepRows()[1], "2 Press keys B |  | up, down off, remove | chosen")
	clicking(ofStep("keys", 0))(p)
	p.mouse("Pressed", p.middle(".bpop-stage"), 1)
	p.mouse("Released", p.middle(".bpop-stage"), 1)
	p.forward(time.Second)
	same(t, "the box after a click beside it", p.visible(recordBox), false)
	clicking(ofStep("keys", 0), popupCancel)(p)
	p.popupOpen("after Cancel", false)
	p.press("Tab", 0)
	same(t, "the focus moves after the popup is gone", p.seen().Focus != "change:does", true)
}

func TestRecordKeys(t *testing.T) {
	p := newSteps(t, "")
	clicking(addable("keys"))(p)
	p.press("Escape", 0)
	p.focus("without steps after Escape", "pop:search")
	clicking(addable("record"))(p)
	p.focus("while recording", "pop:record")
	same(t, "the box", p.say(recordBox), recordingNow+" / "+windowsKeeps+" / Stop / Esc")
	p.chord("KeyA")
	same(t, "the first step", p.stepRows(), []string{"Press keys A |  | remove"})
	same(t, "the text of the button", p.nowTitled(), "A")
	same(t, "the box after a step", p.visible(recordBox), true)
	p.forward(ms(340))
	p.chord("ControlLeft", "KeyB")
	p.chord("Tab")
	p.chord("Enter")
	p.press("Escape", 0)
	same(t, "the box after Escape", p.visible(recordBox), false)
	p.popupOpen("after Escape", true)
	p.focus("after Escape", "pop:add")
	p.fromNow()
	clicking(popupSave)(p)
	asked := p.asked("saveDeviceProfile")
	want := `"steps":[{"keys":["A"]},{"waitMs":400},{"keys":["LCtrl","B"]},{"keys":["Tab"]},{"keys":["Enter"]}]`
	if len(asked) != 1 || !strings.Contains(asked[0], want) {
		t.Errorf("the saves are %q, want one with %s", asked, want)
	}
}

func TestEndOfRecordKeys(t *testing.T) {
	each(t, map[string]func(*page){
		"after 10 seconds": func(p *page) { p.forward(10 * time.Second) },
		"with Stop":        clicking(recordStop),
		"with Escape":      func(p *page) { p.press("Escape", 0) },
	}, func(t *testing.T, end func(*page)) {
		p := stepsOpen(t, screen{}, object{"state": "Radio"})
		clicking(addStep, addable("record"))(p)
		p.chord("KeyB")
		p.forward(9 * time.Second)
		same(t, "the box after 9 seconds", p.visible(recordBox), true)
		end(p)
		same(t, "the box at the end", p.visible(recordBox), false)
		p.focus("at the end", "pop:add")
		same(t, "the steps", p.stepRows(), []string{"1 Press keys A |  | up off, down, remove | chosen", "2 Press keys B |  | ", "3 Turn a status light on or off | Status light | "})
		p.press("Tab", 0)
		p.focus("Tab goes on", "pop:when:press")
	})
}

func TestSkippedKeys(t *testing.T) {
	const skipped = "Commander can't press these keys, so they were skipped: BrowserBack."
	p := stepsOpen(t, screen{}, nil)
	clicking(addStep, addable("record"))(p)
	p.chord("BrowserBack")
	p.chord("KeyB")
	same(t, "the line in the box", strings.Contains(p.say(recordBox), skipped), true)
	clicking(recordStop)(p)
	same(t, "the steps", p.order(), "AB")
	same(t, "the line after the recording", strings.Contains(p.say(".bdoes"), skipped), true)
	clicking(ofStep("keys", 0))(p)
	same(t, "the line in the next recording", strings.Contains(p.say(".bdoes"), skipped), false)
}

func TestDialogDuringARecording(t *testing.T) {
	alongside(t)
	const question = `(function () {
		var d = document.createElement("dialog"), a = document.createElement("button"), b = document.createElement("button");
		a.dataset.key = "test:a";
		b.dataset.key = "test:b";
		a.textContent = b.textContent = "Yes";
		d.append(a, b);
		document.body.appendChild(d);
		d.showModal();
	}()), 0`
	for name, first := range byName(map[string]string{"one step": ofStep("keys", 0), "a sequence": addStep}) {
		t.Run(name, func(t *testing.T) {
			p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H")}})
			clicking(first)(p)
			if first == addStep {
				clicking(addable("record"))(p)
			}
			p.js(question, nil)
			p.press("Tab", 0)
			p.focus("in the question", "test:b")
			p.press("Enter", 0)
			p.press("Escape", 0)
			p.forward(time.Second)
			var open bool
			p.js(`document.querySelector('[data-key="test:a"]').closest("dialog").open`, &open)
			same(t, "the question is open after Escape", open, false)
			p.popupOpen("after the question", true)
			same(t, "the box after the question", p.visible(recordBox), false)
			same(t, "the steps", p.order(), "H")
		})
	}
	t.Run("the work dialog", func(t *testing.T) {
		p := stepsOpen(t, screen{}, object{"steps": []object{pressing("H")}})
		clicking(addStep, addable("record"))(p)
		p.failSave("not saved")
		same(t, "the dialogs", len(p.seen().Dialogs), 2)
		p.press("Escape", 0)
		p.forward(time.Second)
		same(t, "the dialogs after Escape", len(p.seen().Dialogs), 1)
		p.popupOpen("after Escape", true)
		same(t, "the box after Escape", p.visible(recordBox), false)
		same(t, "the steps", p.order(), "H")
	})
}

func TestRecordingOnTheMousePage(t *testing.T) {
	const record = `[data-key="mp:record:3"]`
	p := open(t, screen{})
	p.visitTab("g703", "g703:buttons")
	clicking(keyed("mp:part:b3"), keyed("mp:choice:3:key"), record)(p)
	same(t, "the button while recording", p.say(record), "Stop")
	p.chord("ControlLeft", "F9")
	same(t, "the button after the keys", p.say(record), "Record")
	same(t, "the keys", p.say(".mpdetail .bcaps"), "Ctrl / F9")
	p.bar("after the keys", "You have unsaved changes in Buttons. / Save / Discard")
}

func TestLayoutOfARecording(t *testing.T) {
	alongside(t)
	cases := map[string]func(*page){
		"keys": func(p *page) { clicking(ofStep("keys", 0))(p); p.down("ControlLeft", "ShiftLeft") },
		"list": func(p *page) {
			clicking(ofStep("keys", 0))(p)
			p.press("Tab", 0)
			p.press("ArrowDown", 0)
			p.press("ArrowDown", 0)
			p.press("Enter", 0)
		},
		"sequence": func(p *page) { clicking(addStep, addable("record"))(p); p.chord("BrowserBack"); p.chord("KeyB") },
		"skipped": func(p *page) {
			clicking(addStep, addable("record"))(p)
			p.chord("BrowserBack")
			clicking(recordStop)(p)
		},
	}
	for name, do := range byName(cases) {
		for _, side := range []struct {
			theme string
			width int
		}{{"dark", 0}, {"light", 0}, {"dark", 480}} {
			t.Run(fmt.Sprint(name, " ", side.theme, " ", side.width), func(t *testing.T) {
				t.Parallel()
				s := screen{theme: side.theme, width: 1150, height: 950}
				if side.width > 0 {
					s.setup = object{"settings": object{"sideWidth": side.width}}
				}
				p := stepsOpen(t, s, nil)
				do(p)
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					p.layout(t, fmt.Sprintf("button recording %s %s %d %d", name, side.theme, side.width, size.width))
				}
			})
		}
	}
}
