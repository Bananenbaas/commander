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
		TestTextAndFrameOffAndOn, TestIconSizeByItself, TestIconSizeOfTheUser, TestColorOfTheText, TestButtonWithNothingLeft, TestTextThatIsOffInStep1, TestLookFitsWithoutScrolling,
		TestPictureHasNoSwitches, TestProblemsOfTheNewLooks, TestLooksOfASavedButtonStay, TestTextIsMeasuredWithoutAFrame, TestDraggingWithoutAFrame, TestLooksByKeyboard, TestLayoutOfTheSwitches,
	)
}

const (
	frameSwitch = `[data-key="pop:frame"]`
	sizeSlider  = `[data-key="pop:icon-size"]`
	resetSize   = `[data-key="pop:icon-size:reset"]`
	anyInk      = `[data-key="pop:text-color:any"]`
	asDrawn     = `[b.frame, b.hideTitle, b.symbolSize, b.titleColor]`
	nothingLeft = "This button would be empty. Turn on the text, or choose an icon."
	textIsOff   = "The text is off. You can turn it on under How this button looks."
)

func ink(id string) string { return keyed("pop:text-color:" + id) }

func (p *page) rowsOfTheLook() string {
	p.t.Helper()
	return strings.Join(p.namesIn(".bpop-body .bfield > .label-caps"), ", ")
}

func (p *page) sizeShown() string {
	p.t.Helper()
	return p.say(".bslide:has("+sizeSlider+")") + " of " + p.attribute(sizeSlider, "min") + " to " + p.attribute(sizeSlider, "max")
}

func newOn(t *testing.T, c onDevice, theme string, words string) *page {
	t.Helper()
	p := open(t, screen{theme: theme, width: 1150, height: 950, setup: withPlugins(thePlugin())})
	p.js(keepWork, nil)
	p.visitTab(c.page, c.tab)
	clicking(at(c.free))(p)
	p.write(popupText, words)
	p.forward(time.Second)
	clicking(popupNext)(p)
	return p
}

func TestTextAndFrameOffAndOn(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := newOn(t, c, "", "Hello")
		same(t, "the switches", []string{p.textSwitch(), p.say(frameSwitch) + ": " + p.attribute(frameSwitch, "aria-checked")}, []string{"Show text: true", "Show frame: true"})
		near(t, "both switches on one line", p.side(frameSwitch).Top, p.side(valueSwitch).Top)
		same(t, "the rows without an icon", p.rowsOfTheLook(), "Icon, Icon color, Text color, Font")
		clicking(icon("mic"))(p)
		same(t, "the rows with an icon", p.rowsOfTheLook(), "Icon, Icon size, Icon color, Text color, Font")
		same(t, "the button at first", p.inWork(asDrawn), `[true,false,null,"#FFFFFF"]`)
		clicking(ink("orange"), textSize("large"))(p)
		p.fromNow()
		clicking(valueSwitch)(p)
		same(t, "the rows without the text", p.rowsOfTheLook(), "Icon, Icon size, Icon color")
		same(t, "the button without the text", p.inWork("[b.title, b.titleSize, b.hideTitle, b.titleColor]"), `["Hello","large",true,"#FF9A3D"]`)
		if got := p.lastDrawn(); !strings.Contains(got, `"hideTitle":true`) || !strings.Contains(got, `"titleColor":"#FF9A3D"`) {
			t.Errorf("the preview is drawn as %s", got)
		}
		clicking(frameSwitch)(p)
		same(t, "the rows without the frame", p.rowsOfTheLook(), "Icon, Icon size, Icon color")
		same(t, "the button without the frame", p.inWork("b.frame"), "false")
		clicking(icon("none"), valueSwitch)(p)
		same(t, "the rows with only the text", p.rowsOfTheLook(), "Icon, Text color, Font")
		same(t, "the text looks as it did", p.inWork("[b.title, b.titleSize, b.titleColor, b.color]"), `["Hello","large","#FF9A3D","#00AAFF"]`)
		clicking(icon("mic"), popupNext, addable("wait"))(p)
		p.fromNow()
		clicking(popupSave)(p)
		p.popupOpen("after Save", false)
		p.savedButton(c.free, object{"title": "Hello", "frame": false, "hideTitle": false, "symbolSize": nil, "titleColor": "#FF9A3D", "symbol": "media/symbols/mic.png"})
	})
}

func TestIconSizeByItself(t *testing.T) {
	sizes := map[string][]string{
		"KB7":        {"60% of 30 to 70", "70% of 30 to 80", "90% of 30 to 100", "70% of 30 to 75"},
		"DisplayPad": {"50% of 30 to 54", "70% of 30 to 73", "90% of 30 to 100", "48% of 30 to 55"},
	}
	for device, want := range byName(sizes) {
		p := newOn(t, bothDevices[device], "", "Hello")
		clicking(icon("mic"))(p)
		for i, c := range []struct{ says, click string }{
			{device + " with a frame and a text", ""}, {device + " with only a frame", valueSwitch}, {device + " with neither", frameSwitch}, {device + " with only a text", valueSwitch},
		} {
			if c.click != "" {
				clicking(c.click)(p)
			}
			same(t, "the size "+c.says, p.sizeShown(), want[i])
			same(t, "Reset size "+c.says, p.visible(resetSize), false)
			same(t, "the button "+c.says, p.inWork("b.symbolSize"), "null")
		}
	}
}

func TestIconSizeOfTheUser(t *testing.T) {
	p := newOn(t, bothDevices["DisplayPad"], "", "Hello")
	clicking(icon("mic"), valueSwitch, frameSwitch)(p)
	p.setFocus(sizeSlider)
	p.press("End", 0)
	same(t, "the largest", p.sizeShown()+p.inWork("b.symbolSize"), "100% / Reset size of 30 to 100100")
	clicking(valueSwitch)(p)
	same(t, "beside a text", p.sizeShown(), "55% / Reset size of 30 to 55")
	same(t, "the size goes along with the largest", p.inWork("b.symbolSize"), "55")
	clicking(valueSwitch)(p)
	same(t, "without the text again", p.sizeShown(), "100% / Reset size of 30 to 100")
	clicking(icon("none"))(p)
	same(t, "without an icon", p.visible(sizeSlider), false)
	clicking(icon("folder"))(p)
	same(t, "with another icon", p.sizeShown(), "100% / Reset size of 30 to 100")
	p.setFocus(sizeSlider)
	p.press("ArrowLeft", 0)
	same(t, "one step less", p.inWork("b.symbolSize"), "99")
	clicking(resetSize)(p)
	p.focus("after Reset size", "pop:icon-size")
	same(t, "after Reset size", p.sizeShown()+" "+p.inWork("b.symbolSize"), "90% of 30 to 100 null")
	p.press("ArrowLeft", 0)
	clicking(popupNext, addable("wait"))(p)
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(8, object{"symbolSize": 89, "frame": false, "hideTitle": true})

	p = onThePad(t, screen{}, object{"symbol": "media/symbols/mic.png", "symbolSize": 12})
	p.lookOf(0)
	same(t, "a smaller size from a file", p.sizeShown(), "12% / Reset size of 12 to 54")
}

func TestColorOfTheText(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		const all = "Blue, Orange, Green, Red, Purple, Yellow, White, Dark, Any color"
		p := newOn(t, c, "", "Hello")
		same(t, "the colors of the text", p.tilesOf("Text color"), strings.Replace(all, "White", "White now", 1))
		var white []string
		p.js(`["pop:text-color:white", "pop:color:white"].map(function (k) { return document.querySelector('[data-key="' + k + '"] .bpaint').style.getPropertyValue("--paint"); })`, &white)
		same(t, "the two whites", white, []string{"#FFFFFF", "#E8EDF7"})
		clicking(ink("green"))(p)
		same(t, "after a color", p.inWork("[b.titleColor, b.color]"), `["#3DDC84","#00AAFF"]`)
		same(t, "the colors of the icon stay", p.tilesOf("Icon color"), strings.Replace(all, "Blue", "Blue now", 1))
		clicking(anyInk)(p)
		same(t, "the code", p.value(keyed("pop:code")), "#3DDC84")
		p.js(`document.querySelector('[data-key="pop:code"]').select()`, nil)
		p.do("Input.insertText", object{"text": "12ab90"})
		p.forward(time.Second)
		clicking(popupBack)(p)
		p.focus("after any color", "pop:text-color:any")
		same(t, "after a color of its own", p.inWork("[b.titleColor, b.color]"), `["#12AB90","#00AAFF"]`)
		same(t, "the tile of a color of its own", p.tilesOf("Text color"), all+" now")
		clicking(ink("white"))(p)
		same(t, "white again", p.inWork("b.titleColor"), `"#FFFFFF"`)
	})
}

func TestButtonWithNothingLeft(t *testing.T) {
	p := newOn(t, bothDevices["DisplayPad"], "", "Hello")
	clicking(valueSwitch)(p)
	same(t, "the foot in step 2", p.footSays(), nothingLeft)
	same(t, "the buttons in step 2", p.foot(), "Cancel, Back, Next blue")
	clicking(popupNext, addable("wait"))(p)
	same(t, "the foot in step 3", p.footSays(), nothingLeft)
	same(t, "the buttons in step 3", p.foot(), "Cancel, Back, Save blue off")
	clicking(popupBack, icon("mic"))(p)
	same(t, "the foot with an icon", p.footSays(), "")
	clicking(icon("none"), valueSwitch, popupNext)(p)
	same(t, "the foot with the text", p.footSays()+p.foot(), "Cancel, Back, Save blue")
	clicking(popupCancel)(p)

	p = onThePad(t, screen{}, nil)
	p.lookOf(0)
	clicking(valueSwitch)(p)
	same(t, "a button from before", p.footSays()+" "+p.foot(), nothingLeft+" Cancel, Save blue off")
	p.fromNow()
	p.press("s", withCtrl)
	p.forward(time.Second)
	same(t, "the calls that save", p.savesAsked(), "")
	p.closeWindow()
	clicking(saveButton)(p)
	same(t, "Save at the question of closing", p.saves(), []string{})
	p.popupOpen("after that Save", true)
	same(t, "the step after that Save", p.steps()[1], "How this button looks now")
}

func TestTextThatIsOffInStep1(t *testing.T) {
	p := newOn(t, bothDevices["DisplayPad"], "", "Hello")
	clicking(icon("folder"), valueSwitch, popupBack)(p)
	same(t, "the text", p.value(popupText), "Hello")
	same(t, "the line under it", p.namesIn(".bshow > .bfield > .note"), []string{textIsOff})
	same(t, "the button", p.inWork("[b.title, b.hideTitle]"), `["Hello",true]`)
	p.retype(popupText, strings.Repeat("Hello ", 8))
	p.forward(time.Second)
	same(t, "a text that is too long but off", p.shownErrors(), []string{})
	clicking(popupNext, valueSwitch, popupBack)(p)
	same(t, "the line with the text on", p.namesIn(".bshow > .bfield > .note"), []string{textTooLong})
}

func TestLookFitsWithoutScrolling(t *testing.T) {
	each(t, map[string]struct {
		c  onDevice
		do func(*page)
	}{
		"a value": {bothDevices["DisplayPad"], func(p *page) {
			clicking(popupBack, kindPlugin)(p)
			p.valueOf("Ship", "ship_lights")
			clicking(popupNext, icon("mic"))(p)
		}},
		"an action on the KB7": {bothDevices["KB7"], func(p *page) {
			clicking(popupBack, kindPlugin, scGroup("Ship"), scLine("ship_lights_toggle"), popupNext)(p)
		}},
	}, func(t *testing.T, c struct {
		c  onDevice
		do func(*page)
	}) {
		p := newOn(t, c.c, "", "Hello")
		c.do(p)
		p.setFocus(sizeSlider)
		p.press("ArrowLeft", 0)
		p.setFocus(stage)
		p.press("ArrowUp", withShift)
		p.forward(time.Second)
		same(t, "the rows", strings.HasSuffix(p.rowsOfTheLook(), "Icon, Icon size, Icon color, Text color, Font"), true)
		same(t, "both reset buttons show", []bool{p.visible(resetSize), p.visible(moveBack)}, []bool{true, true})
		near(t, "Reset position on the line of the switches", p.side(moveBack).Bottom, p.side(valueSwitch).Bottom)
		var more []float64
		p.js(`[document.querySelector(".bpop-body")].map(function (n) { return n.scrollHeight - n.clientHeight; })`, &more)
		if more[0] > 0 {
			t.Errorf("step 2 is %v px too high", more[0])
		}
		clicking(moveBack)(p)
		same(t, "after Reset position", p.visible(moveBack), false)
		p.focus("after Reset position", "pop:stage")
	})
}

func TestPictureHasNoSwitches(t *testing.T) {
	p := onThePad(t, screen{}, aPicture(object{}))
	p.lookOf(0)
	same(t, "the switches", []bool{p.visible(valueSwitch), p.visible(frameSwitch)}, []bool{false, false})
	same(t, "the rows", p.rowsOfTheLook(), "Zoom")
}

func TestProblemsOfTheNewLooks(t *testing.T) {
	p := onThePad(t, screen{}, object{"symbol": "media/symbols/mic.png"})
	clicking(at(0), changeShows)(p)
	p.write(popupText, "X")
	p.next("saveDeviceProfile", object{"file": "save.failed", "change": object{"errors": []object{
		{"page": 1, "position": 0, "field": "symbolSize", "step": -1, "message": "The size is unknown."},
		{"page": 1, "position": 0, "field": "titleColor", "step": -1, "message": "The color is unknown."},
	}}})
	clicking(popupSave)(p)
	same(t, "the step", p.steps()[1], "How this button looks now")
	same(t, "the lines", p.shownErrors(), []string{"The size is unknown.", "The color is unknown."})
	same(t, "the foot", p.footSays(), "")
	p.setFocus(sizeSlider)
	p.press("ArrowLeft", 0)
	clicking(ink("blue"))(p)
	same(t, "the lines after a change", p.shownErrors(), []string{})
}

func TestLooksOfASavedButtonStay(t *testing.T) {
	was := object{"symbol": "media/symbols/mic.png", "frame": false, "hideTitle": true, "symbolSize": 45, "titleColor": "#12AB90"}
	p := onThePad(t, screen{}, was)
	clicking(at(0), changeShows)(p)
	p.write(popupText, "X")
	p.fromNow()
	clicking(popupSave)(p)
	p.savedButton(0, with(was, "title", "LightsX"))
	same(t, "the card", p.lines(firstCard), []string{"Text: None", "Icon: Microphone", "Icon color: Blue"})
	p.lookOf(0)
	same(t, "the switches", []string{p.attribute(valueSwitch, "aria-checked"), p.attribute(frameSwitch, "aria-checked")}, []string{"false", "false"})
	same(t, "the size", p.sizeShown(), "45% / Reset size of 30 to 100")
	clicking(icon("none"), valueSwitch, popupSave)(p)
	same(t, "the card without a frame and an icon", p.lines(firstCard), []string{"Text: LightsX", "Icon: None", plainFont})
}

func TestTextIsMeasuredWithoutAFrame(t *testing.T) {
	p := onThePad(t, screen{setup: withPlugins(thePlugin())}, nil)
	clicking(at(8), kindPlugin, scGroup("Emotes"), scLine("wave"), popupNext)(p)
	p.fromNow()
	clicking(frameSwitch)(p)
	if got := p.asked("fitTitle"); len(got) != 1 || !strings.Contains(got[0], `"frame":false`) || !strings.Contains(got[0], `"symbol":""`) {
		t.Errorf("asked %q, want the text measured without a frame", got)
	}
	clicking(icon("mic"))(p)
	if got := p.asked("fitTitle"); len(got) != 2 || !strings.Contains(got[1], `"symbol":"media/symbols/mic.png"`) {
		t.Errorf("asked %q, want the text measured under an icon", got)
	}
}

func TestDraggingWithoutAFrame(t *testing.T) {
	each(t, map[string]struct {
		more object
		want string
	}{
		"with a frame":                  {object{}, `[0.5,0.5]`},
		"without a frame":               {object{"frame": false, "symbol": "media/symbols/mic.png"}, `[0.5,0.78]`},
		"without a frame and an icon":   {object{"frame": false}, `[0.5,0.5]`},
		"without a frame, moved before": {object{"frame": false, "titleX": 0.3, "titleY": 0.4}, `[0.3,0.4]`},
	}, func(t *testing.T, c struct {
		more object
		want string
	}) {
		p := onThePad(t, screen{}, c.more)
		p.lookOf(0)
		p.setFocus(stage)
		p.press("ArrowUp", 0)
		p.press("ArrowDown", 0)
		same(t, "the text after one step up and down", p.inWork("[b.titleX, b.titleY]"), c.want)
	})
}

func TestLooksByKeyboard(t *testing.T) {
	p := newOn(t, bothDevices["DisplayPad"], "", "Hello")
	clicking(icon("mic"))(p)
	p.setFocus(valueSwitch)
	round := []string{}
	for range 7 {
		p.press("Tab", 0)
		round = append(round, p.seen().Focus)
	}
	same(t, "Tab goes to", round, []string{"pop:frame", "pop:icon:mic", "pop:icon-size", "pop:color:blue", "pop:text-color:white", "pop:size:medium", "pop:font"})
	p.setFocus(frameSwitch)
	p.press(" ", 0)
	p.press("Enter", 0)
	p.press("Enter", 0)
	same(t, "the frame after Space and Enter twice", p.inWork("b.frame"), "false")
	p.popupOpen("after Enter", true)
	p.focus("after Enter", "pop:frame")
}

func TestLayoutOfTheSwitches(t *testing.T) {
	alongside(t)
	cases := map[string]func(*page){
		"everything":     clicking(icon("mic"), ink("orange")),
		"no text":        clicking(icon("mic"), valueSwitch),
		"no frame":       clicking(icon("mic"), frameSwitch, paint("dark"), ink("dark")),
		"only the icon":  clicking(icon("mic"), valueSwitch, frameSwitch),
		"nothing":        clicking(valueSwitch),
		"text is off":    clicking(icon("mic"), valueSwitch, popupBack),
		"any text color": clicking(anyInk),
		"moved": func(p *page) {
			clicking(icon("mic"))(p)
			p.setFocus(sizeSlider)
			p.press("ArrowLeft", 0)
			p.setFocus(stage)
			p.press("ArrowUp", withShift)
			p.setFocus(valueSwitch)
			p.forward(time.Second)
		},
	}
	for name, do := range byName(cases) {
		for device, c := range byName(bothDevices) {
			for _, theme := range themes {
				t.Run(strings.Join([]string{name, device, theme}, " "), func(t *testing.T) {
					t.Parallel()
					p := newOn(t, c, theme, "Hello")
					do(p)
					p.pointAway()
					p.noFaintColors(theme)
					for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
						p.resize(size.width, size.height)
						p.pointAway()
						p.layout(t, fmt.Sprintf("looks %s %s %s %d", name, device, theme, size.width))
						p.onTheScale(size.width)
					}
				})
			}
		}
	}
}
