// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

const (
	notSetText = "This part can go dark when another part has a moving effect, such as Breathing or Color cycle. Give it an effect of its own to light it."

	boardRows = `Array.from(document.querySelectorAll("#main .mbstage .lpart")).map(function (row) {
	var marks = Array.from(row.querySelectorAll(".bhelp > button"));
	return {
		title: row.querySelector(".lpart-title").textContent,
		sum: row.querySelector(".lpart-sum").textContent,
		marks: marks.map(function (m) { return m.getAttribute("aria-label") + ": " + document.getElementById(m.getAttribute("aria-describedby")).textContent; }),
		inside: row.querySelectorAll("button button").length,
		keys: Array.from(row.querySelectorAll("button")).map(function (b) { return b.getAttribute("data-key"); })
	};
})`
)

func init() {
	comparedTests = append(comparedTests, TestQuestionMarkAtAPartThatIsNotSet, TestQuestionMarkDoesNotSelectItsPart, TestQuestionMarkStandsBesideNotSet)
}

type boardRow struct {
	Title, Sum  string
	Marks, Keys []string
	Inside      int
}

func boardZones(t *testing.T) []object {
	t.Helper()
	var state struct{ Motherboard struct{ Zones []object } }
	if err := json.Unmarshal([]byte(read(t, "testdata/answers/state.json")), &state); err != nil {
		t.Fatal(err)
	}
	return state.Motherboard.Zones
}

func boardWithPartsNotSet(t *testing.T, s screen) *page {
	t.Helper()
	zones := boardZones(t)
	zones[1]["effect"], zones[len(zones)-1]["effect"] = "", ""
	s.setup = object{"state": object{"motherboard": object{"zones": zones}}}
	return boardPage(t, s)
}

func (p *page) ringOf(pseudo string) (ring string) {
	p.t.Helper()
	p.js(`(function (s) { return [s.outlineStyle, s.outlineWidth, s.outlineColor, s.outlineOffset].join(" "); }(getComputedStyle(document.activeElement, `+text(p.t, pseudo)+`)))`, &ring)
	return ring
}

func TestQuestionMarkAtAPartThatIsNotSet(t *testing.T) {
	p := boardWithPartsNotSet(t, screen{})
	var rows []boardRow
	p.js(boardRows, &rows)
	var order []string
	for _, r := range rows {
		want := []string{}
		if r.Keys[0] == "motherboard:zone:io_cover" || r.Keys[0] == "motherboard:zone:led_c" {
			same(t, "the summary of "+r.Title, r.Sum, "Not set by Commander")
			want = []string{"About " + r.Title + ": " + notSetText}
		}
		same(t, "the question marks at "+r.Title, r.Marks, want)
		same(t, "the buttons in a button at "+r.Title, r.Inside, 0)
		order = append(order, r.Keys...)
	}
	same(t, "the question marks that work", p.checkQuestionMarks(t, "the motherboard"), 2)

	p.setFocus(keyed(order[0]))
	at := func() (key string) {
		p.js(`document.activeElement.getAttribute("data-key")`, &key)
		return key
	}
	reached := []string{at()}
	for range order[1:] {
		p.press("Tab", 0)
		reached = append(reached, at())
	}
	same(t, "the order with Tab", reached, order)
}

func TestQuestionMarkDoesNotSelectItsPart(t *testing.T) {
	p := boardWithPartsNotSet(t, screen{})
	var rows []boardRow
	p.js(boardRows, &rows)
	pick, mark := keyed(rows[0].Keys[0]), keyed(rows[0].Keys[1])
	isOn := func() (on string) {
		p.js(`document.querySelector(`+text(t, pick)+`).getAttribute("aria-pressed")`, &on)
		return on
	}
	p.click(mark)
	same(t, "the part after a click on its ?", isOn(), "false")
	same(t, "the explanation after a click", p.say(".btip"), notSetText)
	p.pointAway()
	p.forward(ms(300))
	p.click(pick)
	same(t, "the part after a click on it", isOn(), "true")
	p.click(keyed(rows[1].Keys[0]))
	p.drawn()
	words := p.atItsMiddle("#main .lpart:has(.bhelp) .lpart-text")
	p.mouse("Pressed", words, 1)
	p.mouse("Released", words, 1)
	same(t, "the part after a click on its words", isOn(), "true")
	p.click(keyed("motherboard:effect:color"))
	p.js(boardRows, &rows)
	same(t, "the ? after the part got an effect", rows[0].Marks, []string{})
}

func TestQuestionMarkStandsBesideNotSet(t *testing.T) {
	alongside(t)
	for _, theme := range append(slices.Clone(themes), "contrast") {
		t.Run(theme, func(t *testing.T) {
			t.Parallel()
			s := screen{width: 1150, height: 950}
			if theme != "contrast" {
				s.theme = theme
			}
			p := boardWithPartsNotSet(t, s)
			if theme == "contrast" {
				p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
			}
			for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
				p.resize(size.width, size.height)
				const row = "#main .lpart:has(.bhelp) "
				words, mark := p.side(row+".lpart-text"), p.side(row+".bstep-q")
				near(t, "the middle of the ? beside the middle of its words", (mark.Top+mark.Bottom)/2, (words.Top+words.Bottom)/2)
				if gap := mark.Left - words.Right; gap < 4 || gap > 12 {
					t.Errorf("%d wide: the ? stands %.0f px after its words", size.width, gap)
				}
				card := p.side(row)
				if mark.Right > card.Right || mark.Bottom > card.Bottom {
					t.Error("the question mark stands outside its card")
				}
				name := fmt.Sprintf("motherboard not set %s %d", theme, size.width)
				p.layout(t, name)
				p.setFocus(row + ".bstep-q")
				p.forward(0)
				if *pictures != "" {
					p.picture(t, name+" open")
				}
				p.press("Escape", 0)
				p.setFocus("#main .lpart:not(:has(.bhelp)) > .lpart-name")
				ring := p.ringOf("")
				p.setFocus(row + ".lpart-name")
				same(t, "the focus ring of a part with a ?", p.ringOf("::before"), ring)
				if *pictures != "" {
					p.picture(t, name+" focus")
				}
				p.js("document.activeElement.blur()", nil)
			}
		})
	}
}
