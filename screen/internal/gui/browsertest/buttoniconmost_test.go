// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	comparedTests = append(comparedTests,
		TestIconAtItsLargestStaysAtItsLargest, TestIconBelowItsLargestStaysAsItIs, TestIconAtItsLargestWhileTheTextChanges, TestIconAtItsLargestWithAValue, TestIconAddedToATextIsAtItsLargest,
		TestSizeOfAnIconFromBefore, TestIconAtItsLargestAfterCancel, TestPictureKeepsTheSizeOfItsIcon, TestIconsOfSeveralAtTheirLargest, TestIconsOfSeveralAtTheLargestForAll, TestSizesOfSeveralFromBefore,
		TestTextUnderAnIconAtItsLargestIsMeasuredOnce,
	)
}

const theSize = "b.symbolSize"

func onIcon(t *testing.T, c onDevice, more object) *page {
	t.Helper()
	p := open(t, screen{width: 1150, height: 950, setup: withPlugins(thePlugin())})
	p.js(keepWork, nil)
	p.next("deviceProfile", aProfile("v1", aButton(0, "Lights", with(more, "symbol", anIcon))))
	if c.page == "kb7" {
		p.wake()
	} else {
		p.visitTab(c.page, c.tab)
	}
	p.lookOf(0)
	return p
}

func (p *page) presses(key string) {
	p.t.Helper()
	p.setFocus(sizeSlider)
	p.press(key, 0)
}

func TestIconAtItsLargestStaysAtItsLargest(t *testing.T) {
	sizes := map[string][]string{"KB7": {"70", "80", "100", "75", "70"}, "DisplayPad": {"54", "73", "100", "55", "54"}}
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		want := sizes["KB7"]
		if c.page != "kb7" {
			want = sizes["DisplayPad"]
		}
		p := onIcon(t, c, object{})
		p.presses("End")
		for i, turn := range []struct{ when, click string }{
			{"at first", ""}, {"without the text", valueSwitch}, {"without the frame too", frameSwitch}, {"with the text again", valueSwitch}, {"with both again", frameSwitch},
		} {
			if turn.click != "" {
				clicking(turn.click)(p)
			}
			same(t, "the size "+turn.when, p.sizeShown()+" "+p.inWork(theSize), want[i]+"% / Reset size of 30 to "+want[i]+" "+want[i])
		}
		clicking(valueSwitch)(p)
		p.fromNow()
		clicking(popupSave)(p)
		same(t, "what is saved", p.sent("symbolSize", "hideTitle"), "0 "+want[1]+" true")
	})
}

func TestIconBelowItsLargestStaysAsItIs(t *testing.T) {
	each(t, bothDevices, func(t *testing.T, c onDevice) {
		p := onIcon(t, c, object{})
		p.presses("End")
		p.presses("ArrowLeft")
		size := p.inWork(theSize)
		clicking(valueSwitch)(p)
		same(t, "one below the largest, without the text", p.inWork(theSize), size)
		clicking(frameSwitch)(p)
		same(t, "one below the largest, without the frame", p.inWork(theSize), size)
		p.presses("End")
		p.presses("ArrowLeft")
		clicking(valueSwitch)(p)
		same(t, "a size with no room beside a text", p.inWork(theSize), "99")
		clicking(valueSwitch)(p)
		same(t, "that size without the text again", p.inWork(theSize), "99")
	})
}

func TestIconAtItsLargestWhileTheTextChanges(t *testing.T) {
	p := onIcon(t, bothDevices["DisplayPad"], object{"frame": false})
	p.presses("End")
	clicking(keyed("pop:step:1"))(p)
	p.retype(popupText, "")
	same(t, "without a text", p.inWork(theSize), "100")
	p.retype(popupText, "Gear")
	same(t, "with a text", p.inWork(theSize), "55")
	clicking(lookStep)(p)
	p.presses("ArrowLeft")
	clicking(keyed("pop:step:1"))(p)
	p.retype(popupText, "")
	same(t, "below the largest, without a text", p.inWork(theSize), "54")
}

func TestIconAtItsLargestWithAValue(t *testing.T) {
	p := onIcon(t, bothDevices["DisplayPad"], aValue("sc", "speed", "Speed\n{value}"))
	p.presses("End")
	same(t, "a name above a value", p.inWork(theSize), "36")
	p.retype(valueName, "")
	same(t, "a value alone", p.inWork(theSize), "54")
	p.retype(valueName, "Velocity")
	same(t, "with a name again", p.inWork(theSize), "36")
}

func TestTextUnderAnIconAtItsLargestIsMeasuredOnce(t *testing.T) {
	p := onThePad(t, screen{}, nil)
	clicking(at(8), kindPlugin, scGroup("Emotes"), scLine("wave"), popupNext, icon("mic"))(p)
	p.next("fitTitle", object{"change": object{"title": "Wave\nhand"}})
	p.fromNow()
	p.presses("End")
	p.forward(time.Second)
	same(t, "the text on two lines", p.inWork("[b.title, b.symbolSize]"), `["Wave\nhand",36]`)
	if all := p.asked("fitTitle"); len(all) != 1 || !strings.Contains(all[0], `"symbolSize":100`) {
		t.Errorf("asked %q, want once, with the largest icon there is", all)
	}
	p.fromNow()
	clicking(paint("green"))(p)
	same(t, "what is asked after another choice", p.asked("fitTitle"), []string{})
	same(t, "the text after another choice", p.inWork("[b.title, b.symbolSize]"), `["Wave\nhand",36]`)
}

func TestIconAddedToATextIsAtItsLargest(t *testing.T) {
	p := onThePad(t, screen{}, object{"title": "", "symbol": anIcon, "frame": false, "hideTitle": true, "symbolSize": 100})
	p.lookOf(0)
	clicking(icon("none"), keyed("pop:step:1"))(p)
	p.retype(popupText, "Gear")
	clicking(lookStep, valueSwitch, icon("folder"))(p)
	same(t, "an icon beside a text", p.inWork("[b.title, b.hideTitle, b.symbolSize]"), `["Gear",false,55]`)
}

func TestSizeOfAnIconFromBefore(t *testing.T) {
	each(t, map[string]struct {
		more              object
		saved, other, end string
	}{
		"below the largest":      {object{"hideTitle": true, "frame": false, "symbolSize": 55}, "55", "55", "55"},
		"above the largest":      {object{"frame": false, "symbolSize": 90}, "90", "100", "90"},
		"at the largest":         {object{"frame": false, "symbolSize": 55}, "55", "100", "55"},
		"never chosen":           {object{"frame": false}, "null", "null", "null"},
		"smaller than any other": {object{"symbolSize": 12}, "12", "12", "12"},
	}, func(t *testing.T, c struct {
		more              object
		saved, other, end string
	}) {
		p := onIcon(t, bothDevices["DisplayPad"], c.more)
		same(t, "when it opens", p.inWork(theSize), c.saved)
		clicking(paint("green"))(p)
		same(t, "after another choice", p.inWork(theSize), c.saved)
		clicking(valueSwitch)(p)
		same(t, "after Show text", p.inWork(theSize), c.other)
		clicking(valueSwitch)(p)
		same(t, "after Show text again", p.inWork(theSize), c.end)
	})
}

func TestIconAtItsLargestAfterCancel(t *testing.T) {
	p := onIcon(t, bothDevices["DisplayPad"], object{"frame": false, "symbolSize": 55})
	p.fromNow()
	clicking(valueSwitch, valueSwitch, popupCancel)(p)
	p.popupOpen("after Cancel with nothing changed", false)
	same(t, "what is saved", p.savesAsked(), "")
	p.lookOf(0)
	clicking(valueSwitch)(p)
	same(t, "the size", p.inWork(theSize), "100")
	clicking(popupCancel)(p)
	p.lookOf(0)
	same(t, "the size after Cancel", p.inWork("[b.hideTitle, b.symbolSize]"), "[false,55]")
}

func TestPictureKeepsTheSizeOfItsIcon(t *testing.T) {
	p := onIcon(t, bothDevices["DisplayPad"], object{"frame": false, "symbolSize": 55})
	p.picks("sky.png")
	clicking(keyed("pop:step:1"), keyed("pop:kind:picture"))(p)
	p.forward(2 * time.Second)
	same(t, "with a picture", p.inWork("[w.show, b.symbolSize]"), `["picture",55]`)
	clicking(keyed("pop:kind:text"))(p)
	same(t, "with a text again", p.inWork("[w.show, b.symbolSize]"), `["text",55]`)
}

func iconsOfSeveral(first, second any) []object {
	return []object{
		aButton(0, "Gear", object{"symbol": anIcon, "frame": false, "symbolSize": first}),
		aButton(1, "Boost", object{"symbol": anIcon, "symbolSize": second}),
		aButton(2, "", object{"symbol": anIcon, "symbolSize": 73}),
	}
}

func TestIconsOfSeveralAtTheirLargest(t *testing.T) {
	each(t, map[string]struct {
		first, second any
		clicks        []string
		want          string
	}{
		"both at their largest":     {55, 54, []string{valueSwitch}, "0 100; 1 73; 2 73"},
		"with the frame off too":    {55, 54, []string{valueSwitch, frameSwitch, frameSwitch}, "0 100; 1 100; 2 100"},
		"one below its largest":     {40, 54, []string{valueSwitch}, "0 40; 1 73; 2 73"},
		"one that was never chosen": {nil, 54, []string{valueSwitch}, "0 null; 1 73; 2 73"},
	}, func(t *testing.T, c struct {
		first, second any
		clicks        []string
		want          string
	}) {
		p := lookOfSeveral(t, bothDevices["DisplayPad"], iconsOfSeveral(c.first, c.second), 0, 1, 2)
		clicking(c.clicks...)(p)
		clicking(popupSave)(p)
		same(t, "what is saved", p.sent("symbolSize"), c.want)
	})
}

func TestIconsOfSeveralAtTheLargestForAll(t *testing.T) {
	p := lookOfSeveral(t, bothDevices["DisplayPad"], iconsOfSeveral(40, 30), 0, 1)
	p.presses("End")
	same(t, "the largest for all", p.sizeShown(), "Mixed / 54% / Reset size of 30 to 54")
	clicking(valueSwitch)(p)
	same(t, "the sizes after Show text", p.say(".bslide:has("+sizeSlider+")"), "Mixed")
	clicking(popupSave)(p)
	same(t, "what is saved", p.sent("symbolSize"), "0 100; 1 73; 2 73")

	p = lookOfSeveral(t, bothDevices["DisplayPad"], iconsOfSeveral(40, 30), 1, 2)
	p.presses("End")
	clicking(valueSwitch)(p)
	same(t, "beside an icon that has no text", p.sizeShown(), "Mixed / 73% / Reset size of 30 to 73")
	clicking(valueSwitch)(p)
	same(t, "with the text again", p.sizeShown(), "Mixed / 54% / Reset size of 30 to 54")
	p.presses("ArrowLeft")
	clicking(valueSwitch, popupSave)(p)
	same(t, "what is saved below the largest", p.sent("symbolSize"), "0 40; 1 53; 2 53")

	p = lookOfSeveral(t, bothDevices["DisplayPad"], iconsOfSeveral(40, 30), 0, 1)
	clicking(frameSwitch, frameSwitch)(p)
	p.presses("End")
	same(t, "the largest once each has the same room", p.sizeShown(), "Mixed / 55% / Reset size of 30 to 55")
	clicking(valueSwitch)(p)
	same(t, "after Show text", p.sizeShown(), "Mixed / 100% / Reset size of 30 to 100")
	slideTo := func(size string) {
		p.js(`(function (n) { n.value = `+size+`; n.dispatchEvent(new Event("input", { bubbles: true })); }(document.querySelector(`+text(t, sizeSlider)+`))), 0`, nil)
		p.forward(time.Second)
	}
	slideTo("55")
	same(t, "back at the size of before", p.sizeShown(), "Mixed / 55% / Reset size of 30 to 100")
	slideTo("100")
	clicking(popupSave)(p)
	same(t, "what is saved for all", p.sent("symbolSize"), "0 100; 1 100; 2 73")
}

func TestSizesOfSeveralFromBefore(t *testing.T) {
	p := lookOfSeveral(t, bothDevices["DisplayPad"], []object{
		aButton(0, "Gear", object{"symbol": anIcon, "frame": false, "hideTitle": true, "symbolSize": 55}),
		aButton(1, "Boost", object{"symbol": anIcon, "symbolSize": 90}),
	}, 0, 1)
	clicking(paint("green"), popupSave)(p)
	same(t, "what is saved after another choice", p.sent("symbolSize", "color"), `0 55 "#3DDC84"; 1 90 "#3DDC84"`)
}
