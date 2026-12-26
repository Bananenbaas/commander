// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestLastFontWins, TestAnotherFontFileWhileOneIsFetched, TestLastIconWinsAfterAnotherStep, TestLastPictureWins, TestPictureThatFailsAfterAnother, TestTileAfterTheFileDialog,
		TestLeaveWhileAChoiceIsFetched, TestDoubleClickInTheMenu, TestDoubleClickThatOpensSomething, TestTextThatFitsItsFont,
	)
}

func (p *page) moreFonts() {
	p.t.Helper()
	p.setFocus(fontList)
	p.press("End", 0)
	p.press("Enter", 0)
	p.forward(time.Second)
}

func (p *page) fetchedFont(name string, more object) {
	p.t.Helper()
	p.next("__pickFont", object{"change": object{"path": `C:\Fonts\` + name}})
	plan := object{"change": object{"path": "media/fonts/" + name}}
	for key, v := range more {
		plan[key] = v
	}
	p.next("importFont", plan)
}

func TestLastFontWins(t *testing.T) {
	each(t, map[string]func(*page){
		"in the same visit": func(*page) {},
		"in the next visit": clicking(keyed("pop:step:1"), lookStep),
	}, func(t *testing.T, between func(*page)) {
		p := open(t, screen{})
		p.lookOf(0)
		p.fetchedFont("mine.ttf", object{"wait": true})
		p.moreFonts()
		between(p)
		p.setFocus(fontList)
		p.press("Home", 0)
		p.press("ArrowDown", 0)
		same(t, "the font that was chosen last", p.value(fontList), "Orbitron")
		p.fromNow()
		clicking(popupSave)(p)
		p.release("importFont", 1)
		p.forward(time.Second)
		p.popupOpen("after the older answer", false)
		p.savedButton(0, object{"font": "Orbitron"})
	})
	t.Run("two files", func(t *testing.T) {
		p := open(t, screen{})
		p.lookOf(0)
		p.fetchedFont("first.ttf", object{"wait": true})
		p.moreFonts()
		clicking(keyed("pop:step:1"), lookStep)(p)
		p.fetchedFont("second.ttf", nil)
		p.moreFonts()
		same(t, "the second file", p.value(fontList), "media/fonts/second.ttf")
		p.release("importFont", 1)
		p.forward(time.Second)
		same(t, "the second file after the older answer", p.value(fontList), "media/fonts/second.ttf")
	})
}

func TestAnotherFontFileWhileOneIsFetched(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	p.fetchedFont("first.ttf", object{"wait": true})
	p.moreFonts()
	p.setFocus(fontList)
	p.press("Home", 0)
	p.press("ArrowDown", 0)
	p.fetchedFont("second.ttf", nil)
	p.moreFonts()
	same(t, "the second file", p.value(fontList), "media/fonts/second.ttf")
	p.release("importFont", 1)
	p.forward(time.Second)
	same(t, "the second file after the older answer", p.value(fontList), "media/fonts/second.ttf")
}

func TestLastIconWinsAfterAnotherStep(t *testing.T) {
	fromFile := func(p *page) {
		p.next("__pickPicture", object{"change": object{"path": `C:\Pictures\mine.png`}})
		p.next("importPicture", object{"wait": true, "change": object{"path": "media/symbols/mine.png"}})
		clicking(moreIcons, iconFile)(p)
	}
	heldPlay := func(p *page) {
		p.next("useSymbol", object{"wait": true})
		clicking(icon("play"))(p)
	}
	each(t, map[string]struct {
		first      func(*page)
		call, last string
		want       string
	}{
		"another icon":       {heldPlay, "useSymbol", "chat", "media/symbols/chat.png"},
		"none":               {heldPlay, "useSymbol", "none", ""},
		"after a file":       {fromFile, "importPicture", "chat", "media/symbols/chat.png"},
		"none after a file ": {fromFile, "importPicture", "none", ""},
	}, func(t *testing.T, c struct {
		first      func(*page)
		call, last string
		want       string
	}) {
		p := open(t, screen{})
		p.lookOf(0)
		c.first(p)
		clicking(keyed("pop:step:1"), lookStep, icon(c.last))(p)
		p.fromNow()
		clicking(popupSave)(p)
		p.release(c.call, 1)
		p.forward(time.Second)
		p.popupOpen("after the older answer", false)
		p.savedButton(0, object{"symbol": c.want})
	})
}

func (p *page) heldPicture(name string) {
	p.t.Helper()
	p.picks(name)
	p.next("importPicture", object{"wait": true, "change": object{"path": "media/pictures/" + name}})
	clicking(kindPicture)(p)
}

func TestLastPictureWins(t *testing.T) {
	each(t, map[string]struct {
		then func(*page)
		want object
	}{
		"another picture": {func(p *page) {
			clicking(kindText)(p)
			p.picks("b.png")
			p.next("importPicture", object{"change": object{"path": "media/pictures/b.png"}})
			clicking(kindPicture)(p)
		}, object{"picture": "media/pictures/b.png", "title": ""}},
		"a text in the next step": {func(p *page) {
			clicking(kindText)(p)
			p.write(popupText, "X")
			clicking(looksStep)(p)
		}, object{"picture": "", "title": "LightsX"}},
		"a text after another step": {func(p *page) {
			clicking(looksStep, keyed("pop:step:1"))(p)
			p.write(popupText, "X")
		}, object{"picture": "", "title": "LightsX"}},
		"nothing in the next dialog": {clicking(kindText, kindPicture), object{"picture": "media/pictures/a.png", "title": ""}},
	}, func(t *testing.T, c struct {
		then func(*page)
		want object
	}) {
		p := open(t, screen{})
		clicking(at(0), changeShows)(p)
		p.heldPicture("a.png")
		c.then(p)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves before the older answer", p.saves(), []string{})
		p.release("importPicture", 1)
		p.forward(time.Second)
		p.popupOpen("after the older answer", false)
		p.savedButton(0, c.want)
	})
}

func TestPictureThatFailsAfterAnother(t *testing.T) {
	p := open(t, screen{})
	clicking(at(0), changeShows)(p)
	p.picks("a.png")
	p.next("importPicture", object{"wait": true, "error": "importPicture: this is not a PNG picture"})
	clicking(kindPicture, kindText)(p)
	p.picks("b.png")
	clicking(kindPicture)(p)
	p.fromNow()
	clicking(popupSave)(p)
	p.release("importPicture", 1)
	p.forward(time.Second)
	p.popupOpen("after the older picture failed", false)
	p.savedButton(0, object{"picture": "media/pictures/example.png"})
}

func TestTileAfterTheFileDialog(t *testing.T) {
	each(t, map[string]struct{ place, name, saved string }{
		"a button with a text": {"place:0", "Lights", "Lights"},
		"a new button":         {"place:8", "", ""},
	}, func(t *testing.T, c struct{ place, name, saved string }) {
		p := open(t, screen{})
		clicking(keyed(c.place))(p)
		if c.name != "" {
			clicking(changeShows)(p)
		}
		clicking(kindPicture)(p)
		same(t, "the tiles after Cancel", p.tiles(), "Text now, Plugin, Picture")
		same(t, "the text after Cancel", p.value(popupText), c.name)
		same(t, "the text field shows", p.visible(popupText), true)
		p.focus("after Cancel", "pop:kind:picture")
		p.picks("a.png")
		p.press("Enter", 0)
		p.forward(time.Second)
		same(t, "the tiles after a picture", p.tiles(), "Text, Plugin, Picture now")
		p.focus("after a picture", "pop:picture")
		clicking(choosePicture)(p)
		same(t, "the tiles after Cancel with a picture", p.tiles(), "Text, Plugin, Picture now")
		p.focus("after Cancel with a picture", "pop:picture")
	})
	t.Run("a picture that fails", func(t *testing.T) {
		p := open(t, screen{})
		clicking(at(0), changeShows)(p)
		p.picks("a.png")
		p.next("importPicture", object{"error": "importPicture: this is not a PNG picture"})
		clicking(kindPicture)(p)
		same(t, "the tiles", p.tiles(), "Text now, Plugin, Picture")
		same(t, "the foot", p.footSays(), "Could not use this file. This is not a PNG picture.")
		p.write(popupText, "X")
		p.forward(time.Second)
		same(t, "the foot after typing a text", p.footSays(), "")
		p.fromNow()
		clicking(popupSave)(p)
		p.savedButton(0, object{"title": "LightsX", "picture": ""})
	})
}

func TestLeaveWhileAChoiceIsFetched(t *testing.T) {
	each(t, map[string]func(*page){
		"with Escape": func(p *page) { p.press("Escape", 0) },
		"with Cancel": clicking(popupCancel),
		"by keyboard": func(p *page) { p.press("Tab", withShift); p.focus("before Save", "pop:cancel"); p.press("Enter", 0) },
	}, func(t *testing.T, leave func(*page)) {
		p := open(t, screen{})
		p.lookOf(0)
		p.next("useSymbol", object{"wait": true})
		p.fromNow()
		clicking(icon("play"), popupSave)(p)
		p.forward(time.Minute)
		same(t, "the foot after a minute", p.foot(), "Cancel, Saving blue busy")
		leave(p)
		p.forward(time.Second)
		p.popupOpen("after that", false)
		p.release("useSymbol", 1)
		p.forward(time.Second)
		same(t, "the saves after the late answer", p.saves(), []string{})
		p.lookOf(0)
		same(t, "the icons in a new popup", strings.HasPrefix(p.tilesOf("Icon"), "None now, "), true)
		clicking(icon("chat"), popupSave)(p)
		p.popupOpen("after the next save", false)
		p.savedButton(0, object{"symbol": "media/symbols/chat.png"})
	})
}

func (p *page) slowDoubleClick(selector string) {
	p.t.Helper()
	at := p.middle(selector)
	p.mouse("Moved", at, 0)
	for n := range 2 {
		p.mouse("Pressed", at, n+1)
		p.mouse("Released", at, n+1)
		p.forward(ms(120))
	}
	p.forward(time.Second)
}

func TestDoubleClickInTheMenu(t *testing.T) {
	alongside(t)
	menu := func(t *testing.T, more object) *page {
		return stepsOpen(t, screen{width: 1150, height: 950, setup: withPlugins(thePlugin(), smallPlugin())}, more)
	}
	for _, group := range []string{"Systems", "Emotes", "Flight"} {
		t.Run(group, func(t *testing.T) {
			p := menu(t, nil)
			clicking(addStep)(p)
			p.slowDoubleClick(keyed("pop:group:sc:" + group))
			same(t, "the group is open", strings.HasPrefix(p.heads(), group+" | "), true)
			p.press("Escape", 0)
			p.press("Escape", 0)
			same(t, "the steps", p.stepRows(), []string{"Press keys A |  | remove"})
		})
	}
	t.Run("Record keys", func(t *testing.T) {
		p := menu(t, object{"steps": []object{}})
		p.slowDoubleClick(addable("record"))
		same(t, "the box", p.visible(recordBox), true)
		p.focus("while recording", "pop:record")
		p.chord("KeyB")
		same(t, "the steps", p.order(), "B")
	})
	t.Run("a step", func(t *testing.T) {
		p := menu(t, nil)
		clicking(addStep)(p)
		p.slowDoubleClick(addable("wait"))
		same(t, "the steps", p.stepRows(), []string{"1 Press keys A |  | ", "2 Wait | Time | up, down off, remove | chosen"})
	})
}

func TestDoubleClickThatOpensSomething(t *testing.T) {
	p := open(t, screen{width: 1150, height: 950, setup: gauges()})
	for _, place := range []int{8, 9, 10, 11} {
		p.fromNow()
		p.slowDoubleClick(at(place))
		p.popupOpen(fmt.Sprint("at place ", place), true)
		same(t, "the tiles", p.tiles(), "Text now, Plugin, Picture")
		p.focus("in the popup", "pop:text")
		same(t, "the file dialogs", p.asked("__pickPicture"), []string{})
		clicking(popupCancel)(p)
	}
	p.lookOf(0)
	icons := p.tilesOf("Icon")
	p.fromNow()
	p.slowDoubleClick(moreIcons)
	same(t, "all icons after a double click", p.visible(iconFile), true)
	same(t, "the icons that were fetched", p.asked("useSymbol", "importPicture"), []string{})
	clicking(popupBack)(p)
	same(t, "the icons after going back", p.tilesOf("Icon"), icons)
	p.slowDoubleClick(anyPaint)
	same(t, "the color after a double click", p.value(keyed("pop:code")), "#00AAFF")
	clicking(popupBack, keyed("pop:step:1"))(p)
	p.slowDoubleClick(popupText)
	p.do("Input.insertText", object{"text": "Lamps"})
	p.forward(0)
	same(t, "a word that was picked with a double click", p.value(popupText), "Lamps")
}

func TestTextThatFitsItsFont(t *testing.T) {
	alongside(t)
	const asks = `fitTitle {"title":"Microsoft Flight","titleSize":"","font":""}`
	program := func(p *page) {
		p.next("__pickProgram", object{"change": object{"path": `C:\Games\Microsoft Flight Simulator 2024.exe`}})
		clicking(addable("run"), ofStep("browse", 0))(p)
	}
	t.Run("another font", func(t *testing.T) {
		p := newSteps(t, "")
		p.fromNow()
		program(p)
		same(t, "a text that fits", p.nowTitled(), "Microsoft Flight")
		same(t, "what was asked", p.asked("fitTitle"), []string{`fitTitle {"title":"Program","titleSize":"","font":""}`, asks})
		p.fromNow()
		clicking(addStep, addable("wait"))(p)
		same(t, "what is asked for the same text", p.asked("fitTitle"), []string{})
		p.next("fitTitle", object{"change": object{"title": "Microsoft Fl"}})
		clicking(popupBack)(p)
		p.setFocus(fontList)
		p.press("ArrowDown", 0)
		p.forward(time.Second)
		same(t, "the font", p.value(fontList), "Orbitron")
		same(t, "the text in a wider font", p.nowTitled(), "Microsoft")
		same(t, "what was asked for the font", p.asked("fitTitle"), []string{`fitTitle {"title":"Microsoft Flight","titleSize":"","font":"Orbitron"}`})
		clicking(textSize("small"))(p)
		same(t, "the text in a smaller size", p.nowTitled(), "Microsoft Flight")
	})
	t.Run("a save that waits", func(t *testing.T) {
		p := newSteps(t, "")
		p.next("fitTitle", object{"wait": true, "change": object{"title": "Microsoft Fl"}})
		p.next("fitTitle", object{"wait": true, "change": object{"title": "Microsoft Fl"}})
		program(p)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "the saves before the text is measured", p.saves(), []string{})
		p.release("fitTitle", 2)
		p.forward(time.Second)
		p.popupOpen("after it is measured", false)
		p.savedButton(8, object{"title": "Microsoft"})
	})
	t.Run("a call that fails", func(t *testing.T) {
		p := newSteps(t, "")
		p.next("fitTitle", object{"error": "fitTitle: something broke"})
		clicking(addable("open"))(p)
		same(t, "a text that can't be measured", p.nowTitled(), "Open")
		same(t, "the foot", p.footSays(), "")
	})
	t.Run("keys", func(t *testing.T) {
		p := newSteps(t, "")
		p.next("fitTitle", object{"change": object{"title": "Ctrl+Shift"}})
		clicking(addable("keys"))(p)
		p.chord("ControlLeft", "ShiftLeft", "F9")
		same(t, "keys that don't fit together", p.nowTitled(), "F9")
	})
	t.Run("a text of the user", func(t *testing.T) {
		p := newSteps(t, "Mine")
		p.fromNow()
		clicking(addable("open"))(p)
		same(t, "what is asked for a text of the user", p.asked("fitTitle"), []string{})
	})
}
