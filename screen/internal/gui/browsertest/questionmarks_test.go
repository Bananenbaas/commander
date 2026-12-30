// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestQuestionMarksOpenByKeyboard, TestQuestionMarkThatGoes, TestPointerOnAnExplanation, TestExplanationUnderThePointerThroughARedraw, TestExplanationIsOutOfTheWay)
}

const questionMarks = `(function () {
	var all = Array.from(document.querySelectorAll("#main *")).filter(function (n) {
		return !n.children.length && n.textContent.trim() === "?" && testPage.shows(n);
	});
	all.forEach(function (n, i) { n.setAttribute("data-mark", i); });
	return all.map(function (n) {
		var about = document.getElementById(n.getAttribute("aria-describedby") || "");
		return { is: n.tagName + " " + n.tabIndex, name: n.getAttribute("aria-label") || "", title: n.title, says: about ? about.textContent : "" };
	});
}())`

func (p *page) checkQuestionMarks(t *testing.T, where string) int {
	t.Helper()
	var marks []struct{ Is, Name, Title, Says string }
	p.js(questionMarks, &marks)
	for i, m := range marks {
		mark := fmt.Sprintf(`#main [data-mark="%d"]`, i)
		at := fmt.Sprintf("%s, the ? %d (%s)", where, i, m.Name)
		same(t, at+": the control", m.Is, "BUTTON 0")
		if m.Name == "" || m.Name == "?" || m.Says == "" || m.Title != "" {
			t.Errorf("%s has the name %q, the explanation %q, and the title %q", at, m.Name, m.Says, m.Title)
			continue
		}
		p.setFocus(mark)
		same(t, at+": with the focus", p.say(".btip"), m.Says)
		p.press("Escape", 0)
		same(t, at+": after Escape", p.say(".btip"), "")
		p.js("document.activeElement.blur()", nil)
		p.hover(mark)
		same(t, at+": under the pointer", p.say(".btip"), m.Says)
		p.press("Escape", 0)
		same(t, at+": under the pointer, after Escape", p.say(".btip"), "")
		p.pointAway()
	}
	return len(marks)
}

func TestQuestionMarksOpenByKeyboard(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	for page, tabs := range byName(map[string]map[string]int{
		"desktop": {"": 3}, aGame: {"": 3}, "new": {"": 3},
		"kb7":        {"lighting": 1},
		"displaypad": {"displaypad:buttons": 1, "displaypad:screen": 1, "displaypad:advanced": 1},
		"g703":       {"g703:lighting": 1, "g703:advanced": 1},
		"settings":   {"Settings:general": 2},
	}) {
		for tab, want := range byName(tabs) {
			p.visitTab(page, tab)
			same(t, "the question marks on "+page+" "+tab, p.checkQuestionMarks(t, page+" "+tab), want)
		}
	}
	p.openLayers()
	for n, want := range byName(map[int]int{1: 2, 2: 2, 3: 1, 4: 1}) {
		p.selectLayer(n)
		same(t, fmt.Sprint("the question marks with layer ", n), p.checkQuestionMarks(t, fmt.Sprint("layer ", n)), want)
	}
	p = open(t, screen{width: 1150, height: 950, setup: pluginUpdateSetup(true)})
	p.visitTab("settings", "Settings:plugins")
	same(t, "one explanation per plugin", p.checkQuestionMarks(t, "plugins"), 2)
}

func TestQuestionMarkThatGoes(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:advanced")
	p.setFocus(keyed("displaypad:service:help"))
	if p.say(".btip") == "" {
		t.Fatal("the explanation does not show")
	}
	p.visitTab("displaypad", "displaypad:buttons")
	p.setFocus(keyed("displaypad:service:help"))
	p.js(`document.querySelector("#main [data-key='displaypad:service:help']").remove()`, nil)
	p.forward(time.Second)
	same(t, "the explanation of a mark that is gone", p.say(".btip"), "")
}

func TestPointerOnAnExplanation(t *testing.T) {
	each(t, map[string]struct {
		open func(*testing.T) *page
		mark string
	}{
		"on a page": {func(t *testing.T) *page {
			p := open(t, screen{})
			p.visitTab("displaypad", "displaypad:advanced")
			return p
		}, serviceHelp},
		"in a dialog": {func(t *testing.T) *page { return stepsOpen(t, screen{}, everyStep()) }, ofStep("help", 1)},
	}, func(t *testing.T, c struct {
		open func(*testing.T) *page
		mark string
	}) {
		p := c.open(t)
		is := func(when string, want bool) {
			t.Helper()
			if got := p.say(".btip") != ""; got != want {
				t.Errorf("the explanation shows %s: %v, want %v", when, got, want)
			}
		}
		p.hover(c.mark)
		is("at once", true)
		p.pointAway()
		p.forward(ms(299))
		is("299 ms after the pointer left", true)
		p.forward(ms(1))
		is("300 ms after the pointer left", false)

		p.hover(c.mark)
		p.pointAway()
		p.forward(ms(200))
		p.hover(".btip")
		p.forward(time.Minute)
		is("with the pointer on it", true)
		p.click(".btip")
		p.forward(time.Second)
		is("after a click on it", true)
		p.hover(c.mark)
		p.forward(time.Second)
		is("back on the mark", true)
		p.hover(".btip")
		p.pointAway()
		p.forward(ms(300))
		is("after the pointer left it", false)

		p.hover(c.mark)
		p.hover(".btip")
		p.press("Escape", 0)
		is("after Escape", false)
		if c.mark != serviceHelp {
			p.popupOpen("after Escape", true)
		}
		p.setFocus(c.mark)
		p.forward(0)
		is("with the focus", true)
		p.press("Tab", 0)
		is("without the focus", false)
	})
}

func TestExplanationUnderThePointerThroughARedraw(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("displaypad", "displaypad:advanced")
	p.hover(serviceHelp)
	says := p.say(".btip")
	p.hover(".btip")
	p.become("away")
	p.forward(time.Second)
	same(t, "the explanation after another state", p.say(".btip"), says)
	p.pointAway()
	p.forward(ms(300))
	same(t, "the explanation after the pointer left", p.say(".btip"), "")
	p.hover(serviceHelp)
	p.hover(".btip")
	p.js(`document.querySelector(`+text(t, serviceHelp)+`).remove()`, nil)
	p.forward(0)
	same(t, "the explanation of a mark that is gone", p.say(".btip"), "")
}

func TestExplanationIsOutOfTheWay(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:general")
	const mark = `[data-key="about:autoPlugins"]`
	p.hover(mark)
	tip, on := p.side(".btip"), p.side(mark)
	if tip.Bottom > on.Top && tip.Top < on.Bottom {
		t.Errorf("the explanation at %+v covers the row of its mark at %+v", tip, on)
	}
	under := point{X: (tip.Left + tip.Right) / 2, Y: (tip.Top + tip.Bottom) / 2}
	p.pointAway()
	p.forward(ms(300))
	var left bool
	if p.js(`!!document.querySelector(".btip") || !!document.elementFromPoint(`+text(t, under.X)+`, `+text(t, under.Y)+`).closest(".btip")`, &left); left {
		t.Error("the explanation still lies there after it closed")
	}
}
