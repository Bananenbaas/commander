// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestPasteOnOneButton, TestPasteSeveralAroundOtherButtons, TestPasteOnAnotherPage, TestPasteWhenThePageIsFull, TestHoldingAfterPasting)
}

func (p *page) gridKey(key string) {
	p.t.Helper()
	p.press(key, withCtrl)
	p.forward(time.Second)
}

func TestPasteOnOneButton(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onSeveral(t, c, screen{})
		clicking(at(0))(p)
		p.gridKey("c")
		clicking(at(4))(p)
		p.gridKey("v")
		same(t, "a single paste replaces one button", p.titlesShown(), "Gear Boost Hail - Gear - Map - - - - -")
		p.bar("after Paste", undoWaits)
		p.gridKey("z")
		same(t, "after Undo", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
		p.bar("after Undo", "")
		same(t, "the calls that write", p.savesAsked(), "")
	})
}

func TestPasteSeveralAroundOtherButtons(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onSeveral(t, c, screen{})
		selecting(0, 2, 4)(p)
		p.gridKey("c")
		p.gridKey("ArrowLeft")
		p.gridKey("v")
		same(t, "the copies", p.titlesShown(), "Gear Boost Hail Gear Lamp Hail Map Lamp - - - -")
		same(t, "the chosen copies", p.marked(), "3 5 7")
		p.gridKey("z")
		same(t, "the whole paste is one change", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
		p.bar("after undoing the paste", "")
	})
}

func TestPasteOnAnotherPage(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	selecting(0, 2, 4)(p)
	p.gridKey("c")
	clicking(keyed("bpage:2"))(p)
	p.setFocus(at(0))
	p.gridKey("v")
	same(t, "the shape on the next page", p.marked(), "0 2 4")
	p.bar("after Paste on another page", undoWaits)
	clicking(keyed("bpage:1"))(p)
	same(t, "the first page", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
	clicking(saveDiscard)(p)
	p.bar("after Discard", "")
}

func TestPasteWhenThePageIsFull(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	clicking(at(0))(p)
	p.gridKey("a")
	p.gridKey("c")
	p.gridKey("v")
	p.bar("with only seven spots", undoWaits)
	same(t, "the seven spots take five", p.marked(), "3 5 7 8 9")
	before := p.titlesShown()
	p.gridKey("v")
	same(t, "no partial paste", p.titlesShown(), before)
	p.bar("the reason", "Could not paste 5 buttons. This page has only 2 empty spots. / Undo / Save / Discard")
	p.gridKey("z")
	same(t, "Undo still takes the first paste back", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
}

func TestHoldingAfterPasting(t *testing.T) {
	p := twoAtOnce(t, bothDevices["DisplayPad"])
	p.gridKey("c")
	clicking(at(5))(p)
	p.gridKey("v")
	same(t, "holding for the copy", p.runsInTheCard(5), runsHeld)
	clicking(saveButton)(p)
	if got := p.sentAt(5); got["confirmOff"] != nil {
		t.Errorf("the copy kept permission to run at once: %v", got)
	}
}
