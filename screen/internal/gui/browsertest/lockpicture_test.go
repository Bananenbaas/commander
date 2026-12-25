// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestLockPicture, TestDragTheLockPicture, TestLockPictureThatIsRefused)
}

const (
	lockCard  = ".pedit .section:nth-of-type(2) .card"
	lockShown = ".bpreview.lock"
	lockZoom  = "#dp-zoom"
)

func lockButton(name string) string { return keyed("displaypad:" + name) }

func onTheScreenTab(t *testing.T, picture string) *page {
	t.Helper()
	p := open(t, screen{width: 1150, height: 950, setup: object{
		"state":             object{"displaypad": object{"lockPicture": picture}},
		"renderLockPicture": object{"picture": object{"w": 800, "h": 800, "spaceW": 800, "spaceH": 240, "fill": 10.0 / 3, "max": 8}},
	}})
	p.visitTab("displaypad", "displaypad:screen")
	return p
}

func (p *page) savesTheLockPicture(want string) {
	p.t.Helper()
	p.fromNow()
	clicking(saveButton)(p)
	if got := p.asked("saveDisplayPad"); len(got) != 1 || !strings.Contains(got[0], want) {
		p.t.Errorf("the saves are %q, want one with %s", got, want)
	}
	p.bar("after the save", "")
}

func TestLockPicture(t *testing.T) {
	const crop = "Drag the picture to choose what shows. / Zoom / Fit / Fill / Reset picture"
	p := onTheScreenTab(t, "")
	same(t, "the preview without a picture", p.visible(lockShown), false)
	p.next("__pickPicture", object{"change": object{"path": `C:\Example\night.png`}})
	p.fromNow()
	clicking(lockButton("choose"))(p)
	same(t, "the calls", p.asked("importPicture"), []string{`importPicture {"path":"C:\\Example\\night.png","kind":"lock"}`})
	same(t, "the card", strings.HasSuffix(p.say(lockCard), "Picture: example / Choose picture / Remove picture / "+crop), true)
	same(t, "the preview", p.visible(lockShown+" img"), true)
	p.bar("with a picture", padWaits)
	clicking(lockButton("fill"))(p)
	same(t, "the slider after Fill", p.value(lockZoom), "579")
	p.setFocus(lockShown)
	p.press("ArrowDown", withShift)
	p.forward(time.Second)
	p.savesTheLockPicture(`"lockPicture":"media/pictures/example.png","lockZoom":3.334,"lockX":0.5,"lockY":0.488`)
	clicking(lockButton("fit"))(p)
	same(t, "the slider after Fit", p.value(lockZoom), "0")
	p.setFocus(lockZoom)
	p.press("End", 0)
	p.forward(time.Second)
	p.savesTheLockPicture(`"lockZoom":8,"lockX":0.5,"lockY":0.488`)
	clicking(lockButton("reset"))(p)
	p.savesTheLockPicture(`"lockZoom":null,"lockX":null,"lockY":null`)
	clicking(lockButton("remove"))(p)
	same(t, "the preview after Remove picture", p.visible(lockShown), false)
	p.savesTheLockPicture(`"lockPicture":"","lockZoom":null`)
}

func TestDragTheLockPicture(t *testing.T) {
	p := onTheScreenTab(t, "media/pictures/night.png")
	clicking(lockButton("fill"))(p)
	box := p.side(lockShown)
	p.dragBy(lockShown, 0, (box.Right-box.Left)*0.1, func() {
		p.become("away")
		p.forward(time.Second)
		same(t, "the status during the drag", p.seen().Status, goesOn)
	})
	same(t, "the status after the drag", p.seen().Status, "KB7 not connected")
	p.savesTheLockPicture(`"lockY":0.4}`)
	p.drag(lockZoom, 40, func() {
		p.become(calm)
		p.forward(time.Second)
		same(t, "the status while the slider is dragged", p.seen().Status, "KB7 not connected")
	})
	same(t, "the status after that", p.seen().Status, goesOn)
	p.bar("after the slider", padWaits)
}

func TestLockPictureThatIsRefused(t *testing.T) {
	p := onTheScreenTab(t, "")
	p.next("__pickPicture", object{"change": object{"path": `C:\Example\notes.txt`}})
	p.next("importPicture", object{"error": "importPicture: this is not a PNG picture"})
	clicking(lockButton("choose"))(p)
	same(t, "the errors", p.seen().Errors, []string{"Could not use this file. This is not a PNG picture."})
	same(t, "the preview", p.visible(lockShown), false)
	p.bar("after it", "")
}
