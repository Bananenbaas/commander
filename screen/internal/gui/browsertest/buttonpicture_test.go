// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestTextOverAPicture, TestValueOverAPicture, TestCropNumbers, TestChooseAPicture, TestPictureThatIsNotChosen, TestAnotherChoiceWhileAPictureLoads, TestPictureAndTextUntilSave, TestZoomOfAPicture,
		TestDragThePicture, TestDragTheText, TestWhereThePreviewIsDragged, TestStateDuringADragOnThePreview, TestEndOfADragOnThePreview, TestHintOnThePreview, TestNameOfALongFile, TestRimOnThePreview,
		TestPreviewFollowsADrag, TestDrawnPicturesInOneGo, TestPictureInAContrastTheme, TestLayoutOfThePicture,
	)
}

const (
	stage         = `[data-key="pop:stage"]`
	stageHint     = popup + " .bpop-stage .bhint"
	stageRim      = popup + " .bpop-stage .brim"
	kindPicture   = `[data-key="pop:kind:picture"]`
	kindText      = `[data-key="pop:kind:text"]`
	choosePicture = `[data-key="pop:picture"]`
	pictureZoom   = `[data-key="pop:zoom"]`
	pictureFit    = `[data-key="pop:fit"]`
	pictureFill   = `[data-key="pop:fill"]`
	pictureReset  = `[data-key="pop:reset"]`
	moveBack      = `[data-key="pop:moveback"]`
	looksStep     = `[data-key="pop:step:2"]`

	dragText    = "Drag the text to move it."
	dragPicture = "Drag the picture to choose what shows."
	textKeys    = "Use the arrow keys to move the text."
	pictureKeys = "Use the arrow keys to move the picture."

	keepWork = `(function () {
		var make = CommanderButtonStage.create;
		CommanderButtonStage.create = function (ctx) { window.testCtx = ctx; return make(ctx); };
	}()), 0`
)

var (
	wideFrame = object{"w": 200, "h": 100, "spaceW": 142, "spaceH": 148, "fill": 2.0845070422535212, "max": 8.338028169014084}
	keyFrame  = object{"w": 100, "h": 200, "spaceW": 76, "spaceH": 76, "fill": 2, "max": 8}
)

func (p *page) picks(name string) {
	p.t.Helper()
	p.next("__pickPicture", object{"change": object{"path": `C:\Example\` + name}})
}

func (p *page) inWork(script string) string {
	p.t.Helper()
	var out string
	p.js(`JSON.stringify((function (w, b) { return `+script+`; }(testCtx.work, testCtx.button())))`, &out)
	return out
}

func (p *page) spot(what, script string, x, y float64) {
	p.t.Helper()
	var got []float64
	p.js(`(function (w) { return `+script+`; }(testCtx.work))`, &got)
	if len(got) != 2 || math.Abs(got[0]-x) > 0.005 || math.Abs(got[1]-y) > 0.005 {
		p.t.Errorf("%s: at %v, want %v", what, got, []float64{x, y})
	}
}

const (
	textAt    = `[w.titleX, w.titleY]`
	pictureAt = `[w.picture.x, w.picture.y]`
)

func (p *page) dragBy(selector string, x, y float64, during func()) {
	p.t.Helper()
	at := p.middle(selector)
	p.mouse("Moved", at, 0)
	p.mouse("Pressed", at, 1)
	for range 2 {
		at.X, at.Y = at.X+x/2, at.Y+y/2
		p.mouse("Moved", at, 1)
	}
	p.forward(0)
	during()
	p.mouse("Released", at, 1)
	p.forward(time.Second)
}

func openStage(t *testing.T, onPad bool, more object) *page {
	t.Helper()
	return openStageWithDrawing(t, onPad, more, nil)
}

func openStageWithDrawing(t *testing.T, onPad bool, more, answer object) *page {
	t.Helper()
	p := open(t, screen{width: 1150, height: 950})
	p.js(keepWork, nil)
	p.next("deviceProfile", aProfile("p1", aButton(0, "Lights", more)))
	frame := wideFrame
	if onPad {
		frame = keyFrame
	}
	p.next("renderButton", object{"change": object{"picture": frame}})
	if answer != nil {
		p.next("renderButton", answer)
	}
	if onPad {
		p.visitTab("displaypad", "displaypad:buttons")
	} else {
		p.wake()
	}
	clicking(at(0), changeShows, looksStep)(p)
	return p
}

func aPicture(more object) object {
	out := object{"title": "", "picture": "media/pictures/evening.png"}
	for key, v := range more {
		out[key] = v
	}
	return out
}

func TestTextOverAPicture(t *testing.T) {
	for _, pad := range []bool{false, true} {
		p := openStage(t, pad, aPicture(nil))
		clicking(keyed("pop:step:1"))(p)
		same(t, "value offered", p.visible(keyed("pop:over:plugin")), pad)
		p.next("renderButton", object{"change": object{"text": object{"x": 0.5, "y": 0.8}}})
		clicking(keyed("pop:over:text"))(p)
		p.write(popupText, "Sky")
		clicking(keyed("pop:over:nothing"))(p)
		same(t, "picture alone", p.inWork("[!!b.pictureText,b.title]"), `[false,""]`)
		clicking(keyed("pop:over:text"))(p)
		same(t, "text kept", p.value(popupText), "Sky")
		same(t, "picture in preview", strings.Contains(p.lastDrawn(), `"pictureText":true`), true)
		clicking(looksStep)(p)
		same(t, "look", p.rowsOfTheLook(), "Text color, Font")
		same(t, "frame", p.visible(frameSwitch), false)
		p.setFocus(stage)
		p.press("ArrowUp", 0)
		same(t, "move the text", p.inWork("typeof b.titleY"), `"number"`)
		clicking(moveBack)(p)
		same(t, "reset", p.inWork("[b.titleX,b.titleY]"), "[null,null]")
		clicking(popupSave)(p)
		if !pad {
			same(t, "saved", p.sent("pictureText", "title"), `0 true "Sky"`)
		}
	}
}

func TestValueOverAPicture(t *testing.T) {
	p := onThePad(t, screen{}, aPicture(nil))
	clicking(at(0), changeShows, keyed("pop:over:plugin"))(p)
	p.valueOf("Flight", "speed")
	same(t, "the value", p.inWork(chosenAs), `["sc","speed","Speed\n{value}"]`)
	same(t, "picture and value", p.inWork("[b.picture,b.pictureText,b.symbol]"), text(t, []any{aPicture(nil)["picture"], true, ""}))
	clicking(looksStep)(p)
	same(t, "the name", p.value(valueName), "Speed")
	same(t, "appearance", p.rowsOfTheLook(), "Text before the value, Text after the value, Text color, Font")
}

func TestCropNumbers(t *testing.T) {
	p := open(t, screen{})
	for script, want := range byName(map[string]string{
		"C.fraction(0.12345)":                              `0.123`,
		"[C.fraction(-1), C.fraction(2), C.fraction('x')]": `[0,1,0]`,
		"C.titlePlace({ titleX: null, titleY: null })":     `{"x":0.5,"y":0.8783783783783784}`,
		"C.titlePlace({ titleX: 0.2, titleY: 0.3 })":       `{"x":0.2,"y":0.3}`,
		"C.pictureBox(null)":                               `{"w":142,"h":148,"x":0,"y":0,"pw":142,"ph":148}`,
		"C.pictureBox({ side: 102, margin: 13 })":          `{"w":102,"h":102,"x":13,"y":13,"pw":76,"ph":76}`,
		"[C.validFrame(wide), C.validFrame(null), C.validFrame({ w: 0, h: 1, spaceW: 1, spaceH: 1, fill: 1, max: 4 })]":                               `[true,false,false]`,
		"[C.cropZoom(wide, null), C.cropZoom(wide, 0.5), C.cropZoom(wide, 3), C.cropZoom(wide, 20), C.cropZoom(null, 20)]":                            `[1,1,3,8.338028169014084,20]`,
		"[C.cropCenter(wide, null, 0.1, 0.9), C.cropCenter(wide, 3, 0.1, 0.9), C.cropCenter(key, 4, null, null), C.cropCenter(key, 4, 0.2, 0.9)]":     `[{"x":0.5,"y":0.5},{"x":0.16666666666666666,"y":0.6525821596244131},{"x":0.5,"y":0.5},{"x":0.25,"y":0.875}]`,
		"[C.cropMove(wide, null, mid, 20, 20), C.cropMove(wide, 3, mid, 20, 20), C.cropMove(wide, 3, mid, -20, 300), C.cropMove(key, 4, mid, 1, 10)]": `[{"x":0.5,"y":0.5},{"x":0.453,"y":0.406},{"x":0.547,"y":0.347},{"x":0.493,"y":0.467}]`,
		"[0, 250, 500, 1000, 1200, -5].map(function (s) { return C.zoomOfStep(wide, s); })":                                                           `[1,1.699,2.888,8.338,8.338,1]`,
		"[0, 1, 333, 1000].map(function (s) { return C.zoomOfStep(tiny, s); })":                                                                       `[1,1.001,1.587,4]`,
		"[null, 1, 1.7, 2.085, 8.338, 20].map(function (z) { return C.stepOfZoom(wide, z); })":                                                        `[0,0,250,346,1000,1000]`,
		"C.stepOfZoom({ w: 1, h: 1, spaceW: 1, spaceH: 1, fill: 1, max: 1 }, 2)":                                                                      `0`,
		"[C.fillZoom(wide), C.fillZoom(key), C.fillZoom(tiny)]":                                                                                       `[2.085,2,1]`,
		"C.ZOOM_STEPS": `1000`,
	}) {
		var got string
		p.js(`(function (C) {
			var wide = `+text(t, wideFrame)+`, key = `+text(t, keyFrame)+`;
			var tiny = { w: 100, h: 100, spaceW: 100, spaceH: 100, fill: 1, max: 4 }, mid = { x: 0.5, y: 0.5 };
			return JSON.stringify(`+script+`);
		}(window.CommanderCrop))`, &got)
		same(t, script, got, want)
	}
}

func TestChooseAPicture(t *testing.T) {
	each(t, map[string]struct{ page, tab string }{
		"KB7":        {"kb7", "buttons"},
		"DisplayPad": {"displaypad", "displaypad:buttons"},
	}, func(t *testing.T, c struct{ page, tab string }) {
		p := open(t, screen{})
		p.js(keepWork, nil)
		p.visitTab(c.page, c.tab)
		clicking(at(0), changeShows)(p)
		same(t, "the kinds", strings.HasSuffix(p.tiles(), "Picture"), true)
		p.next("__pickPicture", object{"wait": true, "change": object{"path": `C:\Example\evening.png`}})
		p.fromNow()
		clicking(kindPicture)(p)
		p.focus("while the file dialog is open", "pop:picture")
		same(t, "the button while the file dialog is open", p.say(choosePicture), "Choosing")
		clicking(choosePicture)(p)
		p.press("Enter", 0)
		same(t, "the calls while the file dialog is open", p.asked("__pickPicture", "importPicture"), []string{"__pickPicture"})
		p.release("__pickPicture", 1)
		p.forward(time.Second)
		same(t, "the calls after the choice", p.asked("importPicture"), []string{`importPicture {"path":"C:\\Example\\evening.png","kind":"picture"}`})
		same(t, "the row of the picture", p.say(popup+" .bpick"), "Choose picture / example.png")
		same(t, "what the button shows", p.inWork(`[w.show, w.picture.path]`), `["picture","media/pictures/example.png"]`)
		p.focus("after the choice", "pop:picture")
		same(t, "the text field", p.visible(popupText), false)
		p.fromNow()
		clicking(popupSave)(p)
		if got := p.asked("saveDeviceProfile"); len(got) != 1 || strings.Count(got[0], `"picture":"media/pictures/example.png"`) != 1 {
			t.Errorf("the save is %q", got)
		}
		same(t, "the first card", p.lines(firstCard), []string{"Picture: example"})
		p.fromNow()
		p.picks("night.png")
		clicking(changeShows, choosePicture)(p)
		same(t, "another choice", len(p.asked("importPicture")), 1)
	})
}

func TestPictureThatIsNotChosen(t *testing.T) {
	each(t, map[string]struct {
		call   string
		answer object
		says   string
	}{
		"Cancel":                 {"__pickPicture", object{}, ""},
		"no file dialog":         {"__pickPicture", object{"error": "__pickPicture: something broke"}, "Could not open the file dialog. Something broke."},
		"a file that is refused": {"importPicture", object{"error": "importPicture: this is not a PNG picture"}, "Could not use this file. This is not a PNG picture."},
	}, func(t *testing.T, c struct {
		call   string
		answer object
		says   string
	}) {
		p := open(t, screen{})
		p.js(keepWork, nil)
		clicking(at(0), changeShows)(p)
		if c.call == "importPicture" {
			p.picks("notes.png")
		}
		p.next(c.call, c.answer)
		clicking(kindPicture)(p)
		same(t, "the lines under the fields", p.shownErrors(), []string{})
		same(t, "the foot", p.footSays(), c.says)
		same(t, "the tiles", p.tiles(), "Text now, Plugin, Picture")
		same(t, "what the button shows", p.inWork(`[w.show, w.text, w.picture.path]`), `["text","Lights",""]`)
		p.focus("after it", "pop:kind:picture")
		p.picks("evening.png")
		clicking(kindPicture)(p)
		same(t, "the foot after the next choice", p.footSays(), "")
		same(t, "what the button shows after the next choice", p.inWork(`[w.show, w.picture.path]`), `["picture","media/pictures/example.png"]`)
		if c.call == "importPicture" {
			p.picks("notes.png")
		}
		p.next(c.call, c.answer)
		clicking(choosePicture)(p)
		same(t, "the tiles of a button with a picture", p.tiles(), "Text, Plugin, Picture now")
		same(t, "the lines under the picture", strings.Join(p.shownErrors(), ""), c.says)
		p.focus("at a button with a picture", "pop:picture")
	})
}

func TestNameOfALongFile(t *testing.T) {
	name := strings.Repeat("evening-over-the-long-valley-", 3) + "and the hills.png"
	p := openStage(t, false, aPicture(object{"picture": "media/pictures/" + name}))
	clicking(keyed("pop:step:1"))(p)
	for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
		p.resize(size.width, size.height)
		var is struct {
			Text    string
			Hidden  float64
			Matches bool
		}
		p.js(`(function (n) { return { text: n.textContent, hidden: Math.max(n.scrollWidth - n.clientWidth, n.scrollHeight - n.clientHeight), matches: n.title === "" }; }(document.querySelector(".bpick > .note")))`, &is)
		if is.Text != name || is.Hidden > 0 || !is.Matches {
			t.Errorf("at %d the name is %+v", size.width, is)
		}
	}
}

func TestAnotherChoiceWhileAPictureLoads(t *testing.T) {
	alongside(t)
	begin := func(place string) *page {
		p := open(t, screen{})
		p.js(keepWork, nil)
		if place == "place:0" {
			clicking(at(0), changeShows)(p)
		} else {
			clicking(keyed(place))(p)
		}
		p.picks("evening.png")
		p.next("importPicture", object{"wait": true})
		clicking(kindPicture)(p)
		return p
	}
	t.Run("the next step", func(t *testing.T) {
		p := begin("place:8")
		clicking(popupNext)(p)
		p.release("importPicture", 1)
		p.forward(time.Second)
		same(t, "what the button shows", p.inWork(`[w.show, w.picture.path]`), `["picture","media/pictures/example.png"]`)
	})
	t.Run("text", func(t *testing.T) {
		p := begin("place:0")
		clicking(kindText)(p)
		p.release("importPicture", 1)
		p.forward(time.Second)
		same(t, "what the button shows", p.inWork(`[w.show, w.picture.path]`), `["text","media/pictures/example.png"]`)
		same(t, "the text field", p.value(popupText), "Lights")
	})
	t.Run("Save", func(t *testing.T) {
		p := begin("place:0")
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the foot before the answer", p.foot(), "Cancel, Saving blue busy")
		p.release("importPicture", 1)
		p.forward(time.Second)
		if got := p.asked("saveDeviceProfile"); len(got) != 1 || !strings.Contains(got[0], `"picture":"media/pictures/example.png"`) {
			t.Errorf("the save is %q", got)
		}
	})
}

func TestPictureAndTextUntilSave(t *testing.T) {
	p := open(t, screen{})
	p.js(keepWork, nil)
	p.next("deviceProfile", aProfile("p1", aButton(0, "", aPicture(object{"pictureZoom": 2, "pictureX": 0.4, "pictureY": 0.6}))))
	p.wake()
	clicking(at(0), changeShows)(p)
	same(t, "the kinds", p.tiles(), "Text, Plugin, Picture now")
	same(t, "the row of the picture", p.say(popup+" .bpick"), "Choose picture / evening.png")
	clicking(kindText)(p)
	p.write(popupText, "Sky")
	p.fromNow()
	clicking(kindPicture)(p)
	same(t, "the file dialogs", p.asked("__pickPicture"), []string{})
	same(t, "the picture after going back", p.inWork(`w.picture`), `{"path":"media/pictures/evening.png","zoom":2,"x":0.4,"y":0.6}`)
	p.picks("evening.png")
	p.next("importPicture", object{"change": object{"path": "media/pictures/evening.png"}})
	clicking(choosePicture)(p)
	same(t, "the same picture chosen again", p.inWork(`w.picture`), `{"path":"media/pictures/evening.png","zoom":2,"x":0.4,"y":0.6}`)
	p.picks("night.png")
	clicking(choosePicture)(p)
	same(t, "another picture", p.inWork(`w.picture`), `{"path":"media/pictures/example.png","zoom":null,"x":null,"y":null}`)
	clicking(kindText)(p)
	same(t, "the text after going back", p.value(popupText), "Sky")
	clicking(popupSave)(p)
	if got := p.asked("saveDeviceProfile"); len(got) != 1 || !strings.Contains(got[0], `"title":"Sky"`) || strings.Contains(got[0], "pictures/") {
		t.Errorf("the save with the text is %q", got)
	}
}

func TestZoomOfAPicture(t *testing.T) {
	const zoom = `[w.picture.zoom, w.picture.x, w.picture.y]`
	p := openStage(t, false, aPicture(nil))
	same(t, "the fields", p.say(popup+" .bzoom"), "100% / Fit / Fill")
	p.focus("in step 2", "pop:zoom")
	clicking(pictureFill)(p)
	same(t, "Fill", p.inWork(zoom), `[2.085,null,null]`)
	same(t, "the slider after Fill", p.value(pictureZoom), "346")
	same(t, "the fields after Fill", p.say(popup+" .bzoom"), "208% / Fit / Fill / Reset picture")
	clicking(pictureFit)(p)
	same(t, "Fit", p.inWork(zoom), `[null,null,null]`)
	same(t, "the slider after Fit", p.value(pictureZoom), "0")
	p.setFocus(pictureZoom)
	p.press("End", 0)
	same(t, "the largest zoom", p.inWork(zoom), `[8.338,null,null]`)
	var said string
	p.js(`document.querySelector('[data-key="pop:zoom"]').getAttribute("aria-valuetext")`, &said)
	same(t, "what a screen reader hears", said, "834%")
	p.press("Home", 0)
	same(t, "the smallest zoom", p.inWork(zoom), `[null,null,null]`)
	p.press("ArrowRight", 0)
	same(t, "one step", p.inWork(zoom), `[1.002,null,null]`)
	clicking(pictureFill)(p)
	p.setFocus(stage)
	p.press("ArrowRight", withShift)
	same(t, "a moved picture", p.inWork(zoom), `[2.085,0.466,0.5]`)
	clicking(pictureReset)(p)
	same(t, "Reset picture", p.inWork(zoom), `[null,null,null]`)
	same(t, "the fields after Reset picture", p.say(popup+" .bzoom"), "100% / Fit / Fill")
	p.focus("after Reset picture", "pop:zoom")
	p.drag(pictureZoom, 40, func() {
		p.become("away")
		same(t, "the status while the slider is dragged", p.seen().Status, goesOn)
	})
	same(t, "the status after that", p.seen().Status, "KB7 not connected")

	t.Run("without a drawn picture", func(t *testing.T) {
		p := open(t, screen{})
		p.js(keepWork, nil)
		p.next("deviceProfile", aProfile("p1", aButton(0, "", aPicture(nil))))
		p.next("renderButton", object{"error": "renderButton: the picture can't be read"})
		p.next("renderButton", object{"error": "renderButton: the picture can't be read"})
		p.wake()
		clicking(at(0), changeShows, looksStep)(p)
		var off []bool
		p.js(`["zoom", "fit", "fill"].map(function (k) { return document.querySelector('[data-key="pop:' + k + '"]').disabled; })`, &off)
		same(t, "the fields are off", off, []bool{true, true, true})
		same(t, "the preview", p.say(popup+" .bpop-stage"), "Could not draw this button. The picture can't be read.")
	})
}

func TestDragThePicture(t *testing.T) {
	alongside(t)
	t.Run("KB7", func(t *testing.T) {
		p := openStage(t, false, aPicture(object{"pictureZoom": 3}))
		p.dragBy(stage, 57.8, -28.9, still)
		p.spot("dragged", pictureAt, 0.433, 0.567)
		p.focus("after a drag", "pop:stage")
		p.dragBy(stage, 0, 200, still)
		p.spot("dragged past the edge", pictureAt, 0.433, 0.347)
		p.press("ArrowLeft", 0)
		p.spot("one step", pictureAt, 0.4357, 0.347)
		p.press("ArrowUp", withShift)
		p.spot("ten steps", pictureAt, 0.4357, 0.394)
		clicking(popupSave)(p)
		if got := p.asked("saveDeviceProfile"); len(got) != 1 || !strings.Contains(got[0], `"pictureX":0.43`) || !strings.Contains(got[0], `"pictureZoom":3`) {
			t.Errorf("the save is %q", got)
		}
	})
	t.Run("DisplayPad", func(t *testing.T) {
		p := openStage(t, true, aPicture(object{"pictureZoom": 4}))
		var wide float64
		p.js(`document.querySelector('[data-key="pop:stage"]').clientWidth`, &wide)
		p.dragBy(stage, wide/102*15.2, 0, still)
		p.spot("dragged", pictureAt, 0.4, 0.5)
	})
}

func TestDragTheText(t *testing.T) {
	alongside(t)
	t.Run("KB7", func(t *testing.T) {
		p := openStage(t, false, nil)
		same(t, "the button before a drag", p.visible(moveBack), false)
		p.click(stage)
		p.forward(time.Second)
		same(t, "the text after a click", p.inWork(textAt), `[null,null]`)
		p.dragBy(stage, 28.9, -60.2, still)
		p.spot("dragged", textAt, 0.6, 0.678)
		p.focus("after a drag", "pop:stage")
		p.press("ArrowRight", 0)
		p.spot("one step", textAt, 0.6+1.0/142, 0.678)
		p.press("ArrowDown", withShift)
		p.spot("ten steps", textAt, 0.6+1.0/142, 0.678+10.0/148)
		p.dragBy(stage, -140, -140, still)
		p.dragBy(stage, -140, -140, still)
		same(t, "dragged past the edge", p.inWork(textAt), `[0,0]`)
		same(t, "the button after a drag", p.say(moveBack), "Reset position")
		clicking(moveBack)(p)
		same(t, "the text put back", p.inWork(textAt), `[null,null]`)
		same(t, "the button after that", p.visible(moveBack), false)
		p.focus("after that", "pop:stage")
	})
	t.Run("DisplayPad", func(t *testing.T) {
		p := openStage(t, true, object{"titleX": 0.5, "titleY": 0.5})
		same(t, "the button before a drag", p.visible(moveBack), false)
		var wide float64
		p.js(`document.querySelector('[data-key="pop:stage"]').clientWidth`, &wide)
		p.dragBy(stage, wide/102*15.2, wide/102*7.6, still)
		p.spot("dragged", textAt, 0.7, 0.6)
		clicking(moveBack)(p)
		same(t, "the text put back", p.inWork(textAt), `[0.5,0.5]`)
	})
	t.Run("DisplayPad with an icon", func(t *testing.T) {
		p := openStage(t, true, object{"titleX": 0.2, "titleY": 0.5, "symbol": "media/symbols/a.png"})
		clicking(moveBack)(p)
		same(t, "the text put back under the icon", p.inWork(textAt), `[null,null]`)
	})
	t.Run("DisplayPad with the text under the button", func(t *testing.T) {
		p := openStage(t, true, nil)
		same(t, "the button before a drag", p.visible(moveBack), false)
	})
}

func TestWhereThePreviewIsDragged(t *testing.T) {
	can := func(p *page) string {
		t.Helper()
		var out string
		p.js(`(function (n) { return n.tabIndex + " " + getComputedStyle(n).cursor; }(document.querySelector(".bpop-stage")))`, &out)
		return out
	}
	p := open(t, screen{})
	p.js(keepWork, nil)
	clicking(at(0), changeShows)(p)
	same(t, "in step 1", can(p), "-1 auto")
	p.dragBy(".bpop-stage", 30, 0, still)
	same(t, "the text after a drag in step 1", p.inWork(textAt), `[null,null]`)
	clicking(looksStep)(p)
	same(t, "in step 2", can(p), "0 move")
	p.setFocus(stage)
	p.press("ArrowRight", withCtrl)
	p.press("s", 0)
	p.setFocus(popupCancel)
	same(t, "the text after other keys", p.inWork(textAt), `[null,null]`)
	p.js(`testCtx.edit("title", function (w) { w.text = " "; })`, nil)
	same(t, "without a text", can(p), "-1 auto")
	p.js(`testCtx.edit("title", function (w) { w.show = "plugin"; w.value.id = "fuel"; })`, nil)
	same(t, "with a plugin's value", can(p), "0 move")
	p.js(`testCtx.edit("title", function (w) { w.show = "picture"; w.picture.path = "media/pictures/new.png"; })`, nil)
	p.forward(time.Second)
	same(t, "with a picture Commander says nothing of", can(p), "-1 auto")
	p.next("renderButton", object{"change": object{"picture": wideFrame}})
	p.js(`testCtx.edit("title", function (w) { w.picture.path = "media/pictures/other.png"; })`, nil)
	p.forward(time.Second)
	same(t, "with a picture", can(p), "0 move")
	p.next("renderButton", object{"error": "renderButton: the picture is gone"})
	p.js(`testCtx.edit("title", function (w) { w.picture.zoom = 2; })`, nil)
	p.forward(time.Second)
	same(t, "with a button that can't be drawn", can(p), "-1 auto")
}

func TestStateDuringADragOnThePreview(t *testing.T) {
	alongside(t)
	for name, more := range byName(map[string]object{"the text": nil, "the picture": aPicture(object{"pictureZoom": 3})}) {
		t.Run(name, func(t *testing.T) {
			p := openStage(t, false, more)
			p.dragBy(stage, 28.9, 0, func() {
				p.become("away")
				p.wake()
				same(t, "the status during the drag", p.seen().Status, goesOn)
				at := p.middle(stage)
				p.mouse("Moved", point{X: at.X + 57.8, Y: at.Y}, 1)
				p.forward(0)
			})
			same(t, "the status after the drag", p.seen().Status, "KB7 not connected")
			if name == "the text" {
				p.spot("where it was let go", textAt, 0.7, 0.878)
			} else {
				p.spot("where it was let go", pictureAt, 0.433, 0.5)
			}
		})
	}
}

func TestEndOfADragOnThePreview(t *testing.T) {
	alongside(t)
	t.Run("Escape puts it back", func(t *testing.T) {
		p := openStage(t, false, object{"titleX": 0.3, "titleY": 0.3})
		p.dragBy(stage, 28.9, 0, func() {
			p.spot("during the drag", textAt, 0.4, 0.3)
			p.press("Escape", 0)
			same(t, "after Escape", p.inWork(textAt), `[0.3,0.3]`)
			at := p.middle(stage)
			p.mouse("Moved", point{X: at.X + 60, Y: at.Y}, 1)
			p.forward(0)
		})
		same(t, "after letting go", p.inWork(textAt), `[0.3,0.3]`)
		p.popupOpen("after Escape in a drag", true)
		p.press("Escape", 0)
		p.popupOpen("after the next Escape", false)
	})
	t.Run("the popup closes", func(t *testing.T) {
		p := openStage(t, false, nil)
		p.dragBy(stage, 28.9, 0, func() {
			p.press("s", withCtrl)
			p.forward(time.Second)
			p.popupOpen("after Ctrl+S in a drag", false)
		})
		p.become("away")
		same(t, "the status after that", p.seen().Status, "KB7 not connected")
	})
	t.Run("another button of the mouse", func(t *testing.T) {
		p := openStage(t, false, nil)
		at := p.middle(stage)
		p.do("Input.dispatchMouseEvent", object{"type": "mousePressed", "x": at.X, "y": at.Y, "button": "middle", "buttons": 4, "clickCount": 1})
		p.do("Input.dispatchMouseEvent", object{"type": "mouseMoved", "x": at.X + 40, "y": at.Y, "button": "middle", "buttons": 4})
		p.do("Input.dispatchMouseEvent", object{"type": "mouseReleased", "x": at.X + 40, "y": at.Y, "button": "middle", "clickCount": 1})
		p.forward(time.Second)
		same(t, "the text", p.inWork(textAt), `[null,null]`)
	})
}

func TestHintOnThePreview(t *testing.T) {
	stands := func(p *page) string {
		t.Helper()
		hint, box := p.side(stageHint), p.side(".bpop-stage")
		if hint.Left < box.Left || hint.Right > box.Right || hint.Top < box.Top || hint.Bottom > box.Bottom || (hint.Bottom-hint.Top)*2 > box.Bottom-box.Top {
			t.Errorf("the hint stands at %+v, the preview at %+v", hint, box)
		}
		if hint.Top-box.Top < box.Bottom-hint.Bottom {
			return "top"
		}
		return "bottom"
	}
	p := openStage(t, false, nil)
	p.pointAway()
	same(t, "the hint at first", p.visible(stageHint), false)
	p.hover(stage)
	same(t, "the hint under the pointer", p.say(stageHint), dragText)
	same(t, "where it stands", stands(p), "top")
	p.pointAway()
	p.press("Tab", withShift)
	p.press("Tab", withShift)
	p.press("Tab", 0)
	p.setFocus(stage)
	p.press("ArrowUp", withShift)
	same(t, "the hint with the focus", p.say(stageHint), textKeys)
	named := func() string { return p.attribute(stage, "role") + "|" + p.attribute(stage, "aria-label") }
	same(t, "what a screen reader hears", named(), "img|The button. "+textKeys)
	for range 5 {
		p.press("ArrowUp", withShift)
	}
	same(t, "where it stands with the text above", stands(p), "bottom")
	p.dragBy(stage, 10, 0, func() {
		same(t, "the hint during a drag", p.visible(stageHint), false)
	})
	clicking(popupCancel)(p)

	p = openStage(t, false, aPicture(nil))
	p.hover(stage)
	same(t, "the hint at a picture", p.say(stageHint), dragPicture)
	p.resize(900, 600)
	p.hover(stage)
	same(t, "the hint in a small window", p.say(stageHint), dragPicture)
	stands = func(p *page) string {
		t.Helper()
		hint, box, top := p.side(stageHint), p.side(".bpop-stage"), p.side(".bpop-top")
		if hint.Bottom > box.Top+0.5 || hint.Top < top.Bottom-0.5 {
			t.Errorf("the hint stands at %+v, the preview at %+v under %+v", hint, box, top)
		}
		return ""
	}
	stands(p)
	p.setFocus(pictureZoom)
	p.press("Tab", withShift)
	p.setFocus(stage)
	p.press("ArrowUp", 0)
	same(t, "the hint at a picture with the focus", p.say(stageHint), pictureKeys)
	same(t, "what a screen reader hears at a picture", p.attribute(stage, "aria-label"), "The button. "+pictureKeys)
	stands(p)
}

func TestRimOnThePreview(t *testing.T) {
	p := openStage(t, true, aPicture(nil))
	rim, box := p.side(stageRim), p.side(".bpop-stage img")
	near(t, "the left edge of the rim", (rim.Left-box.Left)/(box.Right-box.Left)*102, 13)
	near(t, "the bottom of the rim", (box.Bottom-rim.Bottom)/(box.Bottom-box.Top)*102, 13)
	clicking(keyed("pop:step:1"))(p)
	same(t, "the rim in step 1", p.visible(stageRim), false)
	clicking(popupCancel)(p)

	same(t, "the rim at a text", openStage(t, true, nil).visible(stageRim), false)
	same(t, "the rim on the KB7", openStage(t, false, aPicture(nil)).visible(stageRim), false)
}

func TestPreviewFollowsADrag(t *testing.T) {
	const image = popup + " .bpop-stage img"
	source := func(p *page) string {
		var out string
		p.js(`document.querySelector(`+text(t, image)+`).getAttribute("src")`, &out)
		return out
	}
	drawn := func(name string) object {
		return object{"wait": true, "change": object{"png": "data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='568' height='592' id='" + name + "'/>"}}
	}
	p := openStage(t, false, nil)
	first := source(p)
	p.next("renderButton", drawn("one"))
	p.next("renderButton", drawn("two"))
	p.fromNow()
	at := p.middle(stage)
	p.mouse("Moved", at, 0)
	p.mouse("Pressed", at, 1)
	for i := range 6 {
		p.mouse("Moved", point{X: at.X + float64(5*(i+1)), Y: at.Y}, 1)
		p.forward(0)
	}
	large := func() int {
		return strings.Count(strings.Join(p.asked("renderButton"), " "), `"large":true`)
	}
	same(t, "the large pictures asked while the first one is drawn", large(), 1)
	same(t, "the preview until then", source(p), first)
	p.release("renderButton", 1)
	same(t, "the preview shows the first one", strings.Contains(source(p), "one"), true)
	same(t, "the next one is asked", large(), 2)
	p.release("renderButton", 1)
	same(t, "the preview shows the last one", strings.Contains(source(p), "two"), true)
	p.mouse("Released", point{X: at.X + 30, Y: at.Y}, 1)
	p.forward(time.Second)
	same(t, "the large pictures asked in all", large(), 2)
}

func TestDrawnPicturesInOneGo(t *testing.T) {
	p := open(t, screen{})
	p.js(`(function () {
		var D = window.CommanderButtonDraft, device = { id: "test", newTitle: null };
		window.testAsked = [];
		window.testDraws = window.CommanderButtonPictures.create({ device: device, plainError: String, call: function (name, args) {
			return new Promise(function (done) { testAsked.push({ title: args.button.title, done: function () { done({ png: "p" + args.button.title }); } }); });
		} });
		window.testButton = function (title) { return Object.assign(D.newButton(device, 1, 0), { title: String(title) }); };
		window.testAnswer = function () { testAsked.splice(0).forEach(function (a) { a.done(); }); };
		window.testTitles = function () { return testAsked.map(function (a) { return a.title; }).join(" "); };
		window.testWants = [];
		window.testOff = testDraws.onDrawn(function () { testWants.forEach(function (t) { testDraws.get(testButton(t)); }); });
	}()), 0`, nil)
	ask := func(script string) string {
		t.Helper()
		var out string
		p.js(script, &out)
		return out
	}
	settle := func() { p.forward(0) }
	same(t, "the calls at a time", ask(`testWants = [1, 2, 3, 4, 5, 6], testWants.forEach(function (t) { testDraws.get(testButton(t)); }), testTitles()`), "1 2 3 4")
	p.js(`testWants = [1, 2, 9], testAnswer()`, nil)
	settle()
	same(t, "what is asked after an answer", ask(`testTitles()`), "9")
	p.js(`testAnswer()`, nil)
	settle()
	p.js(`testWants = [], [21, 22, 23, 24].forEach(function (t) { testDraws.get(testButton(t)); }), testDraws.again(), testAsked.splice(0), 0`, nil)
	same(t, "the calls after everything is drawn again", ask(`testDraws.get(testButton(1)).src + " " + testTitles()`), "p1 1")
	p.js(`testAnswer()`, nil)
	settle()

	for i := range 20 {
		p.js(fmt.Sprintf(`testDraws.get(testButton("large %d"), true), testAnswer()`, i), nil)
		settle()
		p.js(`testDraws.get(testButton("large 0"), true), 0`, nil)
	}
	same(t, "a large picture that is still used", ask(`testDraws.get(testButton("large 0"), true).src`), "plarge 0")
	same(t, "a large picture of just now", ask(`testDraws.get(testButton("large 19"), true).src`), "plarge 19")
	same(t, "an old large picture", ask(`String(testDraws.get(testButton("large 2"), true))`), "null")

	var told int
	p.js(`window.testTold = 0, window.testOff2 = testDraws.onDrawn(function () { testTold += 1; }), testAnswer()`, nil)
	settle()
	p.js(`testOff2(), testDraws.get(testButton("last")), testAnswer()`, nil)
	settle()
	p.js(`testTold`, &told)
	same(t, "told until it is no longer asked", told, 1)
}

func TestPictureInAContrastTheme(t *testing.T) {
	p := openStage(t, true, aPicture(object{"pictureZoom": 3}))
	p.do("Emulation.setEmulatedMedia", object{"features": []object{{"name": "forced-colors", "value": "active"}, {"name": "prefers-reduced-motion", "value": "reduce"}}})
	same(t, "the rim", p.visible(stageRim), true)
	p.hover(stage)
	same(t, "the hint", p.say(stageHint), dragPicture)
	if *pictures != "" {
		p.picture(t, "button picture contrast theme")
	}
}

func TestLayoutOfThePicture(t *testing.T) {
	alongside(t)
	type shot struct {
		onPad bool
		more  object
		do    func(*page)
	}
	long := aPicture(object{"picture": "media/pictures/" + strings.Repeat("evening-over-the-long-valley-", 6) + ".png", "pictureZoom": 3})
	cases := map[string]shot{
		"choose":   {false, aPicture(nil), clicking(keyed("pop:step:1"))},
		"long":     {true, long, clicking(keyed("pop:step:1"))},
		"zoom":     {false, aPicture(object{"pictureZoom": 3}), func(*page) {}},
		"zoom pad": {true, aPicture(object{"pictureZoom": 3}), func(*page) {}},
		"text":     {false, object{"titleX": 0.4, "titleY": 0.3}, func(*page) {}},
		"text pad": {true, object{"titleX": 0.4, "titleY": 0.3}, func(*page) {}},
		"refused": {false, nil, func(p *page) {
			clicking(keyed("pop:step:1"))(p)
			p.picks("evening.png")
			p.next("importPicture", object{"error": "importPicture: " + strings.Repeat("this picture is too large. ", 5)})
			clicking(kindPicture)(p)
		}},
	}
	for _, theme := range themes {
		for name, c := range byName(cases) {
			t.Run(name+" "+theme, func(t *testing.T) {
				t.Parallel()
				p := openStage(t, c.onPad, c.more)
				p.js(`document.documentElement.dataset.theme = `+text(t, theme), nil)
				for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
					p.resize(size.width, size.height)
					if size.width == 1150 {
						c.do(p)
					}
					p.layout(t, fmt.Sprintf("button picture %s %s %d", name, theme, size.width))
					var unlabeled []string
					p.js(`Array.from(testLayout.unlabeled()).filter(function (k) { return k.indexOf("pop:") === 0; })`, &unlabeled)
					same(t, "the fields without a visible label", unlabeled, []string{})
				}
			})
		}
	}
}
