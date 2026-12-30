// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	pluginQuestion = "Turn on the plugin \"%\"? / Commander will run this program with the same access to this PC that you have. Only turn on plugins you trust. / Turn on / Cancel"
	offQuestion    = "Turn off the KB7 in Commander? / Commander stops using it, and the KB7 goes back to the lighting stored on it. / Turn off / Cancel"
)

func asksFor(plugin string) string { return strings.Replace(pluginQuestion, "%", plugin, 1) }

func (p *page) state(selector string) string {
	p.t.Helper()
	var out string
	p.js(`(function (n) {
		return ["aria-checked", "aria-pressed"].map(function (a) { return n.getAttribute(a); }).filter(Boolean)[0] || String(n.type === "checkbox" ? n.checked : n.value);
	}(document.querySelector(`+text(p.t, selector)+`)))`, &out)
	return out
}

func TestEverySettingThatFails(t *testing.T) {
	const notSaved = "Could not save. The drive is full."
	each(t, map[string]struct{ tab, key, call, says string }{
		"Start with Windows": {"general", "startWithWindows", "saveSettings", notSaved},
		"updates":            {"general", "checkUpdates", "saveSettings", notSaved},
		"plugin updates":     {"general", "autoPlugins", "saveSettings", notSaved},
		"theme":              {"general", "theme:light", "saveSettings", notSaved},
		"battery":            {"general", "batteryTray:off", "saveSettings", notSaved},
		"battery icon":       {"general", "batteryOwnIcon:own", "saveSettings", notSaved},
		"device":             {"devices", "device:g703", "setDevice", notSaved},
		"devices away":       {"devices", "showDisconnected", "saveSettings", notSaved},
		"profile to follow":  {"games", "follow:none", "saveSettings", notSaved},
		"plugin":             {"plugins", "plugin:gauges", "setPlugin", "Could not turn off the plugin. The drive is full."},
		"plugin that is off": {"plugins", "plugin:clock", "setPlugin", "Could not turn on the plugin. The drive is full."},
		"log detail":         {"files", "logDetail:detailed", "saveSettings", notSaved},
		"log without limit":  {"files", "logNoLimit", "saveSettings", notSaved},
		"open the folder":    {"files", "openFolder", "openFolder", "Could not open the folder. The drive is full."},
		"open the log":       {"files", "openLog", "openLog", "Could not open the log. The drive is full."},
	}, func(t *testing.T, c struct{ tab, key, call, says string }) {
		p := open(t, screen{})
		p.visitTab("settings", "Settings:"+c.tab)
		before := p.state(keyed(c.key))
		p.next(c.call, object{"error": c.call + ": the drive is full"})
		p.next(c.call, object{"wait": true})
		p.click(keyed(c.key))
		p.forward(time.Second)
		got := p.seen()
		same(t, "the errors", got.Errors, []string{c.says})
		same(t, "the marks on the tabs", got.Problems, []string{"Settings:" + c.tab + ": " + c.says})
		same(t, "the control", p.state(keyed(c.key)), before)
		same(t, "the focus", got.Focus, c.key)
		other := "Settings:general"
		if c.tab == "general" {
			other = "Settings:files"
		}
		p.click(keyed("tab:" + other))
		p.forward(time.Second)
		same(t, "the marks seen from another tab", p.seen().Problems, []string{"Settings:" + c.tab + ": " + c.says})
		p.click(keyed("tab:Settings:" + c.tab))
		p.forward(time.Second)
		p.click(keyed(c.key))
		p.forward(time.Second)
		same(t, "the marks during the next try", p.seen().Problems, []string{})
	})
}

func TestLogSizeChangedQuickly(t *testing.T) {
	const slider = `[data-key="logLimit"]`
	p := open(t, screen{})
	p.visitTab("settings", "Settings:files")
	p.next("saveSettings", object{"wait": true})
	p.fromNow()
	p.setFocus(slider)
	for range 3 {
		p.press("ArrowRight", 0)
	}
	p.forward(time.Second)
	same(t, "the saves during the first", p.asked("saveSettings"), []string{`saveSettings {"logLimitMB":5}`})
	same(t, "the slider during the first", p.state(slider), "7")
	p.focus("during the first", "logLimit")
	p.release("saveSettings", 1)
	p.forward(time.Second)
	same(t, "the saves", p.asked("saveSettings"), []string{`saveSettings {"logLimitMB":5}`, `saveSettings {"logLimitMB":7}`})
	same(t, "the slider", p.state(slider), "7")
	p.focus("in the end", "logLimit")
}

func TestLogSizeNotSaved(t *testing.T) {
	const slider = `[data-key="logLimit"]`
	p := open(t, screen{})
	p.visitTab("settings", "Settings:files")
	p.next("saveSettings", object{"error": "saveSettings: the drive is full"})
	p.setFocus(slider)
	p.press("End", 0)
	p.forward(time.Second)
	got := p.seen()
	same(t, "the errors", got.Errors, []string{"Could not save. The drive is full."})
	same(t, "the marks on the tabs", got.Problems, []string{"Settings:files: Could not save. The drive is full."})
	same(t, "the slider", p.state(slider), "4")
}

var folderReasons = map[string]string{
	"denied":        "Windows doesn't let Commander write to this folder.",
	"gone":          "This folder doesn't exist anymore.",
	"full":          "The drive is full.",
	"exists":        "This folder already has a file with one of Commander's file names.",
	"inside":        "This folder is inside Commander's current configuration folder.",
	"same":          "This is already Commander's configuration folder.",
	"inUse":         "Another program has one of Commander's files open.",
	"restart":       "Windows didn't let Commander start again.",
	"notStopped":    "Commander couldn't stop using one of your devices.",
	"no such thing": "Something unexpected happened. Commander's log has the details.",
}

func TestEveryFolderReason(t *testing.T) {
	each(t, map[string]struct{ control, call, lead string }{
		"configuration folder": {"changeFolder", "changeFolder", "Could not copy Commander's settings to this folder."},
		"log":                  {"changeLog", "changeLogFolder", "Could not use this folder for the log."},
	}, func(t *testing.T, c struct{ control, call, lead string }) {
		p := open(t, screen{})
		p.visitTab("settings", "Settings:files")
		for _, code := range slices.Sorted(maps.Keys(folderReasons)) {
			lead, reason := c.lead, folderReasons[code]
			if code == "restart" || code == "notStopped" {
				lead = "Could not restart Commander."
			}
			p.next(c.call, object{"error": c.call + ": " + code})
			p.fromNow()
			picking(c.control, nil)(p)
			if c.control == "changeFolder" {
				p.click(dialogGo)
				p.busy("during the change", "changeFolder")
				p.forward(time.Second)
			}
			same(t, "the calls for "+code, p.asked(c.call), []string{c.call + ` {"dir":"D:\\Other"}`})
			p.dialog("for "+code, lead+" / "+reason+" / Commander keeps using the old folder. / Try again / Close")
			p.click(dialogCancel)
			p.dialog("after Close", "")
			p.focus("after Close", c.control)
		}
	})
}

func TestFolderTriedAgain(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:files")
	p.next("__pickFolder", object{"change": object{"path": `c:\example\commander\`}})
	p.fromNow()
	p.click(keyed("changeFolder"))
	p.forward(time.Second)
	p.dialog("for the folder in use", "Could not copy Commander's settings to this folder. / This is already Commander's configuration folder. / Commander keeps using the old folder. / Try again / Close")
	p.next("__pickFolder", object{"change": object{"path": ""}})
	p.click(dialogGo)
	p.forward(time.Second)
	p.dialog("after a choice that was canceled", "")
	same(t, "the calls", p.asked("__pickFolder", "folderInfo", "changeFolder"), []string{"__pickFolder", "__pickFolder"})
}

func TestTwoPluginQuestions(t *testing.T) {
	p := open(t, screen{setup: changes(t, "two plugins to ask about")})
	p.visitTab("settings", "Settings:plugins")
	p.next("setPlugin", object{"wait": true})
	p.next("setPlugin", object{"wait": true})
	p.fromNow()
	p.click(keyed("plugin:clock"))
	p.click(keyed("plugin:weather"))
	p.release("setPlugin", 2)
	p.dialog("at first", asksFor("Clock"))
	p.click(dialogGo)
	p.forward(time.Second)
	p.dialog("after the first answer", asksFor("Weather"))
	p.focus("after the first answer", "button Cancel")
	p.press("Escape", 0)
	p.forward(time.Second)
	p.dialog("after the second answer", "")
	p.focus("after the second answer", "plugin:weather")
	same(t, "the calls", p.asked("setPlugin"), []string{
		`setPlugin {"id":"clock","on":true,"files":""}`,
		`setPlugin {"id":"weather","on":true,"files":""}`,
		`setPlugin {"id":"clock","on":true,"files":"sha256-v1:00"}`,
	})
	same(t, "the switches", p.state(keyed("plugin:clock"))+" "+p.state(keyed("plugin:weather")), "true false")
}

func TestPluginQuestionAfterSettingsWasLeft(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:plugins")
	p.next("setPlugin", object{"wait": true})
	p.click(keyed("plugin:clock"))
	p.visitTab("updates", "")
	p.release("setPlugin", 1)
	p.forward(time.Second)
	p.dialog("on another page", "")
	p.visitTab("settings", "")
	p.dialog("back in Settings", "")
	same(t, "the switch", p.state(keyed("plugin:clock")), "false")
}

func TestPluginQuestionDuringWork(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:plugins")
	p.click(keyed("plugin:clock"))
	p.forward(time.Second)
	p.focus("in the question", "button Cancel")
	p.become("applying")
	p.forward(time.Second)
	p.focus("during the work", "work")
	if got := p.seen().Dialogs; len(got) != 2 {
		t.Errorf("the dialogs during the work are %q", got)
	}
	p.become(calm)
	p.forward(time.Second)
	p.dialog("after the work", asksFor("Clock"))
	p.focus("after the work", "button Cancel")
	p.press("Enter", 0)
	p.forward(time.Second)
	p.dialog("after Cancel", "")
	p.focus("after Cancel", "plugin:clock")
}

func TestKB7QuestionFollowsTheState(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:devices")
	p.click(keyed("device:kb7"))
	p.forward(time.Second)
	p.dialog("at first", offQuestion)
	p.become("away")
	p.dialog("with the KB7 away", offQuestion)
	p.focus("with the KB7 away", "button Cancel")
	p.become("without KB7")
	p.dialog("once the KB7 is switched off elsewhere", "")
	p.focus("once the KB7 is switched off elsewhere", "device:kb7")
	same(t, "the calls", p.asked("setDevice"), []string{})
}

func TestKB7SwitchedOff(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:devices")
	p.click(keyed("device:kb7"))
	p.forward(time.Second)
	p.click(dialogCancel)
	p.dialog("after Cancel", "")
	p.focus("after Cancel", "device:kb7")
	p.click(keyed("device:kb7"))
	p.forward(time.Second)
	p.fromNow()
	p.click(dialogGo)
	p.forward(time.Second)
	got := p.seen()
	same(t, "the calls", p.asked("setDevice", "settings"), []string{`setDevice {"id":"kb7","on":false}`, "settings"})
	same(t, "the switch", p.state(keyed("device:kb7")), "false")
	same(t, "the page", got.Page+" "+got.Tab, "settings Settings:devices")
	same(t, "the marks", got.Marks, map[string]string{"g703": "ok", "displaypad": "ok", "motherboard": "ok"})
	p.click(keyed("device:kb7"))
	p.forward(time.Second)
	p.dialog("when it is switched on again", "")
	same(t, "the switch in the end", p.state(keyed("device:kb7")), "true")
}

func TestTwoSettingsAtOnce(t *testing.T) {
	first, second := keyed("startWithWindows"), keyed("checkUpdates")
	each(t, map[string]object{
		"the first goes through": {"wait": true, "early": true},
		"the first fails":        {"wait": true, "error": "saveSettings: the drive is full"},
	}, func(t *testing.T, plan object) {
		p := open(t, screen{})
		p.visitTab("settings", "Settings:general")
		was := map[string]string{first: p.state(first), second: p.state(second)}
		p.next("saveSettings", plan)
		p.fromNow()
		clicking(first, second)(p)
		p.release("saveSettings", 1)
		p.forward(time.Second)
		if got := p.asked("saveSettings"); len(got) != 2 {
			t.Fatalf("the saves are %q", got)
		}
		if got := p.state(second); got == was[second] {
			t.Errorf("the second switch still says %s", got)
		}
		if got := p.state(first); (got == was[first]) != (plan["error"] != nil) {
			t.Errorf("the first switch says %s", got)
		}
		same(t, "what is busy in the end", p.seen().Busy, []string{})
	})
}
