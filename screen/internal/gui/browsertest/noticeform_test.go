// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
)

func init() {
	comparedTests = append(comparedTests, TestOneFormOfANotice, TestQuestionsHaveOneForm, TestServiceNoticeHasOneColor)
}

func caseNamed(t *testing.T, name string) special {
	t.Helper()
	for _, c := range specialCases {
		if c.name == name {
			return c
		}
	}
	t.Fatalf("there is no special case %q", name)
	return special{}
}

type noticeForm struct {
	Says, Sign, Place, Look string
	Lines                   int
}

func (p *page) noticeForms() []noticeForm {
	p.t.Helper()
	var out []noticeForm
	p.js(`(function (main, tabs) {
		return Array.from(main.querySelectorAll(".banner, .mpproblem, .mpedit > .pline")).filter(testPage.shows).map(function (n) {
			var is = getComputedStyle(n), line = getComputedStyle(n.querySelector("p, span") || n), box = n.getBoundingClientRect();
			var words = n.querySelector("p") || n;
			var sign = n.querySelector(".nav-mark");
			var tops = Array.from(words.children).map(function (s) { return Math.round(s.getBoundingClientRect().top); });
			return {
				says: testPage.say(n),
				sign: !sign ? "" : sign.querySelector("svg") ? "triangle" : sign.querySelector(".ring") ? "ring" : "?",
				place: !tabs ? "under the heading" : box.top >= tabs.getBoundingClientRect().bottom ? "under the tabs" : "above the tabs",
				look: [is.backgroundColor, is.borderTopColor, is.borderTopWidth, is.borderTopLeftRadius, is.paddingLeft, words.tagName, getComputedStyle(words).color, getComputedStyle(words).fontSize, line.fontWeight].join(" "),
				lines: tops.filter(function (y, i) { return tops.indexOf(y) === i; }).length
			};
		});
	}(document.getElementById("main"), document.querySelector('#main [role="tablist"]')))`, &out)
	return out
}

func TestOneFormOfANotice(t *testing.T) {
	alongside(t)
	for kind, names := range byName(map[string][]string{
		"triangle": {"KB7 not responding", "KB7 used by Swarm II", "G703 controlled by G HUB", "G703 not readable", "DisplayPad used by Base Camp, service off", "DisplayPad did not take the pictures", "motherboard used by RGB Fusion"},
		"ring":     {"KB7 not connected", "G703 not connected", "DisplayPad not connected", "motherboard not connected"},
	}) {
		for _, theme := range themes {
			t.Run(kind+" "+theme, func(t *testing.T) {
				t.Parallel()
				look := ""
				for _, name := range names {
					p := caseNamed(t, name).open(t, theme, false)
					forms := p.noticeForms()
					if len(forms) != 1 {
						t.Errorf("%s: %d notices, want 1: %+v", name, len(forms), forms)
						continue
					}
					is := forms[0]
					same(t, name+": the sign", is.Sign, kind)
					if want := "under the tabs"; is.Place != want && !(name == "G703 not connected" && is.Place == "under the heading") {
						t.Errorf("%s stands %s, want %s", name, is.Place, want)
					}
					same(t, name+": a line for each sentence", is.Lines, strings.Count(is.Says, " / ")+1)
					if look == "" {
						look = is.Look
					}
					same(t, name+": the look, as "+names[0], is.Look, look)
				}
			})
		}
	}
}

func TestQuestionsHaveOneForm(t *testing.T) {
	alongside(t)
	for _, c := range specialCases {
		if !strings.HasPrefix(c.name, "question: ") {
			continue
		}
		t.Run(strings.TrimPrefix(c.name, "question: "), func(t *testing.T) {
			t.Parallel()
			p := c.open(t, "dark", false)
			var is struct{ Asks, More, Says string }
			p.js(`(function (d) {
				var more = document.getElementById(d.getAttribute("aria-describedby") || "");
				return { asks: document.getElementById(d.getAttribute("aria-labelledby")).textContent, more: more ? more.className : "", says: more ? more.textContent : "" };
			}(document.querySelector("dialog[open]")))`, &is)
			if strings.Index(is.Asks, "?") != len(is.Asks)-1 {
				t.Errorf("the heading is %q, want only the question", is.Asks)
			}
			same(t, "the form of what follows", is.More, "work-note")
			if is.Says == "" {
				t.Error("nothing says what follows")
			}
		})
	}
}

func TestServiceNoticeHasOneColor(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			t.Parallel()
			colors := map[string]string{}
			color := func(p *page, where string) {
				var out string
				p.js(`getComputedStyle(document.querySelector("#main .mpservice > .pline")).color`, &out)
				colors[out] += where + "; "
			}
			p := open(t, screen{theme: theme})
			for _, at := range [][2]string{{"displaypad", "displaypad:buttons"}, {"displaypad", "displaypad:screen"}, {"displaypad", "displaypad:advanced"}, {"g703", "g703:lighting"}, {"g703", "g703:advanced"}} {
				p.visitTab(at[0], at[1])
				color(p, at[1])
			}
			color(caseNamed(t, "DisplayPad used by Base Camp").open(t, theme, false), "the DisplayPad taken")
			if len(colors) != 1 {
				t.Errorf("the notice about a service has %d colors: %s", len(colors), fmt.Sprint(colors))
			}
		})
	}
}
