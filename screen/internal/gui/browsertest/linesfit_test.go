// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"testing"
	"time"
)

func init() { comparedTests = append(comparedTests, TestLayoutOfLinesAndQuestions) }

var linesAndQuestions = map[string]func(*page){
	"displaypad-lock-picture-not-shown": func(p *page) {
		p.next("renderLockPicture", object{"error": "renderLockPicture: the picture can't be read"})
		p.visitTab("displaypad", "displaypad:screen")
		clicking(lockButton("choose"))(p)
		p.next("renderLockPicture", object{"error": "renderLockPicture: the picture can't be read"})
		p.wake()
	},
	"new-restore-refused": func(p *page) {
		p.visitTab("new", "")
		p.next("loadGameProfile", object{"file": "save.failed"})
		clicking(keptGame)(p)
	},
	"duplicate-without-an-answer": func(p *page) {
		p.visitTab(aGame, "")
		p.next("duplicateGameProfile", object{"wait": true})
		p.next("alive", object{"wait": true})
		clicking(duplicate)(p)
		p.forward(26 * time.Second)
	},
	"deleted-by-keyboard": func(p *page) {
		p.visitTab(aGame, "")
		p.byEnter(".gacts .danger", dialogGo)
	},
	"kb7-buttons-label-left-out": func(p *page) {
		p.sendsToThePad(copyButton, 5, object{"change": object{"labelDropped": true}})
	},
	"kb7-buttons-file-outside": func(p *page) {
		p.next("placeButton", object{"change": object{"ok": false, "error": `Could not move the button. Symbol file "../outside.png" is outside the configuration folder.`}})
		p.dragAndDrop(at(0), keyed("profile:0"), still)
	},
	"kb7-buttons-holding-back-on": func(p *page) {
		p.next("deviceProfile", aProfile("h1", aButton(0, "Eject", with(runsAction("eject"), "confirmOff", offFor(0, "eject")))))
		p.wake()
		p.dragAndDrop(at(0), at(5), still)
	},
	"kb7-restore-default-settings": func(p *page) {
		p.visitTab("kb7", "advanced")
		clicking("[aria-describedby=sd-to-hint]")(p)
	},
	"g703-restore-default-settings": func(p *page) {
		p.visitTab("g703", "g703:advanced")
		clicking(keyed("mp:restore"))(p)
	},
	"g703-idle-times": func(p *page) {
		p.visitTab("g703", "g703:lighting")
	},
	"displaypad-explanation-after-a-resize": func(p *page) {
		p.visitTab("displaypad", "displaypad:advanced")
		p.setFocus(serviceHelp)
	},
}

var broughtUp = map[string]string{
	"displaypad-lock-picture-not-shown": lockCard + " .error",
	"g703-idle-times":                   keyed("mp:idle:off"),
	"new-restore-refused":               ".gkept ~ .error:not([hidden])",
	"duplicate-without-an-answer":       ".gacts ~ .error:not([hidden])",
	"kb7-buttons-file-outside":          ".bnote .error:not([hidden])",
	"kb7-buttons-label-left-out":        ".bnote .bsaid",
	"kb7-buttons-holding-back-on":       ".bnote .bsaid",
}

func TestLayoutOfLinesAndQuestions(t *testing.T) {
	alongside(t)
	for name, do := range byName(linesAndQuestions) {
		for _, theme := range themes {
			for _, named := range []bool{false, true} {
				t.Run(fmt.Sprint(name, " ", theme, " named ", named), func(t *testing.T) {
					t.Parallel()
					p := open(t, screen{theme: theme, width: 1150, height: 950, named: named})
					do(p)
					for _, size := range []struct{ width, height int }{{1150, 950}, {900, 600}} {
						p.resize(size.width, size.height)
						p.forward(time.Second)
						if see := broughtUp[name]; see != "" {
							p.middle(see)
						}
						if named {
							p.layout(t, fmt.Sprintf("%s %d %s named", name, size.width, theme))
						} else {
							p.layout(t, fmt.Sprintf("%s %d %s", name, size.width, theme))
						}
					}
				})
			}
		}
	}
}
