// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestButtonSizes, TestLinesOfTheButtonPage, TestButtonPageInEveryRoom, TestButtonPageFollowsTheRoom, TestButtonPageInLittleRoom, TestPageWithWordsTwiceAsLong)
}

type buttonSizes struct {
	K        int  `json:"k"`
	Kh       int  `json:"kh"`
	Beside   bool `json:"beside"`
	Stacked  bool `json:"stacked"`
	Below    bool `json:"below"`
	Card     int  `json:"card"`
	PreviewW int  `json:"previewW"`
	PreviewH int  `json:"previewH"`
	GridW    int  `json:"gridW"`
}

func TestButtonSizes(t *testing.T) {
	p := open(t, screen{})
	for _, c := range []struct {
		columns, rows int
		ratio         float64
		pages         int
		room, height  int
		want          buttonSizes
	}{
		{3, 4, 1.042, 3, 850, 950, buttonSizes{85, 89, true, false, false, 304, 179, 186, 271}},
		{3, 4, 1.042, 3, 600, 600, buttonSizes{54, 56, true, true, false, 0, 115, 120, 178}},
		{3, 4, 1.042, 3, 1100, 1284, buttonSizes{106, 110, true, false, false, 367, 219, 228, 334}},
		{6, 2, 1, 1, 850, 950, buttonSizes{85, 85, false, false, false, 0, 178, 178, 550}},
		{6, 2, 1, 1, 1100, 1284, buttonSizes{106, 106, false, false, false, 0, 220, 220, 676}},
		{5, 3, 1, 3, 850, 950, buttonSizes{98, 98, false, false, false, 0, 204, 204, 522}},
		{8, 4, 1, 1, 600, 600, buttonSizes{61, 61, false, false, true, 0, 130, 130, 544}},
		{8, 4, 1, 1, 352, 400, buttonSizes{37, 37, false, false, true, 0, 82, 82, 352}},
		{3, 4, 1.042, 3, 352, 400, buttonSizes{59, 61, false, false, true, 0, 125, 130, 193}},
	} {
		of := object{"columns": c.columns, "rows": c.rows, "ratio": c.ratio, "pages": c.pages, "room": c.room, "height": c.height, "top": 212}
		var got buttonSizes
		p.js("window.CommanderButtonSizes.measure("+text(t, of)+")", &got)
		if got != c.want {
			t.Errorf("%d x %d in %d x %d:\n got %+v\nwant %+v", c.columns, c.rows, c.room, c.height, got, c.want)
		}
	}
}

func (p *page) wideGrid() {
	p.t.Helper()
	p.js(`(function (old) {
		var answers = {
			deviceProfile: function () { return window.testAnswers["deviceProfile.displaypad"]; },
			renderButton: function () { return { png: "data:image/svg+xml,<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 9 9\"><path d=\"M2 2h5v5H2z\" fill=\"gray\"/></svg>" }; }
		};
		var wide = window.CommanderButtonPage.create({
			el: function (tag, cls, words) {
				var n = document.createElement(tag);
				n.className = cls || "";
				n.textContent = words === undefined ? "" : String(words);
				return n;
			},
			call: function (name) { return Promise.resolve(answers[name]()); },
			plainError: function (what) { return what + "."; },
			targets: function () { return []; },
			device: { id: "wide", columns: 8, rows: 4, ratio: 1, pages: [1], missing: [], newTitle: null, can: { value: true } }
		});
		old.replaceWith(wide.node);
		wide.show("desktop");
	}(document.querySelector(".bpage"))), 0`, nil)
	p.forward(time.Second)
}

const twiceAsLong = `(function () {
	var words = null;
	function twice(text) { return text && !/^[{A-Z ]*[}]?$/.test(text) ? text + " " + text : text; }
	function doubled(v) {
		Object.keys(v).forEach(function (k) {
			var one = v[k];
			if (typeof one === "string") {
				v[k] = twice(one);
			} else if (typeof one === "function") {
				v[k] = function () { return twice(one.apply(null, arguments)); };
			} else if (k !== "fonts") {
				doubled(one);
			}
		});
	}
	Object.defineProperty(window, "CommanderButtonWords", { get: function () { return words; }, set: function (v) { doubled(v); words = v; } });
}());`

func TestPageWithWordsTwiceAsLong(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, on := range buttonPages {
			t.Run(on.name+" "+theme, func(t *testing.T) {
				t.Parallel()
				p := open(t, screen{theme: theme, width: 1150, height: 950, before: twiceAsLong})
				p.buttonPage(on.name, on.page, on.tab)
				same(t, "the word on Delete", p.say(deleteButton), "Delete Delete")
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					p.layout(t, fmt.Sprintf("button page twice %s %s %d", on.name, theme, size.width))
				}
			})
		}
	}
}

type side struct{ Left, Top, Right, Bottom float64 }

func (p *page) side(selector string) side {
	p.t.Helper()
	var out side
	p.js(`(function (r) { return { left: r.left, top: r.top, right: r.right, bottom: r.bottom }; }(document.querySelector(`+text(p.t, selector)+`).getBoundingClientRect()))`, &out)
	return out
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.6 {
		t.Errorf("%s: %.1f, want %.1f", what, got, want)
	}
}

func TestLinesOfTheButtonPage(t *testing.T) {
	alongside(t)
	for _, size := range []struct{ width, height int }{{1150, 950}, {1410, 1284}} {
		t.Run(fmt.Sprint(size.width), func(t *testing.T) {
			p := open(t, screen{width: size.width, height: size.height})
			at := func(n int) side { return p.side(keyed(fmt.Sprint("place:", n))) }
			p.visitTab("kb7", "buttons")
			for _, place := range []int{0, 8} {
				p.choose(keyed(fmt.Sprint("place:", place)))
				page, large, shows, does := p.side(".bpage"), p.side(".blarge"), p.side(firstCard), p.side(secondCard)
				near(t, "the top of the preview, as row 1", large.Top, at(0).Top)
				near(t, "the bottom of the preview, as row 2", large.Bottom, at(3).Bottom)
				near(t, "the top of the first card, as row 3", shows.Top, at(6).Top)
				near(t, "the top of the second card, as row 3", does.Top, at(6).Top)
				near(t, "the bottom of the first card, as the row of pages", shows.Bottom, p.side(".bpages").Bottom)
				near(t, "the bottom of the second card, as the row of pages", does.Bottom, p.side(".bpages").Bottom)
				near(t, "the right edge of the second card, as the page", does.Right, page.Right)
				near(t, "the right edge of the row of pages, as the buttons", p.side(keyed("bpage:3")).Right, at(2).Right)
				near(t, "between two places", at(1).Left-at(0).Right, 8)
				near(t, "between two rows", at(3).Top-at(0).Bottom, 8)
				near(t, "between the buttons and the preview", large.Left-at(2).Right, 16)
				near(t, "between the buttons and the cards", shows.Left-at(2).Right, 16)
				near(t, "between the cards", does.Left-shows.Right, 16)
				near(t, "between the buttons and the row of pages", p.side(".bpages").Top-at(9).Bottom, 12)
			}
			p.visitTab("displaypad", "displaypad:buttons")
			page, large, shows, does := p.side(".bpage"), p.side(".blarge"), p.side(firstCard), p.side(secondCard)
			near(t, "the top of the DisplayPad's preview, as row 1", large.Top, at(0).Top)
			near(t, "the bottom of the DisplayPad's preview, as row 2", large.Bottom, at(6).Bottom)
			near(t, "between the DisplayPad's buttons and the preview", large.Left-at(5).Right, 16)
			near(t, "between the DisplayPad's buttons and the cards", shows.Top-at(6).Bottom, 16)
			near(t, "between the DisplayPad's cards", does.Left-shows.Right, 16)
			near(t, "the bottom of the DisplayPad's cards", does.Bottom, shows.Bottom)
			near(t, "the left edge of the DisplayPad's cards, as the page", shows.Left, page.Left)
			near(t, "the right edge of the DisplayPad's cards, as the page", does.Right, page.Right)
		})
	}
}

var buttonPages = []struct{ name, page, tab, full, empty string }{
	{"KB7", "kb7", "buttons", "place:2", "place:8"},
	{"DisplayPad", "displaypad", "displaypad:buttons", "place:3", "place:9"},
	{"wide grid", "displaypad", "displaypad:buttons", "place:3", "place:9"},
}

func (p *page) buttonPage(name, page, tab string) {
	p.t.Helper()
	p.visitTab(page, tab)
	if name == "wide grid" {
		p.wideGrid()
	}
}

func TestButtonPageInEveryRoom(t *testing.T) {
	alongside(t)
	for _, on := range buttonPages {
		t.Run(on.name, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{})
			p.buttonPage(on.name, on.page, on.tab)
			for _, size := range []struct{ width, height int }{{900, 600}, {1150, 950}, {1920, 1060}, {3440, 1440}} {
				p.resize(size.width, size.height)
				for _, key := range []string{"Home", "End"} {
					p.setFocus(grip)
					p.press(key, 0)
					p.forward(time.Second)
					where := fmt.Sprintf("%s %d %s", on.name, size.width, key)
					p.layout(t, "button page "+where)
					page, main, first := p.side(".bpage"), p.side("#main"), p.side(keyed("place:0"))
					near(t, where+": the left edge", page.Left-main.Left, 28)
					if w := page.Right - page.Left; w > 1100 {
						t.Errorf("%s: the page is %.1f px wide", where, w)
					}
					if w, h := first.Right-first.Left, first.Bottom-first.Top; w < 44 || h < 44 {
						t.Errorf("%s: a place is %.1f x %.1f px", where, w, h)
					}
					if large := p.side(".blarge"); large.Right > page.Right {
						t.Errorf("%s: the preview ends %.1f px past the page", where, large.Right-page.Right)
					}
				}
			}
		})
	}
}

func TestButtonPageInLittleRoom(t *testing.T) {
	alongside(t)
	for _, on := range buttonPages {
		t.Run(on.name, func(t *testing.T) {
			t.Parallel()
			p := open(t, screen{})
			p.buttonPage(on.name, on.page, on.tab)
			for _, size := range []struct{ width, height int }{{720, 480}, {600, 400}} {
				p.resize(size.width, size.height)
				var over, about float64
				p.js(`(function (n) { return n.scrollWidth - n.clientWidth; }(document.getElementById("main")))`, &over)
				if over > 0 {
					t.Errorf("%d: the page scrolls sideways by %.0f px", size.width, over)
				}
				p.js(`(function (n) { return n ? n.getClientRects()[0].width : 999; }(document.querySelector(".blead-text")))`, &about)
				if about < 100 {
					t.Errorf("%d: only %.0f px of the description show", size.width, about)
				}
				if *pictures != "" {
					p.picture(t, fmt.Sprintf("button page %s little room %d", on.name, size.width))
				}
			}
		})
	}
}

func TestButtonPageFollowsTheRoom(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950})
	wide := func() float64 {
		at := p.side(keyed("place:0"))
		return at.Right - at.Left
	}
	near(t, "a place at first", wide(), 85)
	p.drag(grip, 100, func() {
		p.drawn()
		near(t, "a place beside a wider sidebar", wide(), 72)
	})
	p.setFocus(grip)
	p.press("Home", 0)
	p.resize(1410, 830)
	low := wide()
	p.become("owed")
	p.drawn()
	if notice := wide(); notice >= low {
		t.Errorf("a place is %.0f px wide under a notice and %.0f px without one", notice, low)
	}
}
