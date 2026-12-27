// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestHoldingAfterMovingThereAndBack, TestHoldingAfterDiscard, TestDangerousButtonMovedDuringASave, TestHoldingAgainOnMoreButtons)
}

const (
	holdsAgain    = "You have to hold this button again before it runs, because it moved."
	allHoldsAgain = "You have to hold these buttons again before they run, because they moved."
)

func twoAtOnce(t *testing.T, c onDevice) *page {
	t.Helper()
	horn := with(runsAction("eject"), "confirmOff", offFor(5, "eject"))
	setup := withPlugins(riskyPlugin())
	setup["deviceProfile."+c.page] = aProfile("v1", aButton(0, "Lights", ejectAtOnce()), aButton(5, "Horn", horn))["change"]
	p := open(t, screen{width: 1150, height: 950, setup: setup, before: keepStores})
	p.visitTab(c.page, c.tab)
	clicking(at(0))(p)
	return p
}

func (p *page) runsInTheCard(position int) string {
	p.t.Helper()
	clicking(at(position))(p)
	lines := p.lines(secondCard)
	return lines[len(lines)-1] + p.say(cardWarn)
}

func thereAndBack(p *page) {
	p.dragAndDrop(at(0), at(3), still)
	p.dragAndDrop(at(3), at(0), still)
}

func TestHoldingAfterMovingThereAndBack(t *testing.T) {
	pad := bothDevices["DisplayPad"]
	there := func(p *page) { p.dragAndDrop(at(0), at(3), still) }
	back := func(p *page) { p.dragAndDrop(at(3), at(0), still) }
	each(t, map[string]struct {
		on    onDevice
		moves func(*page)
	}{
		"without a save": {pad, thereAndBack},
		"on the KB7":     {bothDevices["KB7"], thereAndBack},
		"a save between, not read again yet": {pad, func(p *page) {
			there(p)
			p.next("deviceProfile", object{"wait": true, "early": true})
			clicking(saveButton)(p)
			back(p)
			p.release("deviceProfile", 1)
			p.forward(time.Second)
		}},
		"a save between, read again": {pad, func(p *page) {
			there(p)
			clicking(saveButton)(p)
			p.wake()
			back(p)
		}},
		"during the save": {pad, func(p *page) {
			there(p)
			p.next("saveDeviceProfile", object{"wait": true})
			clicking(saveButton)(p)
			back(p)
			p.release("saveDeviceProfile", 1)
			p.forward(time.Second)
		}},
		"after a save that fails": {pad, func(p *page) {
			there(p)
			p.next("saveDeviceProfile", object{"file": "save.failed"})
			clicking(saveButton)(p)
			back(p)
		}},
		"after Discard": {pad, func(p *page) {
			there(p)
			clicking(saveButton)(p)
			back(p)
			clicking(saveDiscard)(p)
			same(p.t, "the card after Discard", p.runsInTheCard(3), runsHeld)
			back(p)
		}},
		"a changed file between": {pad, func(p *page) {
			there(p)
			horn := with(runsAction("eject"), "confirmOff", offFor(5, "eject"))
			p.next("deviceProfile", aProfile("v2", aButton(0, "Lights", ejectAtOnce()), aButton(5, "Siren", horn)))
			p.wake()
			back(p)
		}},
		"as the other one of a swap": {pad, func(p *page) {
			p.dragAndDrop(at(5), at(0), still)
			p.dragAndDrop(at(5), at(0), still)
			same(p.t, "the card of the one that was dragged", p.runsInTheCard(5), runsHeld)
		}},
		"to another game profile": {bothDevices["KB7"], func(p *page) {
			p.dragAndDrop(at(0), keyed("profile:0"), still)
			p.js(`void testStores.kb7.place("move", { page: 1, position: 1 }, "kb7", 1, { page: 1, position: 0 })`, nil)
			p.forward(time.Second)
			same(p.t, "the profile after that", p.shownProfile(), "profile:1")
		}},
	}, func(t *testing.T, c struct {
		on    onDevice
		moves func(*page)
	}) {
		p := twoAtOnce(t, c.on)
		c.moves(p)
		same(t, "the card back at its place", p.runsInTheCard(0), runsHeld)
		p.fromNow()
		clicking(saveButton)(p)
		if got := p.sentAt(0); got["title"] != "Lights" || got["confirmOff"] != nil {
			t.Errorf("the button that is saved is %v", got)
		}
	})
}

func (p *page) sentAt(position int) object {
	p.t.Helper()
	var out object
	p.js(`(function (calls) {
		var all = [].concat.apply([], calls.map(function (c) { return (c.args.sides || [c.args]).filter(function (side) { return side.profile !== 0; }); }));
		return all.length ? all[all.length - 1].buttons.filter(function (b) { return b.page === 1 && b.position === `+text(p.t, position)+`; })[0] || null : null;
	}(standIn.calls.slice(`+text(p.t, p.from)+`).filter(function (c) { return /^saveDeviceProfiles?$/.test(c.call); })))`, &out)
	if out == nil {
		p.t.Fatalf("no button is saved at place %d", position)
	}
	return out
}

func TestHoldingAgainOnMoreButtons(t *testing.T) {
	toDesktop := func(p *page, position int) {
		p.js(`void testStores.kb7.place("move", { page: 1, position: `+text(p.t, position)+` }, "kb7", 0, null)`, nil)
	}
	each(t, map[string]struct {
		on    onDevice
		moves func(*page)
		says  string
	}{
		"two that swap": {bothDevices["DisplayPad"], func(p *page) { p.dragAndDrop(at(5), at(0), still) }, allHoldsAgain},
		"two that swap back": {bothDevices["DisplayPad"], func(p *page) {
			p.dragAndDrop(at(5), at(0), still)
			p.dragAndDrop(at(5), at(0), still)
		}, allHoldsAgain},
		"two at once, in the grid": {bothDevices["DisplayPad"], func(p *page) {
			selecting(0, 5)(p)
			p.dragAndDrop(at(0), at(6), still)
		}, allHoldsAgain},
		"two at once, to another game profile": {bothDevices["KB7"], func(p *page) { p.sends("move", []int{0, 5}, "kb7", 0) }, allHoldsAgain},
		"one after the other": {bothDevices["KB7"], func(p *page) {
			p.next("placeButton", object{"wait": true})
			toDesktop(p, 0)
			toDesktop(p, 5)
			p.release("placeButton", 1)
			p.forward(time.Second)
		}, allHoldsAgain},
		"one of two": {bothDevices["KB7"], func(p *page) { p.sends("move", []int{5}, "kb7", 0) }, holdsAgain},
	}, func(t *testing.T, c struct {
		on    onDevice
		moves func(*page)
		says  string
	}) {
		p := twoAtOnce(t, c.on)
		c.moves(p)
		same(t, "the lines", p.say(".bsaid"), c.says)
	})
}

func TestHoldingAfterDiscard(t *testing.T) {
	p := twoAtOnce(t, bothDevices["DisplayPad"])
	p.dragAndDrop(at(0), at(3), still)
	clicking(saveDiscard)(p)
	same(t, "the card of the button that never moved", p.runsInTheCard(0), onPress+ejectOff)
	p.bar("after Discard", "")
}

func TestDangerousButtonMovedDuringASave(t *testing.T) {
	p := twoAtOnce(t, bothDevices["DisplayPad"])
	p.next("saveDeviceProfile", object{"wait": true})
	p.deleteAt(5)
	clicking(saveButton)(p)
	p.js(`void testStores.displaypad.place("copy", { page: 1, position: 0 }, "kb7", 1, null)`, nil)
	p.dragAndDrop(at(0), at(3), still)
	p.release("saveDeviceProfile", 1)
	p.forward(time.Second)
	same(t, "the placements", len(p.asked("placeButton")), 1)
	same(t, "the errors", p.seen().Errors, []string{})
	same(t, "the card where it went", p.runsInTheCard(3), runsHeld)
}
