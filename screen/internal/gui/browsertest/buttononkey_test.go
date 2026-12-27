// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
)

func init() {
	comparedTests = append(comparedTests,
		TestPlaceOfTheTextOnAKey, TestTextMovedBeforeOnAKey, TestTextMovedOnTheKB7, TestIconSizesOnAKey, TestTextIsMeasuredForAKey,
	)
}

const (
	onKey  = `[w.titleX, w.titleY, b.titleOnKey]`
	anIcon = "media/symbols/mic.png"
)

func (p *page) perPixel() float64 {
	p.t.Helper()
	var wide float64
	p.js(`document.querySelector('[data-key="pop:stage"]').clientWidth`, &wide)
	return wide / 102
}

func TestPlaceOfTheTextOnAKey(t *testing.T) {
	p := openStage(t, true, object{"symbol": anIcon})
	k := p.perPixel()
	same(t, "before a drag", p.inWork(onKey), `[null,null,false]`)
	p.dragBy(stage, k*7.6, k*-15.2, still)
	p.spot("dragged from where it is drawn", textAt, 0.6, 0.58)
	same(t, "dragged", p.inWork("b.titleOnKey"), "true")
	p.press("ArrowLeft", 0)
	p.press("ArrowDown", withShift)
	p.spot("one pixel and ten", textAt, 0.6-1.0/76, 0.58+10.0/76)
	p.dragBy(stage, k*7.6, 0, func() { p.press("Escape", 0) })
	p.spot("after Escape", textAt, 0.6-1.0/76, 0.58+10.0/76)
	same(t, "after Escape in a drag", p.inWork("b.titleOnKey"), "true")
	clicking(moveBack)(p)
	same(t, "after Reset position", p.inWork(onKey), `[null,null,false]`)
	p.dragBy(stage, k*7.6, 0, func() { p.press("Escape", 0) })
	same(t, "after Escape in the first drag", p.inWork(onKey), `[null,null,false]`)
	p.js(`testCtx.edit("color", function (w) { w.color = "#FF5C5C"; })`, nil)
	p.press("ArrowUp", 0)
	p.spot("a key before the new picture is there", textAt, 0.5, 0.78-1.0/76)
	p.savedAs(`"titleOnKey":true`)

	p = openStage(t, true, object{"titleX": 0.5, "titleY": 0.5})
	p.setFocus(stage)
	p.press("ArrowUp", 0)
	same(t, "one step up", p.inWork("b.titleOnKey"), "true")
	p.press("ArrowDown", 0)
	same(t, "back in its own place", p.inWork(onKey), `[0.5,0.5,false]`)
	same(t, "Reset position in its own place", p.visible(moveBack), false)
	clicking(icon("mic"))(p)
	same(t, "with an icon", p.inWork(onKey), `[null,null,false]`)
	p.js(`testCtx.edit("title", function (w) { w.titleX = w.titleY = 0.487; w.titleOnKey = true; })`, nil)
	p.setFocus(stage)
	p.press("ArrowDown", 0)
	p.press("ArrowRight", 0)
	same(t, "in the middle of the icon", p.inWork(onKey), `[0.5,0.5,true]`)
	same(t, "Reset position in the middle of the icon", p.visible(moveBack), true)
	clicking(icon("none"), icon("mic"))(p)
	same(t, "with the icon chosen again", p.inWork(onKey), `[null,null,false]`)
}

func TestTextMovedBeforeOnAKey(t *testing.T) {
	was := object{"titleX": 0.2, "titleY": 0.4, "symbol": anIcon}
	p := openStage(t, true, was)
	k := p.perPixel()
	same(t, "the size of its icon", p.sizeShown(), "60% of 30 to 70")
	clicking(ink("green"))(p)
	p.savedAs(`"titleOnKey":false`)

	p = openStage(t, true, was)
	p.next("renderButton", object{"change": object{"text": object{"x": 0.3, "y": 0.5}}})
	p.next("renderButton", object{"change": object{"text": object{"x": 0.3, "y": 0.5}}})
	clicking(ink("green"))(p)
	p.dragBy(stage, k*7.6, k*7.6, still)
	p.spot("dragged from where it is drawn", textAt, 0.4, 0.6)
	same(t, "moved now", p.inWork("b.titleOnKey"), "true")
	same(t, "the size of its icon after that", p.sizeShown(), "50% of 30 to 54")
}

func TestTextMovedOnTheKB7(t *testing.T) {
	p := openStage(t, false, nil)
	p.dragBy(stage, 28.9, -60.2, still)
	p.spot("dragged", textAt, 0.6, 0.678)
	same(t, "on the KB7", p.inWork("b.titleOnKey"), "false")
}

func TestIconSizesOnAKey(t *testing.T) {
	p := onThePad(t, screen{}, with(aValue("sc", "speed", "Speed\n{value}"), "symbol", anIcon))
	p.lookOf(0)
	same(t, "a name above a value", p.sizeShown(), "34% of 30 to 36")
	clicking(frameSwitch)(p)
	same(t, "without the frame", p.sizeShown(), "35% of 30 to 38")
	clicking(valueSwitch)(p)
	same(t, "without the text", p.sizeShown(), "90% of 30 to 100")
	p = onThePad(t, screen{}, object{"title": "Landing gear\nDeploy", "symbol": anIcon})
	p.lookOf(0)
	same(t, "a text on two lines", p.sizeShown(), "34% of 30 to 36")
	p.setFocus(sizeSlider)
	p.press("End", 0)
	same(t, "the largest", p.sizeShown()+" "+p.inWork("b.symbolSize"), "36% / Reset size of 30 to 36 36")
	p = onThePad(t, screen{}, aValue("sc", "speed", "{value}"))
	p.lookOf(0)
	clicking(icon("mic"))(p)
	same(t, "a value alone", p.sizeShown(), "50% of 30 to 54")
}

func TestTextIsMeasuredForAKey(t *testing.T) {
	p := onThePad(t, screen{}, nil)
	last := func(when string, want ...string) {
		t.Helper()
		all := p.asked("fitTitle")
		for _, part := range want {
			if len(all) == 0 || !strings.Contains(all[len(all)-1], part) {
				t.Errorf("%s: asked %q, want %s", when, all, part)
			}
		}
		p.fromNow()
	}
	p.fromNow()
	clicking(at(8), kindPlugin, scGroup("Emotes"), scLine("wave"), popupNext)(p)
	last("in a frame", `"device":"displaypad"`, `"symbol":""`, `"titleX":null`)
	clicking(icon("mic"))(p)
	last("under an icon", `"device":"displaypad"`, `"symbol":"media/symbols/mic.png"`, `"symbolSize":null`)
	p.setFocus(sizeSlider)
	p.press("End", 0)
	last("under the largest icon", `"symbolSize":100`)
	clicking(frameSwitch)(p)
	last("without a frame", `"device":"displaypad"`, `"frame":false`, `"symbol":"media/symbols/mic.png"`)
	p.setFocus(stage)
	p.press("ArrowUp", 0)
	same(t, "what is asked when it moves", p.asked("fitTitle"), []string{})
}
