// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestQuestionMarksOpenByKeyboard, TestQuestionMarkThatGoes)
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
	for page, tabs := range map[string]map[string]int{
		"desktop": {"": 3}, aGame: {"": 3}, "new": {"": 3},
		"kb7":        {"lighting": 1},
		"displaypad": {"displaypad:buttons": 1, "displaypad:screen": 1, "displaypad:advanced": 1},
		"g703":       {"g703:lighting": 1, "g703:advanced": 1},
		"settings":   {"Settings:general": 1},
	} {
		for tab, want := range tabs {
			p.visitTab(page, tab)
			same(t, "the question marks on "+page+" "+tab, p.checkQuestionMarks(t, page+" "+tab), want)
		}
	}
	p.openLayers()
	for n, want := range map[int]int{1: 2, 2: 2, 3: 1, 4: 1} {
		p.selectLayer(n)
		same(t, fmt.Sprint("the question marks with layer ", n), p.checkQuestionMarks(t, fmt.Sprint("layer ", n)), want)
	}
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
