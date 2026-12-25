// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestExplanationFollowsTheSizeOfTheWindow, TestExplanationStaysClosedThroughARedraw, TestMixerKeepsItsRows,
		TestRecordingEndsOnAnotherTab, TestMouseThatGoesAwayWhileItIsRead, TestMouseThatGoesAway,
		TestMouseThatGoesAwayWithUnsavedChanges,
	)
}

const serviceHelp = `#main [data-key="displaypad:service:help"]`

func TestExplanationFollowsTheSizeOfTheWindow(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	p.visitTab("displaypad", "displaypad:advanced")
	p.setFocus(serviceHelp)
	before := p.side(".btip")
	for _, size := range []struct{ width, height int }{{900, 600}, {1150, 950}} {
		p.resize(size.width, size.height)
		p.forward(time.Second)
		mark, tip := p.side(serviceHelp), p.side(".btip")
		if width := tip.Right - tip.Left; width != before.Right-before.Left {
			t.Errorf("%d wide: the explanation is %.0f px wide, and was %.0f", size.width, width, before.Right-before.Left)
		}
		if tip.Left > mark.Right || tip.Right < mark.Left || tip.Bottom > float64(size.height) || tip.Right > float64(size.width) {
			t.Errorf("%d wide: the explanation is at %+v, the ? at %+v", size.width, tip, mark)
		}
		if tip.Bottom > mark.Top && tip.Top < mark.Bottom {
			t.Errorf("%d wide: the explanation covers the row of the ?", size.width)
		}
	}
}

func TestExplanationStaysClosedThroughARedraw(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:advanced")
	p.setFocus(serviceHelp)
	says := p.say(".btip")
	p.become("away")
	p.forward(time.Second)
	same(t, "the open explanation after another state", p.say(".btip"), says)
	p.press("Escape", 0)
	p.become(calm)
	p.forward(time.Second)
	p.focus("after another state", "displaypad:service:help")
	same(t, "the closed explanation after another state", p.say(".btip"), "")
	p.press("Tab", 0)
	p.press("Tab", withShift)
	p.focus("after going back", "displaypad:service:help")
	same(t, "the explanation after going back", p.say(".btip"), says)
}

func TestMixerKeepsItsRows(t *testing.T) {
	const levels = "System volume / Speakers / 62% / Programs / Space Trader / 80% / playing / Browser / 30% / muted / Player / 45%"
	p := open(t, screen{})
	p.visitTab("kb7", "mixer")
	same(t, "the volumes", p.say(".mixer-body"), levels)
	mark := func() { p.js(`document.querySelectorAll(".mrow").forEach(function (n) { n.kept = true; })`, nil) }
	kept := func() (n int) {
		p.js(`Array.from(document.querySelectorAll(".mrow")).filter(function (n) { return n.kept; }).length`, &n)
		return n
	}
	program := func(name string, level int, muted, active bool) object {
		return object{"name": name, "level": level, "muted": muted, "active": active}
	}
	mark()
	p.forward(3 * time.Second)
	same(t, "the rows that stay", kept(), 4)
	louder := object{"change": object{"system": object{"level": 40, "muted": true}, "programs": []object{
		program("Space Trader", 10, false, true), program("Browser", 30, false, false), program("Player", 45, false, false),
	}}}
	for range 2 {
		p.next("mixer", louder)
	}
	p.forward(1500 * time.Millisecond)
	same(t, "the new volumes", p.say(".mixer-body"), "System volume / Speakers / 40% / muted / Programs / Space Trader / 10% / playing / Browser / 30% / Player / 45%")
	same(t, "the rows that stay with other volumes", kept(), 4)
	same(t, "what a screen reader hears", p.attribute(".mbar", "aria-valuenow")+" "+p.attribute(".mbar", "aria-valuetext")+" "+p.attribute(".mbar", "class"), "40 40%, muted mbar muted")
	same(t, "the bar", p.attribute(".mfill", "style"), "width: 40%;")
	p.next("mixer", object{"change": object{"programs": []object{program("Browser", 30, false, true)}}})
	p.next("mixer", object{"change": object{"programs": []object{program("Browser", 30, false, true)}}})
	p.forward(2 * time.Second)
	same(t, "the programs that are left", p.say(".mixer-body"), "System volume / Speakers / 62% / Programs / Browser / 30% / playing")
}

func TestRecordingEndsOnAnotherTab(t *testing.T) {
	const record = `[data-key="mp:record:3"]`
	p := open(t, screen{})
	p.visitTab("g703", "g703:buttons")
	clicking(keyed("mp:part:b3"), keyed("mp:choice:3:key"), record)(p)
	same(t, "the button while it records", p.say(record), "Stop")
	bar := p.seen().Bar
	clicking(keyed("tab:g703:pointer"))(p)
	p.chord("KeyQ")
	p.forward(time.Second)
	clicking(keyed("tab:g703:buttons"))(p)
	same(t, "the button afterward", p.say(record), "Record")
	same(t, "what is unsaved", p.seen().Bar, bar)
	p.notShown("the button's key", "Q")
}

func TestMouseThatGoesAwayWhileItIsRead(t *testing.T) {
	p := open(t, screen{})
	p.next("mouse", object{"wait": true, "early": true})
	p.visitTab("g703", "")
	for range 2 {
		p.next("mouse", object{"change": changes(t, "mouse away")["mouse"]})
	}
	p.become("nothing connected")
	p.forward(time.Second)
	p.release("mouse", 1)
	p.forward(time.Second)
	same(t, "the page", p.say("#main .pline"), "G703 not connected. / Turn it on, or plug in its receiver.")
}

func TestMouseThatGoesAway(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("g703", "g703:buttons")
	for range 2 {
		p.next("mouse", object{"change": changes(t, "mouse away")["mouse"]})
	}
	p.become("nothing connected")
	p.forward(time.Second)
	same(t, "the page", p.say("#main .pline"), "G703 not connected. / Turn it on, or plug in its receiver.")
	same(t, "the tabs", p.visible(keyed("tab:g703:buttons")), false)
}

func TestMouseThatGoesAwayWithUnsavedChanges(t *testing.T) {
	const (
		notice = "G703 not connected. / Turn it on, or plug in its receiver."
		chosen = `[data-key="mp:default:2"]`
	)
	away := changes(t, "mouse away")["mouse"]
	notConnected := object{"change": object{"ok": false, "refused": "notFound", "error": "", "mouse": away}}
	start := func(t *testing.T) (*page, string) {
		p := open(t, screen{})
		p.visitTab("g703", "g703:pointer")
		p.click(chosen)
		p.forward(time.Second)
		bar := p.seen().Bar
		p.become("nothing connected")
		p.forward(time.Second)
		same(t, "the page", p.say("#main .pline"), notice)
		same(t, "the changes", p.state(chosen), "true")
		same(t, "what is unsaved", p.seen().Bar, bar)
		return p, bar
	}
	each(t, map[string]func(t *testing.T){
		"Save while it is away": func(t *testing.T) {
			p, bar := start(t)
			p.next("saveMouse", notConnected)
			p.click(saveButton)
			p.forward(time.Second)
			same(t, "the page after Save", p.say("#main .pline"), notice)
			same(t, "the changes after Save", p.state(chosen), "true")
			same(t, "what is unsaved after Save", p.seen().Bar, bar)
			same(t, "the errors after Save", p.seen().Errors, []string{})
			p.become(calm)
			p.forward(time.Second)
			same(t, "the notice once the mouse is back", p.visible("#main .pline"), false)
			same(t, "the changes once the mouse is back", p.state(chosen), "true")
			p.click(saveButton)
			p.forward(time.Second)
			same(t, "the calls that save", len(p.asked("saveMouse")), 2)
			same(t, "what is unsaved in the end", p.seen().Bar, "")
		},
		"Discard while it is away": func(t *testing.T) {
			p, _ := start(t)
			p.next("mouse", object{"change": away})
			p.click(saveDiscard)
			p.forward(time.Second)
			same(t, "the page after Discard", p.say("#main .pline"), notice)
			same(t, "the tabs after Discard", p.visible(keyed("tab:g703:pointer")), false)
			same(t, "what is unsaved after Discard", p.seen().Bar, "")
		},
		"Save finds out": func(t *testing.T) {
			p := open(t, screen{})
			p.visitTab("g703", "g703:pointer")
			p.click(chosen)
			p.forward(time.Second)
			bar := p.seen().Bar
			p.next("saveMouse", notConnected)
			p.click(saveButton)
			p.forward(time.Second)
			same(t, "the page", p.say("#main .pline"), notice)
			same(t, "the changes", p.state(chosen), "true")
			same(t, "what is unsaved", p.seen().Bar, bar)
		},
	}, func(t *testing.T, run func(t *testing.T)) { run(t) })
}
