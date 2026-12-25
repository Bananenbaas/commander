// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func (p *page) titles() string {
	p.t.Helper()
	var out []string
	p.js(`Array.from(document.querySelectorAll(".bgrid .bplace")).map(function (n) { return n.classList.contains("empty") ? "" : n.getAttribute("aria-label") || ""; })`, &out)
	return strings.Join(out, "|")
}

func TestStateDuringADragOfASlider(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("motherboard", "")
	p.drag(`[data-key="motherboard:brightness"]`, -30, func() {
		p.become("away")
		p.forward(time.Second)
		got := p.seen()
		same(t, "the status during the drag", got.Status, goesOn)
		same(t, "the KB7's mark during the drag", got.Marks["kb7"], "ok")
	})
	got := p.seen()
	same(t, "the status after the drag", got.Status, "KB7 not connected")
	same(t, "the KB7's mark after the drag", got.Marks["kb7"], "off: KB7 not connected")
	same(t, "the bar after the drag", got.Bar, "You have unsaved changes in X570 AORUS MASTER. / Save / Discard")
	if v := p.value(`[data-key="motherboard:brightness"]`); v == "80" {
		t.Error("the slider did not move")
	}
}

func TestStateDuringADragOfAButton(t *testing.T) {
	each(t, map[string]struct{ page, tab, from, to, bar string }{
		"to an empty place": {"kb7", "buttons", ".bgrid .bplace:nth-child(1)", ".bgrid .bplace:nth-child(9)", "You have unsaved changes in Buttons. / Save / Discard"},
		"on the DisplayPad": {"displaypad", "displaypad:buttons", ".bgrid .bplace:nth-child(1)", ".bgrid .bplace:nth-child(2)", "You have unsaved changes in DisplayPad. / Save / Discard"},
	}, func(t *testing.T, c struct{ page, tab, from, to, bar string }) {
		p := open(t, screen{oldButtons: true})
		p.visitTab(c.page, c.tab)
		before := p.titles()
		p.dragAndDrop(c.from, c.to, func() {
			p.become("away")
			p.forward(time.Second)
			same(t, "the status during the drag", p.seen().Status, goesOn)
		})
		got := p.seen()
		same(t, "the status after the drag", got.Status, "KB7 not connected")
		same(t, "the bar after the drag", got.Bar, c.bar)
		if p.titles() == before {
			t.Errorf("nothing moved: %s", before)
		}
	})
}

func (p *page) dragAndDrop(from, to string, during func()) {
	p.t.Helper()
	p.dragWith(0, from, to, during)
}

func (p *page) dragWith(modifiers int, from, to string, during func()) {
	p.t.Helper()
	p.do("Input.setInterceptDrags", object{"enabled": true})
	at, end := p.middle(from), p.middle(to)
	p.mouse("Moved", at, 0)
	p.mouse("Pressed", at, 1)
	at.X, at.Y = at.X+12, at.Y+12
	p.mouse("Moved", at, 1)
	var data json.RawMessage
	select {
	case data = <-p.dragged:
	case <-time.After(answerTime):
		p.t.Fatal("no drag began")
	}
	send := func(kind string) {
		p.do("Input.dispatchDragEvent", object{"type": kind, "x": end.X, "y": end.Y, "data": data, "modifiers": modifiers})
	}
	send("dragEnter")
	send("dragOver")
	during()
	send("dragOver")
	send("drop")
	p.mouse("Released", end, 1)
	p.forward(time.Second)
}

func TestPageOfADeviceThatGoesAway(t *testing.T) {
	each(t, map[string]struct{ page, tab, state, next, nextTab string }{
		"the DisplayPad":       {"displaypad", "displaypad:screen", "without pad", "kb7", "buttons"},
		"the KB7":              {"kb7", "lighting", "without KB7", "g703", "g703:buttons"},
		"every device":         {"g703", "", "all off", "settings", "Settings:devices"},
		"another page's":       {"updates", "", "without KB7", "updates", ""},
		"a game profile stays": {"desktop", "", "all off", "desktop", ""},
	}, func(t *testing.T, c struct{ page, tab, state, next, nextTab string }) {
		p := open(t, screen{})
		p.visitTab("g703", "")
		p.visitTab(c.page, c.tab)
		p.become(c.state)
		p.forward(time.Second)
		got := p.seen()
		same(t, "the page", got.Page+" "+got.Tab, c.next+" "+c.nextTab)
		same(t, "the errors", got.Errors, []string{})
	})
}

func TestRenameWhileTyping(t *testing.T) {
	const field = `[data-key="rename:g703:name"]`
	p := open(t, screen{})
	p.visitTab("g703", "")
	p.click(keyed("rename:g703"))
	p.focus("after Rename", "rename:g703:name")
	p.do("Input.insertText", object{"text": "my mo"})
	p.become("not responding")
	p.forward(time.Second)
	p.focus("after a state", "rename:g703:name")
	same(t, "the text after a state", p.value(field), "my mo")
	p.do("Input.insertText", object{"text": "use"})
	p.fromNow()
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the calls", p.asked("renameDevice"), []string{`renameDevice {"id":"g703","name":"my mouse"}`})
	same(t, "the heading", p.say("h1"), "my mouse")
	same(t, "the row", p.say(keyed("nav:g703")+" .label"), "my mouse")
	p.focus("after Enter", "")

	p.click(keyed("rename:g703"))
	same(t, "the text of the open field", p.value(field), "my mouse")
	p.do("Input.insertText", object{"text": "other"})
	p.press("Escape", 0)
	p.focus("after Escape", "rename:g703")
	same(t, "the heading after Escape", p.say("h1"), "my mouse")

	p.click(keyed("rename:g703"))
	p.fromNow()
	p.click(".rename .bsmall")
	p.forward(time.Second)
	same(t, "the calls for the product's name", p.asked("renameDevice"), []string{`renameDevice {"id":"g703","name":""}`})
	same(t, "the heading with the product's name", p.say("h1"), "G703")
}
