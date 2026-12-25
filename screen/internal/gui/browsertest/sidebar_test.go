// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

const (
	grip     = "#side-grip"
	kb7Away  = "KB7 not connected"
	padAway  = "DisplayPad not connected"
	longTip  = "KB7 not responding / Close the menu on the KB7's screen. / If that doesn't help, unplug the KB7 and plug it back in."
	kb7Row   = `[data-key="nav:kb7"]`
	kb7Mark  = kb7Row + " .nav-mark"
	padMark  = `[data-key="nav:displaypad"] .nav-mark`
	describe = `(document.querySelector('[data-key="nav:kb7"]').getAttribute("aria-describedby") || "")`
)

func (p *page) tip(when, want string) {
	p.t.Helper()
	same(p.t, "the popover "+when, p.seen().Tip, want)
}

func TestPointerOnAMark(t *testing.T) {
	p := open(t, screen{state: "nothing connected"})
	p.hover(kb7Mark)
	p.tip("on the mark", kb7Away)
	var described string
	p.js(describe, &described)
	same(t, "what describes the row", described, "nav-tip")
	p.pointAway()
	p.forward(ms(299))
	p.tip("299 ms after the pointer left", kb7Away)
	p.forward(ms(1))
	p.tip("300 ms after the pointer left", "")
	p.js(describe, &described)
	same(t, "what describes the row in the end", described, "")

	p.hover(kb7Mark)
	p.pointAway()
	p.forward(ms(200))
	p.hover("#nav-tip")
	p.forward(time.Minute)
	p.tip("with the pointer on it", kb7Away)
	p.hover(padMark)
	p.tip("on the next mark", padAway)
	p.press("Escape", 0)
	p.tip("after Escape", "")
}

func TestPointerOnARowAndADot(t *testing.T) {
	p := open(t, screen{state: "away"})
	p.hover(kb7Row + " .label")
	p.tip("on the name", "")
	p.hover(padMark)
	p.tip("on a green dot", "")
	p.click(keyed("nav:displaypad"))
	p.click(kb7Row + " .label")
	p.forward(time.Second)
	p.tip("after a click on the row", "")
	same(t, "the page", p.seen().Page, "kb7")
}

func TestKeyboardOnARow(t *testing.T) {
	p := open(t, screen{state: "nothing connected"})
	p.setFocus(keyed("nav:new"))
	p.press("Tab", 0)
	p.focus("after Tab", "nav:kb7")
	p.tip("after Tab", kb7Away)
	p.press("Escape", 0)
	p.tip("after Escape", "")
	p.become("not responding")
	p.focus("after a redraw", "nav:kb7")
	p.tip("after Escape and a redraw", "")
	p.press("Tab", 0)
	p.press("Tab", withShift)
	p.focus("after going and coming back", "nav:kb7")
	p.tip("after going and coming back", longTip)
	p.press("Tab", withShift)
	p.focus("on the row above", "nav:new")
	p.tip("on the row above", "")
}

func TestPopoverThroughARedraw(t *testing.T) {
	p := open(t, screen{state: "away"})
	p.hover(kb7Mark)
	p.become("not responding")
	p.forward(time.Minute)
	p.tip("with the new state", longTip)
	p.become(calm)
	p.tip("once the KB7 works", "")
	p.pointAway()

	p.setFocus(keyed("nav:new"))
	p.press("Tab", 0)
	p.become("away")
	p.focus("after the redraw", "nav:kb7")
	p.tip("on a row that had the focus before its mark came", "")
	p.press("Tab", 0)
	p.press("Tab", withShift)
	p.tip("after going and coming back", kb7Away)
	p.hover(padMark)
	p.tip("with the pointer on a dot", kb7Away)
}

func (p *page) width(when string, want int) {
	p.t.Helper()
	same(p.t, "the sidebar's width "+when, p.seen().Side, want)
}

func (p *page) widthsSaved(when string, want ...string) {
	p.t.Helper()
	p.forward(time.Second)
	same(p.t, "the widths saved "+when, p.asked("saveSettings"), want)
}

func TestSidebarWidthByDragging(t *testing.T) {
	p := open(t, screen{})
	p.width("at first", 232)
	p.drag(grip, 60, func() {
		p.width("during the drag", 292)
		p.widthsSaved("during the drag")
	})
	p.widthsSaved("after the drag", `saveSettings {"sideWidth":292}`)
	p.drag(grip, -400, func() {})
	p.width("dragged too far left", 180)
	p.drag(grip, 700, func() {})
	p.width("dragged too far right", 480)
	p.forward(time.Second)
	p.fromNow()
	at := p.middle(grip)
	p.mouse("Moved", at, 0)
	for clicks := 1; clicks <= 2; clicks++ {
		p.mouse("Pressed", at, clicks)
		p.mouse("Released", at, clicks)
	}
	p.width("after a double click", 232)
	p.widthsSaved("after a double click", `saveSettings {"sideWidth":232}`)
}

func TestEscapeDuringADrag(t *testing.T) {
	p := open(t, screen{})
	p.drag(grip, 60, func() {
		p.press("Escape", 0)
		p.width("after Escape", 232)
	})
	p.width("after the pointer let go", 232)
	p.widthsSaved("in the end")
}

func TestSidebarWidthWithKeys(t *testing.T) {
	p := open(t, screen{})
	p.setFocus(grip)
	p.keyDown("ArrowRight", 0)
	p.keyDown("ArrowRight", 0)
	p.width("after two steps", 248)
	p.widthsSaved("while the key is down")
	p.keyUp("ArrowRight", 0)
	p.widthsSaved("after the key went up", `saveSettings {"sideWidth":248}`)
	p.fromNow()
	p.press("Home", 0)
	p.width("after Home", 180)
	p.press("End", 0)
	p.width("after End", 480)
	p.press("ArrowLeft", 0)
	p.width("after a step back", 472)
	p.widthsSaved("in turn", `saveSettings {"sideWidth":180}`, `saveSettings {"sideWidth":480}`, `saveSettings {"sideWidth":472}`)
	p.fromNow()
	p.press("ArrowLeft", withCtrl)
	p.width("after Ctrl and a key", 472)
	p.widthsSaved("after Ctrl and a key")
}

func TestSidebarWidthInANarrowWindow(t *testing.T) {
	p := open(t, screen{width: 900, height: 760, setup: object{"settings": object{"sideWidth": 400}}})
	p.width("beside the page's room", 300)
	p.setFocus(grip)
	p.press("Tab", 0)
	p.widthsSaved("when the focus only passes")
	p.resize(1440, 900)
	p.width("in a wider window", 400)
}

func TestSidebarWidthNotSaved(t *testing.T) {
	p := open(t, screen{})
	p.next("saveSettings", object{"error": "saveSettings: the drive is full"})
	p.drag(grip, 60, func() {})
	p.width("after a save that failed", 292)
	p.widthsSaved("at first", `saveSettings {"sideWidth":292}`)
	p.drag(grip, 0, func() {})
	p.widthsSaved("at the next release", `saveSettings {"sideWidth":292}`, `saveSettings {"sideWidth":292}`)
	p.drag(grip, 0, func() {})
	p.widthsSaved("once it went through", `saveSettings {"sideWidth":292}`, `saveSettings {"sideWidth":292}`)
}
