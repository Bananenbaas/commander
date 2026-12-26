// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests, TestWholeButton, TestWholeButtonByKeyboard, TestWholeButtonWithAPicture, TestChangeAWholeButton, TestTabAfterTheArrows, TestTextOfAnIconThatGoes)
}

type onDevice struct {
	page, tab string
	free      int
	moves     []string
	place     string
}

var bothDevices = map[string]onDevice{
	"KB7":        {"kb7", "buttons", 8, []string{"ArrowDown", "ArrowDown", "ArrowRight", "ArrowRight"}, "Row 3, column 3: Hello"},
	"DisplayPad": {"displaypad", "displaypad:buttons", 8, []string{"ArrowDown", "ArrowRight", "ArrowRight"}, "Row 2, column 3: Hello"},
}

func (p *page) tabTo(key string) {
	p.t.Helper()
	for range 60 {
		if p.seen().Focus == key {
			return
		}
		p.press("Tab", 0)
	}
	p.t.Fatalf("Tab does not reach %s", key)
}

func (p *page) savedButton(position int, want object) {
	p.t.Helper()
	asked := p.asked("saveDeviceProfile")
	if len(asked) != 1 {
		p.t.Fatalf("the saves are %q, want one", asked)
	}
	for _, one := range p.sentButtons() {
		if one["position"] == any(float64(position)) && one["page"] == any(1.0) {
			for key, v := range want {
				same(p.t, key+" of the button that is saved", text(p.t, one[key]), text(p.t, v))
			}
			return
		}
	}
	p.t.Errorf("no button is saved at place %d: %s", position, asked[0])
}

func (p *page) ended(when string, c onDevice) {
	p.t.Helper()
	p.popupOpen(when, false)
	p.focus(when, "place:8")
	same(p.t, "the chosen button "+when, p.chosen(), c.place)
	p.bar(when, "")
	same(p.t, "the errors "+when, p.seen().Errors, []string{})
}

func TestWholeButton(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := open(t, screen{width: 1150, height: 950, setup: withPlugins(thePlugin(), smallPlugin())})
		p.visitTab(c.page, c.tab)
		p.fromNow()
		clicking(at(c.free))(p)
		p.write(popupText, "Hello")
		clicking(popupNext, icon("mic"), paint("orange"), textSize("large"), popupNext)(p)
		clicking(keyed("pop:group:sc:Flight"), keyed("pop:line:sc:autoland"))(p)
		clicking(addStep, addable("wait"), addStep, addable("keys"))(p)
		p.chord("ControlLeft", "ShiftLeft", "F9")
		same(t, "the steps", p.stepRows(), []string{"1 Plugin action | Action | ", "2 Wait | Time | ", "3 Press keys Ctrl Shift F9 |  | up, down off, remove | chosen"})
		clicking(ofStep("up", 2), atAfter)(p)
		clicking(popupBack)(p)
		same(t, "the icons after going back", strings.HasPrefix(p.tilesOf("Icon"), "None, Microphone now, "), true)
		clicking(popupNext)(p)
		same(t, "the steps after going back and on", p.order(), "CtrlShiftF9")
		same(t, "when it runs after going back and on", p.whenItRuns(), "When you press it, After you hold it now")
		clicking(popupSave)(p)
		p.ended("after Save", c)
		p.savedButton(c.free, object{
			"title": "Hello", "titleX": nil, "titleY": nil, "titleSize": "large", "symbol": "media/symbols/mic.png", "color": "#FF9A3D", "picture": "", "plugin": "", "hold": false, "confirmMs": 1000, "state": "",
			"steps": []object{{"plugin": "sc", "action": "autoland"}, {"keys": []string{"LCtrl", "LShift", "F9"}}, {"waitMs": 100}},
		})
		same(t, "what it shows", p.lines(firstCard), []string{"Text: Hello", "Icon: Microphone", "Icon color: Orange", "Font: Barlow Condensed SemiBold"})
		same(t, "what it does", p.lines(secondCard), []string{"1 Plugin action: Autoland", "2 Press keys: Ctrl Shift F9", "3 Wait: 100 ms", "When to run: After you hold it for 1 s"})
	})
}

func TestWholeButtonByKeyboard(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := open(t, screen{width: 1150, height: 950, setup: withPlugins(thePlugin(), smallPlugin())})
		p.tabTo("nav:" + c.page)
		p.press("Enter", 0)
		p.forward(time.Second)
		p.tabTo("place:0")
		for _, key := range c.moves {
			p.press(key, 0)
		}
		p.press("Enter", 0)
		p.forward(time.Second)
		p.focus("in the popup", "pop:text")
		p.do("Input.insertText", object{"text": "Hello"})
		p.press("Enter", 0)
		p.forward(time.Second)
		p.focus("in step 2", "pop:icon:none")
		p.press("ArrowRight", 0)
		p.press(" ", 0)
		p.forward(time.Second)
		p.press("Tab", 0)
		p.focus("after the icons", "pop:icon-size")
		p.press("Tab", 0)
		p.focus("after the size", "pop:color:blue")
		p.press("ArrowRight", 0)
		p.press("Enter", 0)
		p.press("Tab", 0)
		p.focus("after the colors", "pop:text-color:white")
		p.press("Tab", 0)
		p.focus("after the colors of the text", "pop:size:medium")
		p.press("ArrowRight", 0)
		p.tabTo("pop:stage")
		p.press("ArrowUp", withShift)
		p.tabTo("pop:moveback")
		p.press("Enter", 0)
		p.focus("after Reset position", "pop:stage")
		p.tabTo("pop:next")
		p.press("Enter", 0)
		p.focus("in step 3", "pop:search")
		p.do("Input.insertText", object{"text": "press keys"})
		p.forward(0)
		p.press("Enter", 0)
		p.focus("while recording", "pop:record")
		p.chord("ControlLeft", "ShiftLeft", "F9")
		p.focus("after the keys", "pop:keys:0")
		p.tabTo("pop:add")
		p.press("Enter", 0)
		p.focus("in the menu", "pop:search")
		p.do("Input.insertText", object{"text": "ship lights off"})
		p.forward(0)
		p.press("Enter", 0)
		p.focus("after an action", "pop:action:1")
		p.tabTo("pop:when:press")
		p.press("ArrowRight", 0)
		p.press("Tab", 0)
		p.focus("the time", "pop:hold")
		p.press("ArrowRight", 0)
		p.fromNow()
		p.tabTo("pop:save")
		p.press("Enter", 0)
		p.forward(time.Second)
		p.ended("after Save", c)
		p.savedButton(c.free, object{
			"title": "Hello", "titleX": nil, "titleY": nil, "titleSize": "large", "symbol": "media/symbols/mic.png", "color": "#FF9A3D", "confirmMs": 1100,
			"steps": []object{{"keys": []string{"LCtrl", "LShift", "F9"}}, {"plugin": "sc", "action": "ship_lights_off"}},
		})
	})
}

func TestWholeButtonWithAPicture(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := open(t, screen{width: 1150, height: 950})
		p.visitTab(c.page, c.tab)
		p.fromNow()
		clicking(at(c.free))(p)
		p.picks("example.png")
		clicking(kindPicture)(p)
		same(t, "the foot with a picture", p.foot(), "Cancel, Next blue")
		clicking(popupNext, popupNext)(p)
		p.next("__pickProgram", object{"change": object{"path": `C:\Example\chat.exe`}})
		clicking(addable("run"), ofStep("browse", 0))(p)
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		p.savedButton(c.free, object{"title": "", "picture": "media/pictures/example.png", "symbol": "", "steps": []object{{"run": `C:\Example\chat.exe`, "args": []string{}}}})
		same(t, "what it shows", p.lines(firstCard), []string{"Picture: example"})
		same(t, "what it does", p.lines(secondCard), []string{"Start a program: chat.exe", onPress})
	})
}

func TestChangeAWholeButton(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := open(t, screen{width: 1150, height: 950, setup: withPlugins(thePlugin())})
		p.visitTab(c.page, c.tab)
		clicking(at(0), changeShows, lookStep, moreIcons, fromAll("music"), anyPaint)(p)
		p.retype(keyed("pop:code"), "12ab90")
		p.fromNow()
		clicking(popupSave)(p)
		p.focus("after the first Save", "change:shows")
		p.savedButton(0, object{"symbol": "media/symbols/music.png", "color": "#12AB90"})
		clicking(changeDoes, addStep)(p)
		p.searchFor("eject")
		p.fromNow()
		p.press("Enter", 0)
		clicking(popupSave)(p)
		p.focus("after the second Save", "change:does")
		p.savedButton(0, object{"symbol": "media/symbols/music.png", "color": "#12AB90"})
		same(t, "the last step", p.lines(secondCard)[1], "2 Plugin action: Eject")
	})
}

func TestTabAfterTheArrows(t *testing.T) {
	p := open(t, screen{})
	p.lookOf(0)
	p.press("ArrowRight", 0)
	p.press("ArrowRight", 0)
	p.focus("after two arrows", "pop:icon:folder")
	p.press("Tab", 0)
	p.focus("Tab goes on from there", "pop:color:blue")
	p.press("ArrowDown", 0)
	p.press("Tab", withShift)
	p.focus("Shift+Tab goes back to the chosen icon", "pop:icon:none")
	p.press("Tab", 0)
	p.focus("the chosen color is the stop again", "pop:color:blue")
	p.press("ArrowRight", 0)
	p.resize(1150, 950)
	p.press("Tab", 0)
	p.focus("Tab goes on after the popup was drawn again", "pop:text-color:white")
}

func TestTextOfAnIconThatGoes(t *testing.T) {
	p := open(t, screen{})
	p.js(keepWork, nil)
	p.visitTab("displaypad", "displaypad:buttons")
	clicking(at(8))(p)
	p.write(popupText, "Hello")
	clicking(popupNext)(p)
	p.setFocus(stage)
	p.press("ArrowUp", withShift)
	clicking(icon("mic"), moveBack)(p)
	same(t, "the text under the icon", p.inWork("[w.titleX, w.titleY]"), "[null,null]")
	clicking(icon("none"))(p)
	same(t, "the text without the icon", p.inWork("[w.titleX, w.titleY]"), "[0.5,0.5]")
}
