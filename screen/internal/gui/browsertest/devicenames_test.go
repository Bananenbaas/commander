// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestTheNamesInWhatEachDeviceDoes")
}

func (p *page) textEdges() (left []int, name, card float64) {
	p.t.Helper()
	var got struct {
		Left       []int
		Name, Card float64
	}
	p.js(`(function (rows, card) {
		return { left: rows.map(function (n) { return Math.round(n.querySelector(".gdevice-what").getBoundingClientRect().left); }),
			name: Math.max.apply(null, rows.map(function (n) { return n.querySelector(".gdevice-name").getBoundingClientRect().width; })), card: card.getBoundingClientRect().width };
	}(Array.from(document.querySelectorAll("#main .gdevice")).filter(testPage.shows), document.querySelector("#main .gdevices")))`, &got)
	return got.Left, got.Name, got.Card
}

func TestTheNamesInWhatEachDeviceDoes(t *testing.T) {
	long := strings.Repeat("W", 32)
	type one struct {
		mouse, theme string
		width        int
	}
	cases := map[string]one{}
	for _, name := range []string{"", "Mouse on my desk", long} {
		for _, theme := range themes {
			for _, width := range []int{760, 1180} {
				cases[fmt.Sprint(name, " ", theme, " ", width)] = one{name, theme, width}
			}
		}
	}
	each(t, cases, func(t *testing.T, c one) {
		mouse := object{}
		if c.mouse != "" {
			mouse["name"] = c.mouse
		}
		setup := unitSetup(aMouse(mouse), aKeyboard(nil), aReader(nil))
		setup["gameProfile"] = object{"lighting": []object{{"id": basilisk, "uses": "own"}, {"id": blackwidow, "uses": "desktop-none"}}}
		p := open(t, screen{width: c.width, height: 940, theme: c.theme, setup: setup})
		p.visitTab("game:"+music, "")
		p.layout(t, t.Name())
		p.noFaintColors(c.theme)
		left, name, card := p.textEdges()
		for _, x := range left {
			if len(left) != 6 || x != left[0] {
				t.Fatalf("the texts start at %v", left)
			}
		}
		if name > card*0.3+1 || name < 96 {
			t.Errorf("the names take %.0f of %.0f px", name, card)
		}
		row := `#main .gdevice[data-place="` + basilisk + `"] .gdevice-name`
		cut := func() (is bool) {
			p.js(`(n => n.scrollWidth > n.clientWidth)(document.querySelector(`+text(t, row)+`))`, &is)
			return is
		}
		same(t, "the name is cut", cut(), c.mouse == long)
		if c.mouse == long {
			same(t, "the whole name on hover", p.attribute(row, "title"), long)
			p.press("Tab", 0)
			p.setFocus(row)
			p.forward(time.Second)
			same(t, "the whole name with the focus", p.say(".btip"), long)
		} else {
			same(t, "a stop for the keyboard", p.attribute(row, "tabindex"), "")
		}
		p.js(`standIn.nameIs("kb7", "`+strings.Repeat("W", 32)+`")`, nil)
		p.forward(time.Second)
		same(t, "the KB7's new name on hover", p.attribute(`#main .gplace .gdevice-name`, "title"), long)
		p.layout(t, t.Name()+" with a long KB7")
		left, _, _ = p.textEdges()
		for _, x := range left {
			if x != left[0] {
				t.Errorf("with a long KB7 the texts start at %v", left)
			}
		}
		p.click(`#main .gplace button.bsmall`)
		p.forward(time.Second)
		p.layout(t, t.Name()+" after Put on")
	})
}
