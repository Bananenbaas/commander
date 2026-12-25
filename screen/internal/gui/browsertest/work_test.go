// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

const (
	atWork    = "Working on the KB7 / One moment / Keep the keyboard plugged in. This closes by itself when it is done."
	sending7  = "Working on the KB7 / Sending pictures to the KB7: 7 of 13 / Keep the keyboard plugged in. This closes by itself when it is done."
	sending8  = "Working on the KB7 / Sending pictures to the KB7: 8 of 13 / Keep the keyboard plugged in. This closes by itself when it is done."
	mouseWork = "Working on the G703 / One moment / Keep the mouse switched on. This closes by itself when it is done."
	notSaved  = "Could not save to the KB7. The KB7 isn't responding. Your changes are kept in Commander and go to the KB7 when it responds again. / Close the menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it back in. / Try again / Close"
	silent    = "Commander isn't responding. It was working on the KB7."
	goesOn    = "Running · Space Trader"
)

func TestWorkDialogComesAndGoes(t *testing.T) {
	p := open(t, screen{})
	p.become("applying")
	p.forward(ms(149))
	p.dialog("after 149 ms", "")
	p.forward(ms(1))
	p.dialog("after 150 ms", atWork)
	p.become("sending 7")
	p.dialog("with a count", sending7)
	p.become("sending 8")
	p.dialog("with the next count", sending8)
	p.become(calm)
	p.dialog("right after the work", sending8)
	p.forward(ms(399))
	p.dialog("399 ms after it came", sending8)
	p.forward(ms(1))
	p.dialog("400 ms after it came", "")
}

func TestWorkDialogStaysAwayForShortWork(t *testing.T) {
	p := open(t, screen{})
	p.become("applying")
	p.forward(ms(149))
	p.become(calm)
	p.forward(time.Second)
	p.dialog("after work of 149 ms", "")
	p.become("applying")
	p.forward(time.Second)
	p.become(calm)
	p.dialog("after work of a second", "")
}

func TestWorkDialogGoesOnWithNewWork(t *testing.T) {
	p := open(t, screen{})
	p.become("applying")
	p.forward(ms(150))
	p.become(calm)
	p.forward(ms(200))
	p.become("reloading")
	p.forward(ms(600))
	p.dialog("while the KB7 is away after the save", atWork)
	p.become(calm)
	p.dialog("with the KB7 back", "")
}

func TestWorkDialogGivesTheFocusBack(t *testing.T) {
	each(t, map[string]struct{ page, tab, from, to string }{
		"to a control":              {"g703", "g703:pointer", keyed("mp:rate"), "mp:rate"},
		"to a control drawn again":  {"settings", "Settings:general", keyed("checkUpdates"), "checkUpdates"},
		"to a row of the sidebar":   {"kb7", "", keyed("nav:kb7"), "nav:kb7"},
		"to a tab":                  {"kb7", "lighting", keyed("tab:lighting"), "tab:lighting"},
		"to the tab, from nothing":  {"kb7", "lighting", "", "tab:lighting"},
		"to the row, without a tab": {"updates", "", "", "nav:updates"},
	}, func(t *testing.T, c struct{ page, tab, from, to string }) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		if c.from == "" {
			p.js("document.activeElement.blur()", nil)
			p.focus("at first", "")
		} else {
			p.setFocus(c.from)
		}
		p.become("applying")
		p.forward(ms(200))
		p.focus("during the work", "work")
		p.become("changed, applying")
		p.focus("after a redraw", "work")
		p.become(calm)
		p.forward(time.Second)
		p.dialog("after the work", "")
		p.focus("after the work", c.to)
	})
}

func TestWorkDialogHoldsTheWindow(t *testing.T) {
	p := open(t, screen{})
	p.become("applying")
	p.forward(time.Second)
	p.press("Escape", 0)
	p.forward(time.Second)
	p.dialog("after Escape", atWork)
	p.mouse("Pressed", p.middle(keyed("nav:updates")), 1)
	p.mouse("Released", p.middle(keyed("nav:updates")), 1)
	p.press("Tab", 0)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.dialog("after a click and Enter", atWork)
	same(t, "the page", p.seen().Page, "kb7")
}

func (p *page) failSave(state string) {
	p.t.Helper()
	p.become("applying")
	p.forward(time.Second)
	p.become(state)
}

func TestFailedSaveCloses(t *testing.T) {
	each(t, map[string]func(*page){
		"with Escape": func(p *page) { p.press("Escape", 0) },
		"with Close":  func(p *page) { p.click(dialogCancel) },
	}, func(t *testing.T, end func(*page)) {
		p := open(t, screen{})
		p.setFocus(keyed("tab:buttons"))
		p.failSave("not saved")
		p.dialog("after the failed save", notSaved)
		p.focus("after the failed save", "button Try again")
		p.become("not saved")
		p.dialog("after another state", notSaved)
		p.fromNow()
		end(p)
		p.dialog("after it was closed", "")
		p.focus("after it was closed", "tab:buttons")
		p.become("not saved")
		p.forward(time.Minute)
		p.dialog("after the same failed save again", "")
		same(t, "the saves asked", p.asked("saveToKB7"), []string{})
		same(t, "the notices", p.seen().Notices, []string{"Not sent to the KB7 yet. It goes there when the KB7 responds again. / Try again"})
	})
}

func TestFailedSaveShowsAtOnce(t *testing.T) {
	p := open(t, screen{})
	p.become("not saved")
	p.dialog("without any wait", notSaved)
}

func TestFailedSaveFromBeforeTheWindow(t *testing.T) {
	p := open(t, screen{state: "not saved"})
	p.dialog("when the window opens", "")
	p.become("not saved 2")
	p.dialog("after the next failed save", notSaved)
}

func TestTryAgain(t *testing.T) {
	const asks = `saveToKB7 {"device":"kb7"}`
	each(t, map[string]struct {
		plan object
		then func(*testing.T, *page)
	}{
		"works": {nil, func(t *testing.T, p *page) {
			p.dialog("right after the click", atWork)
			p.focus("right after the click", "work")
			p.become("sending 7")
			p.dialog("during the work", sending7)
			p.become("saved")
			p.dialog("after the work", "")
			same(t, "the line", p.seen().Saved, "Saved to the KB7. 3 pictures sent, 9 unchanged.")
		}},
		"fails again": {nil, func(t *testing.T, p *page) {
			p.become("applying")
			p.dialog("during the work", atWork)
			p.become("not saved 2")
			p.dialog("after the next failure", notSaved)
			p.focus("after the next failure", "button Try again")
		}},
		"gets no answer": {object{"wait": true}, func(t *testing.T, p *page) {
			p.forward(ms(14900))
			p.dialog("after 14.9 s", atWork)
			p.forward(ms(200))
			p.dialog("after 15.1 s", "")
			p.release("saveToKB7", 1)
			p.forward(time.Second)
			p.dialog("after the late answer", "")
		}},
		"is taken but never shown": {nil, func(t *testing.T, p *page) {
			p.forward(ms(14900))
			p.dialog("after 14.9 s", atWork)
			p.forward(ms(200))
			p.dialog("after 15.1 s", "")
		}},
		"is refused": {object{"file": "save.failed"}, func(t *testing.T, p *page) {
			p.forward(ms(10))
			p.dialog("after the refusal", notSaved)
		}},
		"ends in an error": {object{"error": "saveToKB7: something broke"}, func(t *testing.T, p *page) {
			p.forward(ms(10))
			p.dialog("after the error", notSaved)
		}},
		"finds the connection gone": {object{"error": "not connected"}, func(t *testing.T, p *page) {
			p.forward(ms(10))
			p.dialog("without a connection", "")
		}},
	}, func(t *testing.T, c struct {
		plan object
		then func(*testing.T, *page)
	}) {
		p := open(t, screen{})
		p.failSave("not saved")
		p.fromNow()
		if c.plan != nil {
			p.next("saveToKB7", c.plan)
		}
		p.click(dialogGo)
		same(t, "the saves asked", p.asked("saveToKB7"), []string{asks})
		c.then(t, p)
		same(t, "the saves asked in the end", p.asked("saveToKB7"), []string{asks})
	})
}

func TestCloseWhileTheKB7IsAway(t *testing.T) {
	p := open(t, screen{})
	p.failSave("not saved, reloading")
	p.dialog("after the failed save", notSaved)
	p.click(dialogCancel)
	p.dialog("after Close", "")
	p.become("not saved, reloading")
	p.forward(time.Minute)
	p.dialog("while the KB7 stays away", "")
	p.become("sending 7")
	p.forward(ms(150))
	p.dialog("with new work", sending7)
	p.become("reloading")
	p.forward(time.Second)
	p.dialog("while the KB7 is away after the new work", atWork)
	p.become(calm)
	p.dialog("with the KB7 back", "")
}

func (p *page) workBegins() {
	p.t.Helper()
	p.become("applying")
	p.forward(ms(150))
	p.dialog("at the start", atWork)
	p.fromNow()
}

func TestSilentCommanderThatAnswers(t *testing.T) {
	p := open(t, screen{})
	p.workBegins()
	p.forward(ms(19900))
	same(t, "asked within 20 s", p.asked("alive"), []string{})
	p.forward(ms(200))
	same(t, "asked after 20 s", p.asked("alive"), []string{"alive"})
	p.forward(ms(20000))
	p.dialog("40 s after it came", atWork)
	same(t, "asked 20 s after the answer", p.asked("alive"), []string{"alive", "alive"})
	same(t, "the status", p.seen().Status, "Saving to the KB7")
}

func TestWorkEventsAreASignOfLife(t *testing.T) {
	p := open(t, screen{})
	p.workBegins()
	for range 12 {
		p.forward(5 * time.Second)
		p.js(`standIn.emit("work", { work: [{ device: "kb7", call: "", ms: 5000 }] })`, nil)
	}
	same(t, "asked in a minute", p.asked("alive"), []string{})
	p.dialog("after a minute", atWork)
}

func TestSilentCommanderThatDoesNotAnswer(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(keyed("tab:buttons"))
	p.next("alive", object{"wait": true})
	p.workBegins()
	p.forward(ms(24900))
	p.dialog("after 24.9 s", atWork)
	p.forward(ms(200))
	got := p.seen()
	same(t, "the dialog after 25 s", got.dialog(), "")
	same(t, "the errors", got.Errors, []string{silent})
	same(t, "the status", got.Dot+", "+got.Status, "dot bad, Commander not responding")
	same(t, "the focus", got.Focus, "tab:buttons")
	p.visitTab("game:profiles/space-trader.toml", "")
	same(t, "the errors after a call that was answered", p.seen().Errors, []string{})
	p.dialog("after a call that was answered", atWork)
	p.become(calm)
	p.forward(time.Second)
	got = p.seen()
	same(t, "the dialog in the end", got.dialog(), "")
	same(t, "the status in the end", got.Dot+", "+got.Status, "dot ok, "+goesOn)
}

func TestSilenceNamesTheDeviceOfTheWork(t *testing.T) {
	each(t, map[string]struct{ event, want string }{
		"none known":   {`{ work: [] }`, silent},
		"DisplayPad":   {`{ work: [{ device: "displaypad", call: "saveDisplayPad", ms: 100 }] }`, "Commander isn't responding. It was working on the DisplayPad."},
		"not a device": {`{ work: [{ device: "", call: "settings", ms: 100 }, { device: "toaster", call: "", ms: 1 }] }`, silent},
	}, func(t *testing.T, c struct{ event, want string }) {
		p := open(t, screen{})
		p.next("alive", object{"wait": true})
		p.workBegins()
		p.js(`standIn.emit("work", `+c.event+`)`, nil)
		p.forward(26 * time.Second)
		same(t, "the errors", p.seen().Errors, []string{c.want})
	})
}

func (p *page) sleep(d time.Duration) {
	p.t.Helper()
	p.js("testClock.sleep("+text(p.t, d.Milliseconds())+")", nil)
	p.look()
}

func TestLateTimers(t *testing.T) {
	p := open(t, screen{})
	p.next("alive", object{"wait": true})
	p.next("alive", object{"wait": true})
	p.workBegins()
	p.sleep(time.Hour)
	same(t, "asked after an hour asleep", p.asked("alive"), []string{"alive"})
	p.dialog("after an hour asleep", atWork)
	p.sleep(time.Hour)
	same(t, "asked after the next hour", p.asked("alive"), []string{"alive", "alive"})
	p.dialog("after the next hour", atWork)
	p.forward(ms(4900))
	p.dialog("4.9 s after the second question", atWork)
	p.forward(ms(200))
	p.dialog("5.1 s after the second question", "")
	same(t, "the errors", p.seen().Errors, []string{silent})
}

func TestConnectionLost(t *testing.T) {
	p := open(t, screen{})
	p.next("alive", object{"error": "bridge: connection closed"})
	p.workBegins()
	p.forward(ms(20100))
	p.dialog("without a connection", "")
	same(t, "the errors", p.seen().Errors, []string{})
	p.become("applying")
	p.forward(ms(150))
	p.dialog("after a word from Commander", atWork)
}

func TestMouseWork(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("g703", "g703:pointer")
	p.next("saveMouse", object{"after": 5000})
	p.click(keyed("mp:default:2"))
	p.forward(time.Second)
	p.click(saveButton)
	p.forward(ms(200))
	p.dialog("during the save", mouseWork)
	p.become("applying")
	p.dialog("with work on the KB7 as well", mouseWork)
	p.forward(5 * time.Second)
	p.dialog("after the save, during the KB7's work", atWork)
	p.become(calm)
	p.forward(time.Second)
	p.dialog("after all work", "")
	p.focus("after all work, with the Save button gone", "tab:g703:pointer")
}
