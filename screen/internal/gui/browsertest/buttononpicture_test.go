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
	for where, more := range map[string]object{"top ": nil, "bottom ": {"titleX": 0.5, "titleY": 0.2}} {
		p := openStage(t, false, textOnAPicture("Sky", more))
		same(t, "the hint at the text", stands(p), where+dragText)
		clicking(keyed("pop:step:1"))(p)
		same(t, "the hint at the picture", stands(p), where+dragPicture)
	}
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
	for _, c := range bothDevices {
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
