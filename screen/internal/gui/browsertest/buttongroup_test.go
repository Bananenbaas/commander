// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestGroupMovePreview, TestGroupCopyAndDelete, TestUndoGroupAfterDrag, TestNoUndoAfterSavingButtons, TestFocusAfterUndo, TestDeleteStaysForSeveral)
}

func TestGroupMovePreview(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	selecting(0, 1, 2)(p)
	p.dragAndDrop(at(1), at(3), func() {
		same(t, "the dashed spots", p.placesWith(".bplace.drop"), "place:3 place:4 place:5")
		same(t, "the number", p.say(".bdrag-count"), "3")
		same(t, "the sources", p.placesWith(".bplace.dragging"), "place:0 place:1 place:2")
	})
	same(t, "the swapped buttons", p.titlesShown(), "- Lamp - Gear Boost Hail Map - - - - -")
	same(t, "the selection", p.marked(), "3 4 5")
	same(t, "the number after the drop", p.say(".bdrag-count"), "")
	p.bar("after moving the group", undoWaits)
	clicking(keyed("save:undo"))(p)
	same(t, "the buttons before the swap", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
	p.bar("after Undo", "")
	same(t, "the saves", p.savesAsked(), "")
}

func TestGroupCopyAndDelete(t *testing.T) {
	for _, on := range byName(bothDevices) {
		p := onSeveral(t, on, screen{})
		selecting(0, 2, 4)(p)
		p.press("c", withCtrl)
		p.press("Delete", 0)
		p.forward(time.Second)
		same(t, "after Delete", p.titlesShown(), "- Boost - - - - Map - - - - -")
		p.press("z", withCtrl)
		p.forward(time.Second)
		same(t, "after Ctrl+Z", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
		selecting(0, 2, 4)(p)
		clicking(deleteButton)(p)
		same(t, "after the button", p.titlesShown(), "- Boost - - - - Map - - - - -")
		clicking(keyed("save:undo"))(p)
		p.bar("after Undo", "")
		same(t, "the saves", p.savesAsked(), "")
	}
}

func TestUndoGroupAfterDrag(t *testing.T) {
	p := onSeveral(t, bothDevices["KB7"], screen{})
	p.deleteAt(6)
	selecting(0, 1, 2)(p)
	p.dragWith(withCtrl, at(1), at(3), still)
	p.setFocus(at(3))
	p.press("z", withCtrl)
	p.forward(time.Second)
	same(t, "only Delete waits", p.titlesShown(), "Gear Boost Hail - Lamp - - - - - - -")
	p.bar("with the first edit left", undoWaits)
	clicking(saveDiscard)(p)
	p.setFocus(at(0))
	p.press("z", withCtrl)
	p.forward(time.Second)
	p.bar("after Discard and Ctrl+Z", "")
	same(t, "the buttons after Discard", p.titlesShown(), "Gear Boost Hail - Lamp - Map - - - - -")
}

func TestNoUndoAfterSavingButtons(t *testing.T) {
	p := open(t, screen{})
	p.deleteAt(1)
	clicking(saveButton)(p)
	p.setFocus(at(0))
	p.press("z", withCtrl)
	p.forward(time.Second)
	p.bar("after Save and Ctrl+Z", "")
	same(t, "the button stays deleted", p.titlesShown(), "Lights - Map Radio Camera Reset Chat - - - - -")
}

func TestFocusAfterUndo(t *testing.T) {
	const undo = `[data-key="save:undo"]`
	begin := func(t *testing.T) *page {
		p := onSeveral(t, bothDevices["KB7"], screen{})
		p.deleteAt(6)
		selecting(0, 1, 2)(p)
		p.dragAndDrop(at(1), at(3), still)
		p.setFocus(undo)
		return p
	}
	t.Run("two steps back", func(t *testing.T) {
		p := begin(t)
		keying("Enter")(p)
		p.focus("after the first Undo", "place:0")
		p.bar("after the first Undo", undoWaits)
		p.setFocus(undo)
		keying("Enter")(p)
		p.focus("after the last Undo", "place:6")
		p.bar("after the last Undo", "")
	})
	t.Run("Ctrl+S", func(t *testing.T) {
		p := begin(t)
		p.press("s", withCtrl)
		p.forward(time.Second)
		p.bar("after the save", "")
		p.focus("after the save", "place:1")
	})
	t.Run("a save that fails", func(t *testing.T) {
		p := begin(t)
		p.next("saveDeviceProfile", object{"file": "save.failed"})
		p.press("s", withCtrl)
		p.forward(time.Second)
		p.bar("after the save", undoWaits)
		if now := p.seen().Focus; now == "" {
			t.Error("the focus is gone after the save")
		}
	})
}

func TestDeleteStaysForSeveral(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		for _, size := range frameSizes {
			p := onSeveral(t, c, screen{width: size.width, height: size.height})
			clicking(at(0))(p)
			one := p.side(deleteButton)
			selecting(0, 1, 2)(p)
			three := p.side(deleteButton)
			near(t, "the top of Delete", three.Top, one.Top)
			near(t, "the left edge of Delete", three.Left, one.Left)
			copies := p.side(copyButton)
			line, room := p.side(selectedSay), p.side(".bpicked")
			if beside := line.Left >= copies.Right; !beside && line.Top < three.Bottom {
				t.Errorf("the line at %.1f, %.1f stands over the buttons", line.Left, line.Top)
			}
			if line.Right > room.Right+0.5 {
				t.Errorf("the line ends at %.1f, past %.1f", line.Right, room.Right)
			}
		}
	})
}
