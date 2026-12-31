// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestHowToFreeAHeldDevice", "TestTheMissingFile", "TestTheMissingFileOnEveryDevice", "TestTheMissingFileByKeyboard", "TestTheFocusWhenTheFileIsThereBeforeTheAnswer", "TestTheMissingFileThatComesBack", "TestOnlyTheMousesOwnNoticesInterrupt", "TestTheMotherboardsNoticeFollowsItsEntry", "TestLayoutOfTheDeviceNotices")
}

const (
	fileName   = "commander-devices-0.5.0.exe"
	fetches    = "fetchFile"
	fileBusy   = "Downloading the missing file (" + fileName + ")."
	fileFailed = "Could not download the missing file (" + fileName + ")."
	noNetwork  = "Check your internet connection and try again."
	theNotice  = "#main .mpproblem"
	theHelp    = theNotice + " .bhelp > button"
	theFetch   = theNotice + ` button[aria-label="Download the file"]`
)

func fileMissing(name string) string {
	return "Commander can't use " + name + ". / Download the missing file (" + fileName + ") to use it."
}

func withoutTheFile(changes object) object {
	out := object{"connected": false, "failed": true, "missing": fileName}
	for key, v := range changes {
		out[key] = v
	}
	return out
}

func heldBySynapse(name string) object {
	return object{"connected": false, "held": true, "heldLines": []string{"Razer Synapse is controlling " + name + ".", "Close Razer Synapse to use " + name + " in Commander."},
		"heldHelp": object{"name": "About Razer Synapse", "text": "Razer Synapse keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit."}}
}

func heldByWindows(name string) object {
	return object{"connected": false, "held": true, "heldLines": []string{"Windows Dynamic Lighting is controlling " + name + ".", "Turn off Dynamic Lighting in Windows Settings to use " + name + " in Commander."},
		"heldHelp": object{"name": "About Dynamic Lighting", "text": `In Windows Settings, open Personalization, then Dynamic Lighting, and turn off "Use Dynamic Lighting on my devices".`}}
}

func (p *page) explained(selector string) string {
	p.t.Helper()
	return p.attribute(selector, "aria-label") + ": " + p.described(selector)
}

func TestHowToFreeAHeldDevice(t *testing.T) {
	each(t, map[string]struct {
		device          object
		says, explained string
	}{
		"by the maker's program": {aMouse(heldBySynapse("the Basilisk V3")), "Razer Synapse is controlling the Basilisk V3. / Close Razer Synapse to use the Basilisk V3 in Commander.",
			"About Razer Synapse: Razer Synapse keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit."},
		"by Windows": {aKeyboard(heldByWindows("the BlackWidow V4")), "Windows Dynamic Lighting is controlling the BlackWidow V4. / Turn off Dynamic Lighting in Windows Settings to use the BlackWidow V4 in Commander.",
			`About Dynamic Lighting: In Windows Settings, open Personalization, then Dynamic Lighting, and turn off "Use Dynamic Lighting on my devices".`},
	}, func(t *testing.T, c struct {
		device          object
		says, explained string
	}) {
		p := devicePage(t, screen{width: 1180, height: 940}, c.device)
		id := c.device["id"].(string)
		forms := p.noticeForms()
		if len(forms) != 1 || forms[0].Says != c.says+" / ?" || forms[0].Sign != "triangle" || forms[0].Lines != 2 || forms[0].Place != "under the tabs" {
			t.Fatalf("the notices are %+v", forms)
		}
		same(t, "the sidebar", p.seen().Marks[id], "alert: "+c.says)
		same(t, "the explanation", p.explained(theHelp), c.explained)
		same(t, "the question marks", p.checkQuestionMarks(t, t.Name()), 1)
		p.isLocked("the controls", true)
		p.sameAsTheServiceNotice(theHelp)
		p.setFocus(theHelp)
		p.changeState(`s.devices[0].battery = "7%", s.version = "v9"`)
		same(t, "the explanation after another state", p.say(".btip"), p.described(theHelp))
		p.changeState(`Object.assign(s.devices.find(d => d.id === "` + id + `"), { connected: true, held: false })`)
		same(t, "the notices once it's free", p.seen().Notices, []string{})
		same(t, "the explanation once it's free", p.say(".btip"), "")
		p.focus("once it's free", "tab:"+id+":lighting")
	})
}

func (p *page) sameAsTheServiceNotice(last string) {
	p.t.Helper()
	const place = `(function (n) {
		var card = n.closest(".mpservice").getBoundingClientRect(), r = n.getBoundingClientRect(), is = getComputedStyle(n);
		return [r.width, r.height, card.right - r.right, r.top - card.top, is.borderTopWidth, is.borderTopLeftRadius, is.fontSize].join(" ");
	}(document.querySelector(%s)))`
	var got, want string
	p.js(fmt.Sprintf(place, text(p.t, last)), &got)
	q := open(p.t, screen{width: 1180, height: 940})
	q.visitTab("displaypad", "displaypad:buttons")
	q.js(fmt.Sprintf(place, text(p.t, `[data-key="displaypad:service:off"]`)), &want)
	same(p.t, "the last button of the notice", got, want)
}

func TestTheMissingFile(t *testing.T) {
	const about = "About this file: Commander needs this file for some devices, such as those from Razer. The download button gets it from Commander's page on GitHub. If the file goes missing again, your antivirus program may have removed it."
	p := devicePage(t, screen{width: 1180, height: 940}, aMouse(withoutTheFile(nil)))
	says := func(when, want string, isBusy, isError bool) {
		t.Helper()
		forms := p.noticeForms()
		if len(forms) != 1 || forms[0].Says != want+" / ?" || forms[0].Sign != "triangle" || forms[0].Lines != strings.Count(want, " / ")+1 {
			t.Errorf("the notices %s are %+v", when, forms)
		}
		same(t, "the button is off "+when, p.attribute(theFetch, "aria-disabled")+p.attribute(theFetch, "aria-busy"), map[bool]string{true: "truetrue"}[isBusy])
		p.pluginFact("the color "+when, fmt.Sprintf(`document.querySelector("%s > .pline.error") !== null === %v`, theNotice, isError))
		same(t, "the live region "+when, p.attribute(theNotice+" > .pline", "role"), "status")
	}
	says("at first", fileMissing("the Basilisk V3"), false, false)
	same(t, "the sidebar", p.seen().Marks[basilisk], "alert: Basilisk V3 error / One of Commander's files is missing.")
	same(t, "the explanation", p.explained(theHelp), about)
	same(t, "the question marks", p.checkQuestionMarks(t, t.Name()), 1)
	same(t, "the button on hover", p.attribute(theFetch, "title"), "Download the file")
	p.sameAsTheServiceNotice(theFetch)
	p.isLocked("the controls", false)
	same(t, "nothing is asked by itself", p.asked(fetches), []string{})

	p.next(fetches, object{"wait": true})
	clicking(theFetch, theFetch)(p)
	says("while it downloads", fileBusy, true, false)
	same(t, "the calls", p.asked(fetches), []string{fetches})
	p.changeState(`s.version = "v9"`)
	says("after another state", fileBusy, true, false)
	p.visitTab("settings", "")
	p.visitTab(basilisk, "")
	says("after another page", fileBusy, true, false)
	p.release(fetches, 1)
	says("right after the answer", fileBusy, true, false)
	p.forward(time.Second)
	same(t, "the notices in the end", p.seen().Notices, []string{})
	same(t, "the sidebar in the end", p.seen().Marks[basilisk], "ok")

	for what, c := range byName(map[string]struct{ answer, want string }{
		"without internet": {"fetchFile: Check your internet connection and try again.", fileFailed + " / " + noNetwork},
		"another cause":    {"fetchFile: The reason is in the log.", fileFailed + " / The reason is in the log."},
	}) {
		p = devicePage(t, screen{}, aMouse(withoutTheFile(nil)))
		p.next(fetches, object{"error": c.answer})
		clicking(theFetch)(p)
		says(what, c.want, false, true)
		p.next(fetches, object{"wait": true})
		clicking(theFetch)(p)
		says("again, "+what, fileBusy, true, false)
		p.release(fetches, 1)
		p.forward(time.Second)
		same(t, "the notices in the end, "+what, p.seen().Notices, []string{})
	}

	p = devicePage(t, screen{}, aMouse(withoutTheFile(nil)))
	p.nudge(ofMouse("brightness"))
	p.forward(time.Second)
	p.next(unitLighting, object{"change": object{"sent": false, "connected": false}})
	clicking(saveButton)(p)
	same(t, "the note of a save", p.say(deviceNote), "Saved.")
}

func TestTheMissingFileOnEveryDevice(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(withoutTheFile(object{"name": "My mouse"})), aKeyboard(withoutTheFile(nil)), aReader(withoutTheFile(object{"battery": "", "firmware": "", "reportRate": 0})))
	same(t, "a name of the user", p.say(theNotice+" > .pline"), fileMissing("My mouse"))
	p.next(fetches, object{"wait": true})
	clicking(theFetch)(p)
	p.visitTab(blackwidow, "")
	same(t, "another device", p.say(theNotice+" > .pline"), fileBusy)
	p.visitTab(viper, "")
	same(t, "one that only reads", p.say("#main .dpage"), fileBusy+" / ?")
	p.release(fetches, 1)
	p.forward(time.Second)
	same(t, "one that only reads, once it's there", p.seen().Marks[viper], "ok")
}

func TestTheMissingFileByKeyboard(t *testing.T) {
	for id, device := range byName(map[string]object{basilisk: aMouse(withoutTheFile(nil)), viper: aReader(withoutTheFile(nil))}) {
		p := devicePage(t, screen{}, device)
		p.setFocus(theHelp)
		p.press("Tab", 0)
		same(t, "after the question mark", p.attribute(":focus", "aria-label"), "Download the file")
		p.next(fetches, object{"error": "fetchFile: Check your internet connection and try again."})
		p.press("Enter", 0)
		p.forward(time.Second)
		same(t, "after a failure", p.say(":focus")+p.attribute(":focus", "aria-label"), "Download the file")
		p.next(fetches, object{"wait": true})
		p.press("Enter", 0)
		p.press("Enter", 0)
		p.forward(time.Second)
		same(t, "while it downloads", p.attribute(":focus", "aria-label"), "Download the file")
		p.release(fetches, 1)
		p.forward(time.Second)
		p.focus("once it's there, "+id, map[string]string{basilisk: "tab:" + basilisk + ":lighting", viper: "nav:" + viper}[id])
	}
}

func TestTheFocusWhenTheFileIsThereBeforeTheAnswer(t *testing.T) {
	want := map[string]string{basilisk: "tab:" + basilisk + ":lighting", viper: "nav:" + viper}
	for id, device := range byName(map[string]object{basilisk: aMouse(withoutTheFile(nil)), viper: aReader(withoutTheFile(nil))}) {
		p := devicePage(t, screen{}, device)
		p.setFocus(theFetch)
		p.next(fetches, object{"wait": true})
		p.press("Enter", 0)
		p.changeState(`Object.assign(s.devices.find(d => d.id === "` + id + `"), { missing: "", failed: false, connected: true })`)
		p.focus("before the answer, "+id, want[id])
		p.release(fetches, 1)
		p.forward(time.Second)
		p.focus("after the answer, "+id, want[id])
		same(t, "the sidebar in the end, "+id, p.seen().Marks[id], "ok")
	}
}

func TestTheMissingFileThatComesBack(t *testing.T) {
	p := devicePage(t, screen{}, aMouse(withoutTheFile(nil)))
	p.next(fetches, object{"error": "fetchFile: The reason is in the log."})
	clicking(theFetch)(p)
	p.changeState(`(function (d) { d.missing = ""; d.failed = false; d.connected = true; }(s.devices.find(d => d.id === "` + basilisk + `")))`)
	same(t, "the notices when the file is back", p.seen().Notices, []string{})
	p.changeState(`(function (d) { d.missing = "` + fileName + `"; d.failed = true; d.connected = false; }(s.devices.find(d => d.id === "` + basilisk + `")))`)
	same(t, "the notice when it's gone again", p.say(theNotice+" > .pline"), fileMissing("the Basilisk V3"))
}

func TestOnlyTheMousesOwnNoticesInterrupt(t *testing.T) {
	p := open(t, screen{})
	p.next("mouse", object{"change": object{"inCharge": "ghub", "profile": nil}})
	p.visitTab("g703", "")
	same(t, "the role of the notice about G HUB", p.attribute(theNotice, "role"), "alert")
	p.next("mouse", object{"change": object{"found": false, "profile": nil}})
	p.changeState(`Object.assign(s.devices.find(d => d.id === "g703"), { connected: false, unanswered: true })`)
	same(t, "the notice of a mouse that doesn't answer", p.say(theNotice+" > .pline"), "The G703 isn't responding.")
	same(t, "its role", p.attribute(theNotice, "role"), "")
	p.next("mouse", object{"change": object{"inCharge": "ghub", "profile": nil}})
	p.changeState(`Object.assign(s.devices.find(d => d.id === "g703"), { connected: true, unanswered: false })`)
	same(t, "the role once G HUB has it again", p.attribute(theNotice, "role"), "alert")
}

func TestTheMotherboardsNoticeFollowsItsEntry(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("motherboard", "")
	for _, c := range []struct{ change, want string }{
		{`{ connected: false }`, "X570 AORUS MASTER not connected."},
		{`{ connected: false, unanswered: true }`, "The X570 AORUS MASTER isn't responding."},
		{`{ connected: false, failed: true }`, "Commander can't use the X570 AORUS MASTER. / The reason is in the log."},
	} {
		p.changeState(`s.motherboard.connected = false; Object.assign(s.devices.find(d => d.id === "motherboard"), ` + c.change + `)`)
		same(t, "the notices with "+c.change, p.seen().Notices, []string{c.want})
	}
}

func TestLayoutOfTheDeviceNotices(t *testing.T) {
	long := strings.Repeat("W", 32)
	devices := map[string]object{
		"held":               aMouse(heldBySynapse("the Basilisk V3")),
		"held, long":         aMouse(heldBySynapse(long)),
		"held by Windows":    aKeyboard(heldByWindows("the BlackWidow V4")),
		"by Windows, long":   aKeyboard(heldByWindows(long)),
		"missing":            aMouse(withoutTheFile(nil)),
		"missing, long":      aKeyboard(withoutTheFile(object{"name": long})),
		"only reads":         aReader(nil),
		"only reads, long":   aReader(object{"name": long, "product": strings.Repeat("Ultralight ", 5) + "Wireless ", "firmware": strings.Repeat("1.04-", 12)}),
		"only reads, a file": aReader(withoutTheFile(object{"name": long})),
	}
	type one struct {
		device object
		theme  string
	}
	cases := map[string]one{}
	for what, device := range devices {
		for _, theme := range themes {
			cases[what+" "+theme] = one{device, theme}
		}
	}
	each(t, cases, func(t *testing.T, c one) {
		p := devicePage(t, screen{theme: c.theme}, c.device)
		look := func(at string) {
			t.Helper()
			for _, width := range []int{760, 1180} {
				p.resize(width, 940)
				p.pointAway()
				p.forward(time.Second)
				p.layout(t, fmt.Sprintf("%s %s %d", t.Name(), at, width))
				p.noticeContrast(c.theme)
				if width == 1180 && !strings.Contains(t.Name(), "long") && !strings.Contains(t.Name(), "a_file") {
					p.pluginFact("one line per sentence", `Array.from(document.querySelectorAll("#main .mpservicesent")).every(n => n.getClientRects().length === 1 && n.getBoundingClientRect().height < 30)`)
				}
				p.hover("#main .mpservice .bhelp > button")
				p.layout(t, fmt.Sprintf("%s %s %d explained", t.Name(), at, width))
			}
		}
		look("at first")
		if c.device["missing"] == nil {
			return
		}
		p.next(fetches, object{"wait": true})
		clicking(theFetch)(p)
		look("busy")
	})
	for _, theme := range themes {
		p := devicePage(t, screen{theme: theme}, aMouse(withoutTheFile(object{"name": long})))
		p.next(fetches, object{"error": "fetchFile: Check your internet connection and try again."})
		clicking(theFetch)(p)
		for _, width := range []int{760, 1180} {
			p.resize(width, 940)
			p.layout(t, fmt.Sprintf("a failed download %s %d", theme, width))
			p.noticeContrast(theme)
		}
	}
}

func (p *page) noticeContrast(theme string) {
	p.t.Helper()
	var faults []string
	p.js(`testLayout.contrast().faults.filter(f => !/^sign of (mpic|nav-mark|problem-)/.test(f) && !/^sign of svg/.test(f))`, &faults)
	for _, f := range faults {
		p.t.Errorf("%s: %s", theme, f)
	}
	var low []string
	p.js(`(function () {
		var pen = document.createElement("canvas").getContext("2d"), out = [];
		function color(value) { pen.fillStyle = value; pen.fillRect(0, 0, 1, 1); return Array.from(pen.getImageData(0, 0, 1, 1).data).slice(0, 3); }
		function light(rgb) { return rgb.reduce(function (sum, v, i) { v /= 255; return sum + [0.2126, 0.7152, 0.0722][i] * (v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)); }, 0); }
		document.querySelectorAll("#main .mpservice").forEach(function (card) {
			var back = light(color(getComputedStyle(card).backgroundColor));
			function check(n, value, least) {
				var front = light(color(value)), is = (Math.max(front, back) + 0.05) / (Math.min(front, back) + 0.05);
				if (is < least) { out.push(n.outerHTML.slice(0, 60) + " " + value + ": " + is); }
			}
			card.querySelectorAll(".pline").forEach(n => check(n, getComputedStyle(n).color, 4.5));
			card.querySelectorAll(".nav-mark").forEach(n => check(n, getComputedStyle(n).color, 3));
			card.querySelectorAll("button:not([aria-disabled=true])").forEach(function (n) { check(n, getComputedStyle(n).borderTopColor, 3); check(n, getComputedStyle(n).color, 4.5); });
		});
		return out;
	}())`, &low)
	for _, f := range low {
		p.t.Errorf("%s: %s", theme, f)
	}
}
