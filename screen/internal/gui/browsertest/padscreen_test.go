// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestScreenSavesOnlyWhatChanged, TestScreenAfterASaveBeforeTheNextState, TestScreenChangedOutside, TestLockPictureThatComesTooLate, TestLockPictureThatCannotBeShown,
	)
}

const padBrightness = "#dp-bright"

func (p *page) brightnessTo(key string) {
	p.t.Helper()
	p.setFocus(padBrightness)
	p.press(key, 0)
	p.forward(time.Second)
}

func TestScreenSavesOnlyWhatChanged(t *testing.T) {
	const crop = `,"lockZoom":null,"lockX":null,"lockY":null}`
	each(t, map[string]struct {
		do   func(*page)
		want string
	}{
		"the brightness":   {func(p *page) { p.brightnessTo("Home") }, `saveDisplayPad {"brightness":0}`},
		"the lock picture": {clicking(lockButton("remove")), `saveDisplayPad {"lockPicture":""` + crop},
		"both": {func(p *page) {
			p.brightnessTo("End")
			clicking(lockButton("remove"))(p)
		}, `saveDisplayPad {"brightness":100,"lockPicture":""` + crop},
	}, func(t *testing.T, c struct {
		do   func(*page)
		want string
	}) {
		p := onTheScreenTab(t, "media/pictures/night.png")
		c.do(p)
		p.fromNow()
		clicking(saveButton)(p)
		same(t, "the saves", p.asked("saveDisplayPad"), []string{c.want})
		p.bar("after the save", "")
	})
}

func TestScreenAfterASaveBeforeTheNextState(t *testing.T) {
	p := onTheScreenTab(t, "media/pictures/night.png")
	p.brightnessTo("Home")
	p.click(saveButton)
	p.forward(20 * time.Millisecond)
	p.bar("before the next state", "")
	same(t, "the brightness before the next state", p.value(padBrightness), "0")
	p.click(lockButton("remove"))
	p.fromNow()
	p.click(saveButton)
	p.forward(20 * time.Millisecond)
	same(t, "the picture before the next state", p.visible(lockButton("remove")), false)
	p.forward(time.Second)
	same(t, "the brightness in the end", p.value(padBrightness), "0")
	same(t, "the picture in the end", p.visible(lockButton("remove")), false)
	same(t, "the saves", p.asked("saveDisplayPad"), []string{`saveDisplayPad {"lockPicture":"","lockZoom":null,"lockX":null,"lockY":null}`})
	p.bar("in the end", "")
}

func (p *page) padBecomes(settings object) {
	p.t.Helper()
	p.js("chrome.webview.postMessage(JSON.stringify("+text(p.t, object{"id": 99999, "call": "saveDisplayPad", "args": settings})+"))", nil)
	p.forward(time.Second)
}

func TestScreenChangedOutside(t *testing.T) {
	p := onTheScreenTab(t, "media/pictures/night.png")
	p.brightnessTo("Home")
	p.padBecomes(object{"brightness": 20, "lockPicture": "media/pictures/new.png"})
	same(t, "the brightness", p.value(padBrightness), "0")
	same(t, "the line about the picture", p.say(lockCard+" .note:nth-of-type(2)"), "Picture: new")
	p.bar("after the change outside", screenWaits)
	p.padBecomes(object{"brightness": 0})
	p.bar("once the file has the same", "")
}

func TestLockPictureThatComesTooLate(t *testing.T) {
	each(t, map[string]struct {
		do   func(*page)
		says string
	}{
		"after Remove picture": {clicking(lockButton("remove")), "No picture chosen yet."},
		"after Discard": {func(p *page) {
			p.brightnessTo("Home")
			clicking(saveDiscard)(p)
		}, "Picture: night"},
	}, func(t *testing.T, c struct {
		do   func(*page)
		says string
	}) {
		p := onTheScreenTab(t, "media/pictures/night.png")
		p.next("__pickPicture", object{"change": object{"path": `C:\Example\day.png`}})
		p.next("importPicture", object{"wait": true})
		clicking(lockButton("choose"))(p)
		c.do(p)
		p.release("importPicture", 1)
		p.forward(time.Second)
		same(t, "the line about the picture", p.say(lockCard+" .note:nth-of-type(2)"), c.says)
		same(t, "the button", p.say(lockButton("choose")), "Choose picture")
		p.next("__pickPicture", object{"change": object{"path": `C:\Example\day.png`}})
		clicking(lockButton("choose"))(p)
		same(t, "the line after the next choice", p.say(lockCard+" .note:nth-of-type(2)"), "Picture: example")
	})
}

func TestLockPictureThatCannotBeShown(t *testing.T) {
	p := open(t, screen{setup: object{"state": object{"displaypad": object{"lockPicture": "media/pictures/night.png"}}}})
	p.next("renderLockPicture", object{"error": "renderLockPicture: the picture can't be read"})
	p.visitTab("displaypad", "displaypad:screen")
	same(t, "the errors", p.seen().Errors, []string{"Could not use this file. The picture can't be read."})
	same(t, "the preview", p.visible(lockShown+" img"), false)
	p.brightnessTo("Home")
	same(t, "the errors after another change", p.seen().Errors, []string{"Could not use this file. The picture can't be read."})
	p.wake()
	same(t, "the errors once it can be read", p.seen().Errors, []string{})
	same(t, "the preview once it can be read", p.visible(lockShown+" img"), true)
}
