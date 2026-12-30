// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestEmptyTextOnAPicture, TestListOfValuesForAPicture, TestHintBesideTheTextOnAPicture, TestKeysOnThePicture, TestTextThatWasOffOnAPicture, TestRoomForTheTextOnAPicture,
		TestActionInPlaceOfAValueOnAPicture, TestFirstFieldOfTextOnAPicture,
		TestDragWhatIsUnderThePointer, TestPictureAtFitWithText, TestArrowsWithTextOnAPicture, TestTextBeforeThePreviewArrives, TestTextBoxInThePreview, TestDragAValueOnAPicture,
		TestHintUntilTheNextDrawing, TestTabToThePreviewUnderThePointer,
	)
}

const (
	nothingOver = `[data-key="pop:over:nothing"]`
	textOver    = `[data-key="pop:over:text"]`
	valueOver   = `[data-key="pop:over:plugin"]`
)

func textOnAPicture(title string, more object) object {
	out := aPicture(object{"title": title, "pictureText": true})
	for key, v := range more {
		out[key] = v
	}
	return out
}

func (p *page) rowsBelow() float64 {
	p.t.Helper()
	var more float64
	p.js(`(function (n) { return n.scrollHeight - n.clientHeight; }(document.querySelector(".bpop-body")))`, &more)
	return more
}

func TestEmptyTextOnAPicture(t *testing.T) {
	p := openStage(t, false, textOnAPicture("Sky", nil))
	same(t, "the preview with a text", p.attribute(stage, "tabindex"), "0")
	clicking(keyed("pop:step:1"))(p)
	p.setFocus(popupText)
	p.js(`document.querySelector('[data-key="pop:text"]').select()`, nil)
	p.press("Delete", 0)
	same(t, "the field", p.value(popupText), "")
	same(t, "the choice", p.attribute(textOver, "aria-pressed"), "true")
	clicking(looksStep)(p)
	same(t, "the rows", p.rowsOfTheLook(), "Text color, Font")
	p.pointAway()
	p.hover(".bpop-stage")
	same(t, "the hint without a text", p.visible(stageHint), false)
	p.dragBy(".bpop-stage", 30, -60, still)
	same(t, "the place after a drag", p.inWork(textAt), `[null,null]`)
	p.fromNow()
	clicking(popupSave)(p)
	same(t, "what is saved", p.sent("picture", "pictureText", "title"), `0 "media/pictures/evening.png" null ""`)
	same(t, "the card", p.lines(firstCard), []string{"Picture: evening"})
}

func TestListOfValuesForAPicture(t *testing.T) {
	p := onThePad(t, screen{}, textOnAPicture("Sky", nil))
	clicking(at(0), changeShows)(p)
	p.fromNow()
	clicking(valueOver)(p)
	p.focus("in the list", "pop:search")
	same(t, "the choices beside the list", p.visible(valueOver), false)
	same(t, "the button until a value is chosen", p.inWork(`[b.title, b.pictureText, b.plugin]`), `["Sky",true,""]`)
	same(t, "the pictures asked with a value that isn't chosen", strings.Contains(strings.Join(p.asked("renderButton"), " "), "{value}"), false)
	for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
		p.resize(size.width, size.height)
		p.layout(t, "values for a picture")
		same(t, "what is below the list", p.rowsBelow(), 0.0)
	}
	p.press("Escape", 0)
	p.popupOpen("after Escape in the list", true)
	p.focus("after Escape in the list", "pop:over:plugin")
	same(t, "the choice after Escape", p.attribute(textOver, "aria-pressed"), "true")
	same(t, "Save after Escape", p.foot(), "Cancel, Save blue")

	clicking(valueOver)(p)
	p.valueOf("Flight", "speed")
	p.focus("after the choice", "pop:value")
	same(t, "the choice", p.attribute(valueOver, "aria-pressed"), "true")
	same(t, "the button", p.inWork(`[b.picture, b.pictureText, b.pluginValue, b.title]`), `["media/pictures/evening.png",true,"speed",""]`)
	clicking(nothingOver, valueOver)(p)
	p.focus("with a value of before", "pop:value")
}

func TestHintBesideTheTextOnAPicture(t *testing.T) {
	stands := func(p *page) string {
		t.Helper()
		p.pointAway()
		p.hover(stage)
		hint, box := p.side(stageHint), p.side(".bpop-stage")
		if hint.Top-box.Top < box.Bottom-hint.Bottom {
			return "top " + p.say(stageHint)
		}
		return "bottom " + p.say(stageHint)
	}
	for where, more := range byName(map[string]object{"top ": {"pictureZoom": 3}, "bottom ": {"pictureZoom": 3, "titleX": 0.5, "titleY": 0.2}}) {
		p := openStage(t, false, textOnAPicture("Sky", more))
		same(t, "beside the text in the second step", stands(p), where+dragPicture)
		clicking(keyed("pop:step:1"))(p)
		same(t, "beside the text in the first step", stands(p), where+dragPicture)
	}
}

func previewPoint(p *page, x, y float64) point {
	p.t.Helper()
	var at point
	p.js(`(function (n) {
		var r = n.getBoundingClientRect();
		var b = CommanderCrop.pictureBox(testCtx.device.frame);
		return {
			x: r.left + n.clientLeft + n.clientWidth * (b.x + `+text(p.t, x)+` * b.pw) / b.w,
			y: r.top + n.clientTop + n.clientHeight * (b.y + `+text(p.t, y)+` * b.ph) / b.h
		};
	}(document.querySelector(".bpop-stage")))`, &at)
	return at
}

func checkPointer(p *page, at point, hint string, rim bool) {
	p.t.Helper()
	p.mouse("Moved", at, 0)
	p.forward(0)
	same(p.t, "drag hint", p.say(stageHint), hint)
	same(p.t, "picture rim", p.visible(stageRim), rim)
	var moves bool
	p.js(`getComputedStyle(document.querySelector(".bpop-stage")).cursor === "move"`, &moves)
	same(p.t, "move cursor", moves, hint != "")
}

func TestDragWhatIsUnderThePointer(t *testing.T) {
	for _, pad := range []bool{false, true} {
		for _, step := range []string{keyed("pop:step:1"), looksStep} {
			p := openStage(t, pad, textOnAPicture("Sky", object{"pictureZoom": 3, "titleX": 0.5, "titleY": 0.72}))
			clicking(step)(p)
			title, sky := previewPoint(p, 0.5, 0.72), previewPoint(p, 0.5, 0.3)
			for _, textFirst := range []bool{true, false} {
				start, end, hint := sky, title, dragPicture
				if textFirst {
					start, end, hint = title, sky, dragText
				}
				checkPointer(p, start, hint, pad && !textFirst)
				p.mouse("Pressed", start, 1)
				p.mouse("Moved", end, 1)
				p.forward(time.Second)
				same(t, "hint while dragging", p.say(stageHint), hint)
				same(t, "rim while dragging", p.visible(stageRim), pad && !textFirst)
				if textFirst {
					p.spot("text follows the pointer", textAt, 0.5, 0.3)
					same(t, "picture stays", p.inWork(pictureAt), `[null,null]`)
				} else {
					p.spot("text stays", textAt, 0.5, 0.72)
					same(t, "picture moves", p.inWork("w.picture.y < 0.5"), "true")
				}
				p.press("Escape", 0)
				p.mouse("Released", end, 1)
				p.forward(time.Second)
				p.spot("text after Escape", textAt, 0.5, 0.72)
				same(t, "picture after Escape", p.inWork(pictureAt), `[null,null]`)
				p.popupOpen("after Escape", true)
			}
		}
	}
}

func TestPictureAtFitWithText(t *testing.T) {
	p := openStage(t, true, textOnAPicture("Sky", object{"titleX": 0.5, "titleY": 0.75}))
	for _, step := range []string{looksStep, keyed("pop:step:1")} {
		clicking(step)(p)
		checkPointer(p, previewPoint(p, 0.5, 0.75), dragText, false)
		checkPointer(p, p.middle(stage), "", false)
		p.dragBy(stage, 24, 0, still)
		same(t, "picture at Fit", p.inWork(pictureAt), `[null,null]`)
		p.spot("text beside the pointer", textAt, 0.5, 0.75)
		p.pointAway()
		p.setFocus(stage)
		p.press("ArrowLeft", 0)
		same(t, "keys at Fit", p.say(stageHint), textKeys)
		p.spot("text at Fit", textAt, 0.5-1.0/76, 0.75)
		p.press("ArrowRight", 0)
	}
	clicking(pictureFill)(p)
	checkPointer(p, p.middle(stage), dragPicture, true)
	clicking(pictureFit)(p)
	checkPointer(p, p.middle(stage), "", false)
}

func TestArrowsWithTextOnAPicture(t *testing.T) {
	p := openStage(t, false, textOnAPicture("Sky", object{"pictureZoom": 3, "titleX": 0.5, "titleY": 0.5}))
	clicking(keyed("pop:step:1"))(p)
	checkPointer(p, p.middle(stage), dragText, false)
	p.setFocus(stage)
	p.press("ArrowRight", withShift)
	same(t, "keys in step 1", p.say(stageHint), pictureKeys)
	p.spot("picture in step 1", pictureAt, 0.477, 0.5)
	p.spot("text in step 1", textAt, 0.5, 0.5)
	clicking(looksStep)(p)
	checkPointer(p, previewPoint(p, 0.1, 0.2), dragPicture, false)
	p.setFocus(stage)
	p.press("ArrowUp", withShift)
	same(t, "keys in step 2", p.say(stageHint), textKeys)
	p.spot("text in step 2", textAt, 0.5, 0.5-10.0/148)
	p.spot("picture in step 2", pictureAt, 0.477, 0.5)
	clicking(moveBack)(p)
	same(t, "reset the text", p.inWork(textAt), `[null,null]`)
	p.spot("picture after Reset position", pictureAt, 0.477, 0.5)
	p.press("ArrowUp", 0)
	before := p.inWork(textAt)
	same(t, "text moved again", before != `[null,null]`, true)
	clicking(keyed("pop:step:1"), pictureReset)(p)
	same(t, "reset the picture", p.inWork(pictureAt), `[null,null]`)
	same(t, "text after Reset picture", p.inWork(textAt), before)
}

func TestTextBeforeThePreviewArrives(t *testing.T) {
	p := openStageWithDrawing(t, false, textOnAPicture("Sky", object{"pictureZoom": 3}), object{
		"wait": true, "change": object{"text": object{"x": 0.26, "y": 0.25, "w": 0.2, "h": 0.16}},
	})
	clicking(keyed("pop:step:1"))(p)
	low := previewPoint(p, 0.5, 0.84)
	checkPointer(p, low, dragText, false)
	p.mouse("Pressed", low, 1)
	p.release("renderButton", 1)
	p.forward(time.Second)
	same(t, "still holding the text", p.say(stageHint), dragText)
	p.mouse("Released", low, 1)
	p.forward(time.Second)
	checkPointer(p, low, dragPicture, false)
	checkPointer(p, previewPoint(p, 0.26, 0.25), dragText, false)
	same(t, "a press without moving", p.inWork(textAt), `[null,null]`)
}

func TestHintUntilTheNextDrawing(t *testing.T) {
	p := openStageWithDrawing(t, false, textOnAPicture("Sky", object{"pictureZoom": 3, "titleX": 0.5, "titleY": 0.75}), object{
		"change": object{"text": object{"x": 0.5, "y": 0.75, "w": 0.3, "h": 0.2}},
	})
	start, end := previewPoint(p, 0.5, 0.75), previewPoint(p, 0.5, 0.3)
	checkPointer(p, start, dragText, false)
	p.mouse("Pressed", start, 1)
	p.next("renderButton", object{"wait": true, "change": object{"text": object{"x": 0.5, "y": 0.3, "w": 0.3, "h": 0.2}}})
	p.mouse("Moved", end, 1)
	p.forward(0)
	p.mouse("Released", end, 1)
	p.forward(0)
	same(t, "the hint before the text is drawn again", p.say(stageHint), dragText)
	checkPointer(p, start, dragPicture, false)
	checkPointer(p, end, dragText, false)
	p.release("renderButton", 1)
	p.forward(time.Second)
	same(t, "the hint after that", p.say(stageHint), dragText)
}

func TestTabToThePreviewUnderThePointer(t *testing.T) {
	p := openStage(t, false, textOnAPicture("Sky", object{"pictureZoom": 3, "titleX": 0.5, "titleY": 0.75}))
	checkPointer(p, previewPoint(p, 0.5, 0.2), dragPicture, false)
	p.setFocus(looksStep)
	p.press("Tab", 0)
	p.focus("after Tab", "pop:stage")
	same(t, "the hint after Tab", p.say(stageHint), textKeys)
	checkPointer(p, previewPoint(p, 0.5, 0.25), dragPicture, false)
}

func TestTextBoxInThePreview(t *testing.T) {
	for _, pad := range []bool{false, true} {
		for _, box := range []object{
			{"x": 0.28, "y": 0.25, "w": 0.42, "h": 0.3},
			{"x": 0.28, "y": 0.25},
		} {
			p := openStageWithDrawing(t, pad, textOnAPicture("Sky", object{"pictureZoom": 3}), object{"change": object{"text": box}})
			checkPointer(p, previewPoint(p, 0.28, 0.25), dragText, false)
			if box["w"] != nil {
				checkPointer(p, previewPoint(p, 0.48, 0.39), dragText, false)
				checkPointer(p, previewPoint(p, 0.55, 0.25), dragPicture, pad)
			}
			checkPointer(p, previewPoint(p, 0.5, 0.81), dragPicture, pad)
			if p.side(stageHint).Top < previewPoint(p, 0.28, 0.4).Y {
				t.Error("the picture hint covers the text")
			}
		}
	}
	p := openStageWithDrawing(t, false, textOnAPicture("I", object{"pictureZoom": 3}), object{"change": object{"text": object{"x": 0.5, "y": 0.5, "w": 0.01, "h": 0.02}}})
	p.resize(900, 600)
	at := p.middle(stage)
	at.X += 11
	checkPointer(p, at, dragText, false)
	at.X += 12
	checkPointer(p, at, dragPicture, false)
}

func TestDragAValueOnAPicture(t *testing.T) {
	p := onThePad(t, screen{}, textOnAPicture("", object{
		"plugin": "sc", "pluginValue": "speed", "pluginText": "Speed\n{value}", "steps": []object{},
		"pictureZoom": 3, "titleX": 0.5, "titleY": 0.5, "titleOnKey": true,
	}))
	p.next("renderButton", object{"change": object{"picture": keyFrame, "text": object{"x": 0.5, "y": 0.5, "w": 0.7, "h": 0.4}}})
	clicking(at(0), changeShows)(p)
	checkPointer(p, previewPoint(p, 0.82, 0.33), dragText, false)
	p.dragBy(stage, 35, 0, still)
	same(t, "value moved", p.inWork("w.titleX > 0.5"), "true")
	same(t, "picture stayed", p.inWork(pictureAt), `[null,null]`)
	clicking(looksStep)(p)
	checkPointer(p, previewPoint(p, 0.15, 0.8), dragPicture, true)
}

func TestKeysOnThePicture(t *testing.T) {
	p := onThePad(t, screen{}, aPicture(nil))
	clicking(at(0), changeShows)(p)
	p.setFocus(nothingOver)
	for _, key := range []string{"pop:over:text", "pop:over:plugin"} {
		p.press("ArrowRight", 0)
		p.focus("after an arrow", key)
	}
	same(t, "the choice after the arrows", p.attribute(nothingOver, "aria-pressed"), "true")
	p.press("Enter", 0)
	p.focus("after Enter on Plugin", "pop:search")
	p.press("Escape", 0)
	p.press("ArrowLeft", 0)
	p.press("Enter", 0)
	p.focus("after Enter on Text", "pop:text")
	p.press("Tab", withShift)
	p.focus("before the text", "pop:over:text")
	p.press("ArrowLeft", 0)
	p.press("Enter", 0)
	p.focus("after Enter on Nothing", "pop:over:nothing")
}

func TestTextThatWasOffOnAPicture(t *testing.T) {
	p := openStage(t, false, textOnAPicture("Sky", nil))
	clicking(keyed("pop:step:1"), kindText, looksStep, valueSwitch, keyed("pop:step:1"), kindPicture)(p)
	same(t, "the choice", p.attribute(textOver, "aria-pressed"), "true")
	same(t, "the note", p.namesIn(popup+" .bfield:not([hidden]) > .note:not([hidden], .error)"), []string{})
	same(t, "the button", p.inWork(`[b.title, b.pictureText, b.hideTitle]`), `["Sky",true,false]`)
}

func TestRoomForTheTextOnAPicture(t *testing.T) {
	p := openStage(t, false, textOnAPicture("Sky", nil))
	clicking(keyed("pop:step:1"))(p)
	near(t, "the height of the kinds", p.side(kindPicture).Bottom-p.side(kindPicture).Top, 64)
	p.next("renderButton", object{"change": object{"cut": true}})
	p.write(popupText, " over the long valley")
	p.forward(time.Second)
	same(t, "the line under the text", p.shownErrors(), []string{"This text doesn't fit on the button. Shorten it."})
	same(t, "what is below at the normal size", p.rowsBelow(), 0.0)

	p = openStage(t, false, textOnAPicture("Sky", nil))
	p.resize(900, 600)
	clicking(keyed("pop:step:1"))(p)
	p.next("renderButton", object{"change": object{"cut": true}})
	p.write(popupText, " and the hills")
	p.forward(time.Second)
	line, body := p.side(popup+" .bfield:not([hidden]) > .error:not([hidden])"), p.side(".bpop-body")
	if line.Bottom > body.Bottom || line.Top < body.Top {
		t.Errorf("the line under the text stands at %+v, what is in view is %+v", line, body)
	}
}

func TestFirstFieldOfTextOnAPicture(t *testing.T) {
	p := openStage(t, false, textOnAPicture("Sky", nil))
	p.focus("in step 2", "pop:text-color:white")
	for _, c := range byName(bothDevices) {
		p := lookOfSeveral(t, c, []object{aButton(0, "", textOnAPicture("Gear", nil)), aButton(1, "", textOnAPicture("Map", nil))}, 0, 1)
		p.focus("with several", "pop:text-color:white")
	}
}

func TestActionInPlaceOfAValueOnAPicture(t *testing.T) {
	p := fleet(t, aPicture(object{"pictureText": true, "plugin": "sc", "pluginValue": "heart_rate", "pluginText": "Heart rate\n{value}", "steps": []object{}}))
	clicking(at(0), changeShows, kindPlugin, valueField, scGroup("Emotes"), scLine("wave"), kindPicture)(p)
	same(t, "the choice", p.attribute(nothingOver, "aria-pressed"), "true")
	same(t, "the button", p.inWork(`[b.picture, !!b.pictureText, b.plugin]`), `["media/pictures/evening.png",false,""]`)
	clicking(valueOver)(p)
	p.focus("after Plugin", "pop:search")
}
