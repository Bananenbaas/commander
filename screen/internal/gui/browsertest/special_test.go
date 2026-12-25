// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var record = flag.Bool("record", false, "write what the special cases show to testdata/special.json")

const (
	recordFile = "testdata/special.json"
	aGame      = "game:profiles/space-trader.toml"
)

type special struct {
	name    string
	state   string
	changes []string
	plans   map[string]object
	page    string
	tab     string
	then    string
	do      func(p *page)
	also    string
}

func clicking(selectors ...string) func(*page) {
	return func(p *page) {
		p.t.Helper()
		for _, s := range selectors {
			p.click(s)
			p.forward(time.Second)
		}
	}
}

func refusing(call, reason string, selectors ...string) func(*page) {
	return func(p *page) {
		p.t.Helper()
		p.next(call, object{"error": call + ": " + reason})
		clicking(selectors...)(p)
	}
}

func startingWith(call string, plan object, where, tab string) func(*page) {
	return func(p *page) {
		p.t.Helper()
		p.next(call, plan)
		p.visitTab(where, tab)
	}
}

const notFound = "The system cannot find the file specified."

const otherFolder = `D:\Other`

func picking(control string, info object) func(*page) {
	return func(p *page) {
		p.t.Helper()
		p.next("__pickFolder", object{"change": object{"path": otherFolder}})
		if info != nil {
			p.next("folderInfo", info)
		}
		clicking(keyed(control))(p)
	}
}

var specialCases = slices.Concat(startCases, noticeCases, deviceCases, dialogCases, settingsCases, barCases)

var startCases = []special{
	{name: "Commander does not answer at the start", plans: map[string]object{"state": {"error": "not connected"}}, also: "#main"},
	{name: "Commander answers late", plans: map[string]object{"state": {"wait": true}}, also: "#main"},
	{name: "settings not read at the start", plans: map[string]object{"settings": {"error": "settings: the settings file is damaged"}}, page: "kb7", do: func(p *page) {
		p.next("settings", object{"error": "settings: the settings file is damaged"})
		p.visitTab("settings", "")
	}},
	{name: "window opens on the G703", state: "without KB7", page: "g703", also: "#main"},
	{name: "window opens on Settings", state: "all off", changes: []string{"nothing to choose"}, page: "settings", also: "#nav"},
}

var noticeCases = []special{
	{name: "KB7 changed by other software", state: "changed", page: "kb7"},
	{name: "KB7 change not finished", state: "changed half", page: "kb7"},
	{name: "KB7 save not sent yet", state: "owed", page: "kb7"},
	{name: "KB7 save asked again fails", state: "owed", page: "kb7", do: refusing("saveToKB7", "the KB7 is not available", keyed(owedAgain))},
	{name: "KB7 save not sent, firmware", state: "not saved, firmware", page: "kb7"},
	{name: "KB7 error", state: "error", page: "kb7"},
	{name: "KB7 to unplug", state: "unplug", page: "kb7"},
	{name: "KB7 not responding", state: "not responding", page: "kb7"},
	{name: "KB7 used by Swarm II", state: "swarm", page: "kb7"},
	{name: "KB7 firmware not supported", state: "firmware", page: "kb7"},
	{name: "KB7 incomplete", state: "incomplete", page: "kb7"},
	{name: "KB7 not connected", state: "away", page: "kb7"},
	{name: "KB7 on default settings", state: "rest", page: "kb7", tab: "advanced", also: ".srest"},
	{name: "KB7 not in use", state: "rest as is", page: "kb7", tab: "advanced", also: ".srest"},
	{name: "KB7 on factory settings", state: "rest factory", page: "kb7", tab: "advanced", also: ".srest"},
	{name: "KB7 without saved default settings", changes: []string{"no defaults"}, page: "kb7", tab: "advanced", also: "#main .section .card"},
	{name: "KB7 saved", page: "kb7", then: "saved"},
	{name: "Commander starting", state: "starting", page: "kb7"},
	{name: "Commander stopped", state: "stopped", page: "kb7"},
	{name: "folder does not load, KB7", state: "folder", page: "kb7"},
	{name: "folder does not load, KB7 lighting", state: "folder", page: "kb7", tab: "lighting"},
	{name: "folder does not load, DisplayPad", state: "folder", page: "displaypad"},
	{name: "folder does not load, Desktop", state: "folder", page: "desktop"},
}

var deviceCases = []special{
	{name: "G703 not connected", state: "nothing connected", changes: []string{"mouse away"}, page: "g703", also: "#main .pline"},
	{name: "G703 not connected, unsaved changes", page: "g703", tab: "g703:pointer", do: func(p *page) {
		clicking(keyed("mp:default:2"))(p)
		p.become("nothing connected")
		p.forward(time.Second)
	}, also: "#main .pline"},
	{name: "G703 firmware not supported", state: "firmware", changes: []string{"mouse away"}, page: "g703"},
	{name: "G703 controlled by G HUB", changes: []string{"G HUB"}, page: "g703"},
	{name: "G703 not readable", changes: []string{"mouse not readable"}, page: "g703"},
	{name: "G703 read fails", page: "displaypad", do: startingWith("mouse", object{"error": "mouse: the mouse did not answer"}, "g703", "")},
	{name: "G703 services off", changes: []string{"services off"}, page: "g703", tab: "g703:advanced", also: "#main .mpservice"},
	{name: "G703 without saved default settings", changes: []string{"no defaults"}, page: "g703", tab: "g703:advanced", also: "#main .section .card"},
	{name: "DisplayPad not connected", state: "nothing connected", page: "displaypad"},
	{name: "DisplayPad used by Base Camp", state: "taken", page: "displaypad"},
	{name: "DisplayPad used by Base Camp, service off", state: "taken", changes: []string{"services off"}, page: "displaypad"},
	{name: "DisplayPad did not take the pictures", state: "no pictures", page: "displaypad"},
	{name: "DisplayPad firmware not supported", state: "firmware", page: "displaypad"},
	{name: "DisplayPad incomplete", state: "incomplete", page: "displaypad"},
	{name: "DisplayPad service not switched off", page: "displaypad", do: func(p *page) {
		p.next("switchService", object{"file": "switchService.failed"})
		clicking(keyed("displaypad:service:off"))(p)
	}},
	{name: "service help not opened", page: "displaypad", do: refusing("serviceHelp", notFound, keyed("displaypad:service:help"))},
	{name: "motherboard not connected", state: "nothing connected", page: "motherboard"},
	{name: "motherboard used by RGB Fusion", state: "taken", page: "motherboard"},
	{name: "motherboard firmware not supported", state: "firmware", page: "motherboard"},
	{name: "RGB Fusion runs", page: "displaypad", do: startingWith("service", object{"change": object{"state": "running"}}, "motherboard", "")},
	{name: "RGB Fusion starts with Windows", page: "displaypad", do: startingWith("service", object{"change": object{"state": "starts"}}, "motherboard", "")},
	{name: "no device found", state: "nothing seen", changes: []string{"nothing to choose"}, page: "settings", also: "#nav"},
	{name: "game profile without devices", state: "all off", changes: []string{"nothing to choose"}, page: aGame},
}

var dialogCases = []special{
	{name: "work dialog", page: "kb7", then: "applying"},
	{name: "work dialog, counting", page: "kb7", then: "sending 7"},
	{name: "work dialog, reloading", page: "kb7", then: "reloading"},
	{name: "work dialog, G703", page: "g703", tab: "g703:pointer", do: func(p *page) {
		p.next("saveMouse", object{"wait": true})
		clicking(keyed("mp:default:2"), saveButton)(p)
	}},
	{name: "save failed, not responding", page: "kb7", then: "not saved"},
	{name: "save failed, not connected", page: "kb7", then: "not saved, away"},
	{name: "save failed, unplug", page: "kb7", then: "not saved, unplug"},
	{name: "save failed, firmware", page: "kb7", then: "not saved, firmware"},
	{name: "Commander not responding", page: "kb7", then: "applying", do: func(p *page) {
		p.next("alive", object{"wait": true})
		p.forward(26 * time.Second)
	}},
	{name: "question: switch off the KB7", page: "settings", tab: "Settings:devices", do: clicking(keyed("device:kb7"))},
	{name: "question: plugin", page: "settings", tab: "Settings:plugins", do: clicking(keyed("plugin:clock"))},
	{name: "question: plugin with changed files", changes: []string{"files changed"}, page: "settings", tab: "Settings:plugins", do: clicking(keyed("plugin:clock"))},
	{name: "question: configuration folder", page: "settings", tab: "Settings:files", do: picking("changeFolder", nil)},
	{name: "question: folder with settings", page: "settings", tab: "Settings:files", do: picking("changeFolder", object{"change": object{"hasSettings": true}})},
	{name: "configuration folder not changed", page: "settings", tab: "Settings:files", do: func(p *page) {
		p.next("changeFolder", object{"error": "changeFolder: denied"})
		picking("changeFolder", nil)(p)
		clicking(dialogGo)(p)
	}},
	{name: "question: delete a game profile", page: aGame, do: clicking(".gacts .danger")},
	{name: "question: default profile", page: aGame, do: clicking(".gacts .bsmall:not(.danger)")},
	{name: "question: take off the KB7", page: aGame, do: clicking(".gplace button.bsmall")},
	{name: "question: restore the KB7", page: "kb7", tab: "advanced", do: clicking("[aria-describedby=sd-to-hint]")},
	{name: "question: save the KB7's default settings", page: "kb7", tab: "advanced", do: clicking(".sfoot .linkbtn")},
	{name: "question: factory reset", page: "kb7", tab: "advanced", do: clicking(".sact .danger")},
	{name: "question: restore the G703", page: "g703", tab: "g703:advanced", do: clicking(keyed("mp:restore"))},
	{name: "copy a button", page: "kb7", tab: "buttons", do: clicking(copyButton)},
}

var settingsCases = []special{
	{name: "settings not saved", page: "settings", do: refusing("saveSettings", "the drive is full", keyed("startWithWindows"))},
	{name: "settings not read", page: "kb7", do: func(p *page) {
		p.t.Helper()
		p.next("settings", object{"error": "settings: the settings file is damaged"})
		p.visitTab("settings", "")
	}},
	{name: "portable", changes: []string{"portable"}, page: "settings", tab: "Settings:files", also: "#main .section .field"},
	{name: "log not written", changes: []string{"log not written"}, page: "settings", tab: "Settings:files"},
	{name: "log without limit", changes: []string{"no log limit"}, page: "settings", tab: "Settings:files", also: "#main .field:has(#log-limit)"},
	{name: "separate battery icon", changes: []string{"own battery icon"}, page: "settings", also: "#main .section:has([data-key^=battery])"},
	{name: "no battery icon", changes: []string{"battery off"}, page: "settings", also: "#main .section:has([data-key^=battery])"},
	{name: "nothing to follow", changes: []string{"nothing to choose"}, page: "settings", tab: "Settings:games", also: "#main .section"},
	{name: "no plugins", changes: []string{"no plugins"}, page: "settings", tab: "Settings:plugins", also: "#main .section"},
	{name: "device switched off", page: "settings", tab: "Settings:devices", do: clicking(keyed("device:displaypad")), also: "#main .plugin:nth-of-type(3)"},
	{name: "updated", changes: []string{"updated"}, page: "updates", also: "#main .section"},
	{name: "development build", changes: []string{"development"}, page: "updates", also: "#main .section"},
	{name: "up to date", changes: []string{"up to date"}, page: "updates", do: clicking(keyed("checkUpdate")), also: "#main .section"},
	{name: "update not installed", page: "updates", do: refusing("installUpdate", "the download stopped", keyed("installUpdate"))},
	{name: "updates not checked", page: "updates", do: refusing("checkUpdate", "GitHub did not answer", keyed("checkUpdate"))},
	{name: "plugins not checked", page: "kb7", do: refusing("plugins", "busy", keyed("nav:settings"), keyed("tab:Settings:plugins"))},
	{name: "help page not opened", page: "updates", do: refusing("openHelp", notFound, keyed("nav:help")), also: "#nav > .note"},
	{name: "GitHub not opened", page: "updates", do: refusing("openProject", notFound, "#foot button"), also: ".side > .note"},
	{name: "status words", state: "firmware", changes: []string{"status words"}, page: "updates"},
}

var barCases = []special{
	{name: "unsaved changes", page: aGame, do: func(p *page) { p.write("#gp-short", "ST"); p.forward(time.Second) }},
	{name: "unsaved changes, leaving", page: aGame, do: func(p *page) {
		p.write("#gp-short", "ST")
		p.forward(time.Second)
		clicking(keyed("nav:updates"))(p)
	}},
	{name: "game profile not saved", page: aGame, do: func(p *page) {
		p.next("saveGameProfile", object{"file": "save.failed"})
		p.write("#gp-short", "ST")
		p.forward(time.Second)
		clicking(saveButton)(p)
	}},
	{name: "changes not sent yet", page: aGame, do: func(p *page) {
		p.next("saveEnd", object{"error": "busy"})
		p.write("#gp-short", "ST")
		p.forward(time.Second)
		clicking(saveButton)(p)
	}},
	{name: "game profile changed outside Commander", page: aGame, do: func(p *page) {
		p.next("saveGameProfile", object{"file": "save.changed"})
		p.write("#gp-short", "ST")
		p.forward(time.Second)
		clicking(saveButton)(p)
	}, also: "#main .bbar"},
	{name: "long program name", changes: []string{"long program name"}, page: aGame},
	{name: "game profile not duplicated", page: aGame, do: refusing("duplicateGameProfile", "the drive is full", duplicate), also: ".gacts"},
	{name: "every place on the KB7 in use", page: "kb7", do: func(p *page) {
		p.fillKB7()
		p.visitTab(aGame, "")
	}, also: "#gp-copy-hint"},
	{name: "copy of a game profile", page: aGame, do: clicking(duplicate), also: "#main .bbar"},
	{name: "nothing kept", changes: []string{"nothing kept"}, page: "new", also: ".section:has(.gkept)"},
	{name: "rename", page: "g703", do: clicking(keyed("rename:g703"))},
	{name: "rename not saved", page: "g703", do: func(p *page) {
		p.next("renameDevice", object{"error": "renameDevice: the drive is full"})
		clicking(keyed("rename:g703"))(p)
		p.write(keyed("rename:g703:name"), "Mouse")
		p.press("Enter", 0)
		p.forward(time.Second)
	}},
	{name: "name typed when the window closes", page: "g703", do: func(p *page) {
		clicking(keyed("rename:g703"))(p)
		p.write(keyed("rename:g703:name"), "Mouse")
		p.closeWindow()
	}},
	{name: "renamed with Enter", page: "g703", do: func(p *page) {
		clicking(keyed("rename:g703"))(p)
		p.write(keyed("rename:g703:name"), "Mouse")
		p.press("Enter", 0)
		p.forward(time.Second)
	}},
	{name: "another row clicked while it saves", page: aGame, do: func(p *page) {
		p.next("saveGameProfile", object{"after": 5000})
		p.write("#gp-short", "ST")
		p.forward(time.Second)
		clicking(saveButton, keyed("nav:updates"))(p)
		p.forward(time.Minute)
	}},
	{name: "a mark comes on the row with the keyboard", page: "kb7", do: func(p *page) {
		p.setFocus(keyed("nav:new"))
		p.press("Tab", 0)
		p.become("not responding")
		p.forward(time.Second)
	}},
	{name: "a mark explained", state: "nothing connected", page: "updates", do: func(p *page) { p.hover(keyed("nav:kb7") + " .nav-mark") }},
	{name: "a long mark explained", state: "firmware", page: "updates", do: func(p *page) { p.hover(keyed("nav:displaypad") + " .nav-mark") }},
}

func (c special) open(t *testing.T, theme string, named bool) *page {
	t.Helper()
	p := open(t, screen{theme: theme, state: c.state, named: named, setup: changes(t, c.changes...), plans: c.plans})
	if p.seen().Page != c.page {
		p.visitTab(c.page, "")
	}
	if c.tab != "" {
		p.click(keyed("tab:" + c.tab))
		p.forward(time.Second)
	}
	if c.then != "" {
		p.become(c.then)
		p.forward(time.Second)
	}
	if c.do != nil {
		c.do(p)
	}
	return p
}

func (p *page) shows(also string) []string {
	p.t.Helper()
	s := p.seen()
	out := []string{"page: " + strings.TrimSpace(s.Page+" "+s.Tab), "status: " + s.Dot + ", " + s.Status}
	for _, id := range slices.Sorted(maps.Keys(s.Marks)) {
		if s.Marks[id] != "ok" {
			out = append(out, "mark "+id+": "+s.Marks[id])
		}
	}
	add := func(what string, lines ...string) {
		for _, line := range lines {
			if line != "" {
				out = append(out, what+": "+line)
			}
		}
	}
	add("notice", s.Notices...)
	add("error", s.Errors...)
	add("problem on tab", s.Problems...)
	add("dialog", s.Dialogs...)
	add("save bar", s.Bar)
	add("saved", s.Saved)
	add("popover", s.Tip)
	add("focus", s.Focus)
	if also != "" {
		var more []string
		p.js("Array.from(document.querySelectorAll("+text(p.t, also)+")).map(testPage.say)", &more)
		add("also", more...)
	}
	return out
}

func TestSpecialCases(t *testing.T) {
	alongside(t)
	want := map[string][]string{}
	if !*record {
		if err := json.Unmarshal([]byte(read(t, recordFile)), &want); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	got := map[string][]string{}
	t.Run("cases", func(t *testing.T) {
		for _, c := range specialCases {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				shows := c.open(t, "dark", false).shows(c.also)
				mu.Lock()
				defer mu.Unlock()
				if got[c.name] != nil {
					t.Error("two cases have this name")
				}
				got[c.name] = shows
				if !*record {
					same(t, "it shows", strings.Join(shows, "\n"), strings.Join(want[c.name], "\n"))
				}
			})
		}
	})
	if *record && !t.Failed() {
		if err := os.WriteFile(recordFile, []byte(indented(t, got)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func indented(t *testing.T, v any) string {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(data) + "\n"
}

func TestSpecialCasesAreOnRecord(t *testing.T) {
	var on map[string][]string
	if err := json.Unmarshal([]byte(read(t, recordFile)), &on); err != nil {
		t.Fatal(err)
	}
	is := func(name string) bool {
		return slices.ContainsFunc(specialCases, func(c special) bool { return c.name == name })
	}
	for name := range on {
		if !is(name) {
			t.Errorf("%s has %q, which is no case", recordFile, name)
		}
	}
	for _, k := range knownBehavior {
		if !is(k.at) {
			t.Errorf("the known faults name %q, which is no case", k.at)
		}
	}
}
func TestLayoutOfSpecialCases(t *testing.T) {
	alongside(t)
	for _, theme := range themes {
		for _, c := range specialCases {
			t.Run(fmt.Sprintf("%s %s", c.name, theme), func(t *testing.T) {
				t.Parallel()
				c.open(t, theme, true).layoutInEverySize(c.name + " " + theme)
			})
		}
	}
}
