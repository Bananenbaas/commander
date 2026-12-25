// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
)

const longWords = `(function () {
	var before = [];
	function twice(n, field) {
		before.push([n, field, n[field]]);
		n[field] = n[field].replace(/[A-Za-z][A-Za-z']+/g, "$&$&");
	}
	var pane = document.querySelector("#main [role=tabpanel]");
	var walker = document.createTreeWalker(pane, NodeFilter.SHOW_TEXT);
	for (var n = walker.nextNode(); n; n = walker.nextNode()) { twice(n, "data"); }
	pane.querySelectorAll("[title]").forEach(function (n) { twice(n, "title"); });
	window.testShortWords = function () { before.forEach(function (b) { b[0][b[1]] = b[2]; }); };
}())`

type lightingPage struct {
	name, page, tab string
	then            []string
}

const (
	whileRunning = ".ltools .seg:first-child button:nth-child(1)"
	whileClosed  = ".ltools .seg:first-child button:nth-child(2)"
	advancedView = ".lviewseg button:nth-child(2)"
)

func lightPart(n int) string { return fmt.Sprintf(".lpartlist .lpart:nth-child(%d) .lpart-name", n) }

var lightingPages = []lightingPage{
	{"base effect", "kb7", "lighting", []string{lightPart(1)}},
	{"ripple", "kb7", "lighting", []string{lightPart(2)}},
	{"highlighted keys", "kb7", "lighting", []string{lightPart(3)}},
	{"status lights", "kb7", "lighting", []string{lightPart(4)}},
	{"closed", "kb7", "lighting", []string{whileClosed}},
	{"status light layer", "kb7", "lighting", []string{whileRunning, advancedView, layer(1) + " .lpart-name"}},
	{"highlight layer", "kb7", "lighting", []string{layer(2) + " .lpart-name"}},
	{"ripple layer", "kb7", "lighting", []string{layer(3) + " .lpart-name"}},
	{"wave layer", "kb7", "lighting", []string{layer(4) + " .lpart-name"}},
	{"new layer", "kb7", "lighting", []string{".lfoot .bsmall"}},
	{"motherboard", "motherboard", "motherboard:lighting", nil},
	{"mouse in use", "g703", "g703:lighting", nil},
	{"mouse idle, dimmed", "g703", "g703:lighting", []string{keyed("mp:sit:still"), keyed("mp:still:dimmed")}},
	{"mouse idle, its own lighting", "g703", "g703:lighting", []string{keyed("mp:still:own")}},
}

func TestLightingBesideEverySidebar(t *testing.T) {
	for _, size := range []struct{ width, height int }{{900, 600}, {1150, 950}, {1440, 1000}} {
		for _, side := range []int{232, 360, 480} {
			t.Run(fmt.Sprintf("%d with %d", size.width, side), func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{width: size.width, height: size.height, setup: object{"settings": object{"sideWidth": side}}})
				for _, at := range lightingPages {
					p.run(at.name, func(t *testing.T) {
						p.visitTab(at.page, at.tab)
						clicking(at.then...)(p)
						name := fmt.Sprintf("lighting, %s, %d with %d", at.name, size.width, side)
						p.layout(t, name)
						p.js(longWords, nil)
						p.layout(t, name+", long words")
						p.js("testShortWords()", nil)
					})
				}
			})
		}
	}
}

func TestSummaryThatIsCutShowsWholeOnHover(t *testing.T) {
	p := open(t, screen{})
	p.js(`(function (s) {
		s.replaceSync(".lpart { max-width: 90px; }");
		document.adoptedStyleSheets = [s];
	}(new CSSStyleSheet()))`, nil)
	for _, at := range []lightingPage{lightingPages[0], lightingPages[5], lightingPages[10]} {
		p.run(at.name, func(t *testing.T) {
			p.visitTab(at.page, at.tab)
			clicking(at.then...)(p)
			var cut []struct{ Text, Title string }
			p.js(`Array.from(document.querySelectorAll("#main .lpart-text, #main .lpart-sum .bcaps")).filter(function (n) {
				return n.scrollWidth > n.clientWidth;
			}).map(function (n) { return { text: (n.dataset.keys || "").split(" ").join(", ") || n.textContent, title: n.title }; })`, &cut)
			if len(cut) == 0 {
				t.Error("no summary is cut, so this test looks at nothing")
			}
			for _, c := range cut {
				same(t, "on hover", c.Title, c.Text)
			}
		})
	}
}
