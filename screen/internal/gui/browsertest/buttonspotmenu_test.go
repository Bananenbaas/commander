// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestButtonMenuFromTheKeyboard, TestMenuForAnEmptySpot, TestRightClickInTheGrid)
}

const spotMenu = ".bspot-menu"

func (p *page) spotActions() []string {
	p.t.Helper()
	var got []string
	p.js(`Array.from(document.querySelectorAll(".bspot-menu button")).map(function (b) {
		return (b.disabled ? "off " : "") + b.firstChild.textContent;
	})`, &got)
	return got
}

func TestButtonMenuFromTheKeyboard(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onSeveral(t, c, screen{})
		selecting(0, 1, 2)(p)
		p.press("F10", withShift)
		p.forward(time.Second)
		same(t, "the menu for three", p.spotActions(), []string{"Copy", "off Paste", "Copy to...", "Move to...", "Delete", "Select all"})
		for range 3 {
			p.press("ArrowDown", 0)
		}
		p.press("Enter", 0)
		p.forward(time.Second)
		same(t, "the arrow keys skip Paste", p.titlesShown(), "- - - - Lamp - Map - - - - -")
		p.focus("after Delete", "place:0")
		p.press("z", withCtrl)
		p.forward(time.Second)
		same(t, "the titles after Undo", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
		p.press("ContextMenu", 0)
		p.forward(time.Second)
		p.press("ArrowUp", 0)
		p.press("Enter", 0)
		p.forward(time.Second)
		same(t, "Select all", p.marked(), "0 1 2 4 6")
		p.press("ContextMenu", 0)
		p.press("Escape", 0)
		p.forward(time.Second)
		same(t, "after Esc the group is still there", p.marked(), "0 1 2 4 6")
		p.focus("after Escape", "place:0")
	})
}

func TestMenuForAnEmptySpot(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	clicking(at(0))(p)
	p.press("c", withCtrl)
	p.press("ArrowDown", withCtrl)
	p.press("F10", withShift)
	p.forward(time.Second)
	same(t, "the menu", p.spotActions(), []string{"Copy", "Paste", "Copy to...", "Move to...", "Delete", "Select all"})
	p.press("Escape", 0)
	p.js(`void document.querySelector('[data-key="place:3"]').dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true }))`, nil)
	p.forward(time.Second)
	same(t, "on the empty spot", p.spotActions(), []string{"off Copy", "Paste", "off Copy to...", "off Move to...", "off Delete", "Select all"})
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "the copy", p.titlesShown(), "Gear Boost Hail Gear Lamp - Map - - - - -")
}

func TestRightClickInTheGrid(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	selecting(0, 2, 4)(p)
	for _, place := range []int{2, 1} {
		mid := p.middle(at(place))
		for _, kind := range []string{"mousePressed", "mouseReleased"} {
			p.do("Input.dispatchMouseEvent", object{"type": kind, "button": "right", "clickCount": 1, "x": mid.X, "y": mid.Y})
		}
		p.forward(time.Second)
		same(t, "the menu", p.visible(spotMenu), true)
		if place == 2 {
			same(t, "on the group", p.marked(), "0 2 4")
		} else {
			same(t, "on another button", p.marked(), "1")
			clicking(".bspot-menu button:nth-child(3)")(p)
			p.placesUp("from the menu", true)
		}
		p.press("Escape", 0)
		p.forward(time.Second)
	}
}
