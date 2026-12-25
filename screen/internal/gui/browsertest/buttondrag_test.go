// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestDragWhileAnotherButtonIsPlaced, TestDragOfAButtonThatChanges)
}

func TestDragWhileAnotherButtonIsPlaced(t *testing.T) {
	each(t, map[string]struct {
		page, tab, first, then string
		saves                  []string
	}{
		"KB7": {
			"kb7", "buttons", "profile:0", "profile:2",
			[]string{"kb7 1 b1: 1:2 Map", "kb7 0 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:7 Lights", "kb7 2 b1: 1:0 Lights, 1:1 Horn, 1:2 Map, 1:3 Radio, 1:4 Camera, 1:5 Reset, 1:6 Chat, 1:7 Horn"},
		},
		"DisplayPad": {
			"displaypad", "displaypad:buttons", "displaypad:game:desktop", "place:9",
			[]string{"displaypad profiles/space-trader.toml", "1:9 Shields", "displaypad desktop"},
		},
	}, func(t *testing.T, c struct {
		page, tab, first, then string
		saves                  []string
	}) {
		p := open(t, screen{})
		p.visitTab(c.page, c.tab)
		shown := p.shownProfile()
		p.next("placeButton", object{"wait": true})
		p.dragAndDrop(at(0), keyed(c.first), still)
		p.dragAndDrop(at(1), keyed(c.then), func() {
			p.release("placeButton", 1)
			p.forward(time.Second)
			same(t, "the profile that is shown during the drag", p.shownProfile(), shown)
		})
		same(t, "the errors", p.seen().Errors, []string{})
		clicking(saveButton)(p)
		saves := strings.Join(p.saves(), " | ")
		for _, want := range c.saves {
			if !strings.Contains(saves, want) {
				t.Errorf("the saves are %q, without %q", saves, want)
			}
		}
	})
}

func TestDragOfAButtonThatChanges(t *testing.T) {
	each(t, map[string]struct {
		keys     int
		to, says string
	}{
		"moved in the grid":   {0, at(8), moveLost},
		"copied in the grid":  {withCtrl, at(8), copyLost},
		"moved to a profile":  {0, keyed("profile:0"), moveLost},
		"copied to a profile": {withCtrl, keyed("profile:0"), copyLost},
	}, func(t *testing.T, c struct {
		keys     int
		to, says string
	}) {
		p := threeButtons(t)
		p.dragWith(c.keys, at(1), c.to, func() {
			p.next("deviceProfile", outside(1, "Siren"))
			p.wake()
		})
		same(t, "the buttons", p.titlesShown(), "Lights Siren Map - - - - - - - - -")
		same(t, "the errors", p.seen().Errors, []string{c.says})
		same(t, "the placements", p.asked("placeButton"), []string{})
		p.errorInView("after the drop")
	})
	t.Run("read again after its own save", func(t *testing.T) {
		p := threeButtons(t)
		p.dragAndDrop(at(0), at(7), still)
		p.next("saveDeviceProfile", object{"wait": true})
		clicking(saveButton)(p)
		p.dragAndDrop(at(1), at(8), func() {
			p.next("deviceProfile", aProfile("s1", aButton(7, "Lights", nil), aButton(1, "Horn", object{"color": "#ABCDEF"}), aButton(2, "Map", nil)))
			p.release("saveDeviceProfile", 1)
			p.forward(time.Second)
		})
		same(t, "the buttons", p.titlesShown(), "- - Map - - - - Lights Horn - - -")
		same(t, "the errors", p.seen().Errors, []string{})
	})
}
