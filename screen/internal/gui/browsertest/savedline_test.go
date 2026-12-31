// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestLineAfterASaveOfEveryPage, TestFailedSaveOpensItsPage, TestReasonOfAFailedSaveComesIntoView)
}

func TestLineAfterASaveOfEveryPage(t *testing.T) {
	const later = "Saved. The KB7 will get your changes when you restore your Commander settings."
	type lines struct{ resting, unsent string }
	kb7, game := lines{later, notSent}, lines{"", notSent}
	says := map[string]lines{
		"KB7, Buttons": kb7, "KB7, Lighting": kb7, "KB7, Screen": kb7, "KB7, places": kb7,
		"game profile": game, "new game profile": game,
	}
	for name := range byName(says) {
		if savedPages[name].page == "" {
			t.Errorf("%q is no page with a save", name)
		}
	}
	for name, c := range byName(savedPages) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			after := func(s screen, plan object) string {
				p := open(t, s)
				p.visitTab(c.page, c.tab)
				c.change(p)
				p.forward(time.Second)
				if plan != nil {
					p.next("saveEnd", plan)
				}
				p.fromNow()
				clicking(saveButton)(p)
				same(t, "the number of saves", len(p.asked(c.call)), 1)
				p.bar("after the save", "")
				return p.seen().Saved
			}
			same(t, "the line while Commander leaves the KB7 alone", after(screen{state: "rest"}, nil), says[name].resting)
			same(t, "the line when the save does not end", after(screen{}, object{"error": "busy"}), says[name].unsent)
		})
	}
}

func TestFailedSaveOpensItsPage(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:screen")
	p.setFocus("#dp-bright")
	p.press("Home", 0)
	p.forward(time.Second)
	p.become("without pad")
	p.forward(time.Second)
	p.become(calm)
	p.forward(time.Second)
	same(t, "the page before the save", p.seen().Page, "kb7")
	p.bar("before the save", "You have unsaved changes in DisplayPad. / Save / Discard")
	p.next("saveDisplayPad", object{"file": "save.failed"})
	clicking(saveButton)(p)
	got := p.seen()
	same(t, "the page after the save", got.Page, "displaypad")
	same(t, "the tab after the save", got.Tab, "displaypad:screen")
	same(t, "the bar after the save", got.Bar, "You have unsaved changes in Screen. / Save / Discard")
	same(t, "the errors", got.Errors, []string{"Could not save. The drive is full."})
}

func TestReasonOfAFailedSaveComesIntoView(t *testing.T) {
	each(t, map[string]struct {
		page, tab, reason string
		before            func(*page)
	}{
		"an error": {"displaypad", "displaypad:screen", "#main .note.error:not([hidden])", func(p *page) {
			savedPages["DisplayPad, Screen"].change(p)
			p.next("saveDisplayPad", object{"file": "save.failed"})
		}},
		"a notice": {"g703", "g703:pointer", "#main .mpproblem", func(p *page) {
			p.silent("mouse", func(p *page) {
				p.wake()
				savedPages["G703, Sensitivity"].change(p)
			})
			p.next("mouse", object{"change": object{"inCharge": "ghub", "profile": nil}})
			p.release("alive", 1)
		}},
	}, func(t *testing.T, c struct {
		page, tab, reason string
		before            func(*page)
	}) {
		p := open(t, screen{width: 1000, height: 420})
		p.visitTab(c.page, c.tab)
		c.before(p)
		p.forward(time.Second)
		p.js(`document.getElementById("main").scrollTop = 1e6`, nil)
		p.forward(time.Second)
		isSeen := func() bool {
			line, bar := p.side(c.reason), p.side(".savebar")
			return line.Top >= p.side("#main").Top && line.Bottom <= bar.Top
		}
		if c.reason == "#main .mpproblem" {
			same(t, "in view before the save", isSeen(), false)
		}
		clicking(saveButton)(p)
		same(t, "in view after the save", isSeen(), true)
	})
}
