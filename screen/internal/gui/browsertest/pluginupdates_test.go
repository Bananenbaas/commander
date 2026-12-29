// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestAutomaticPluginSetting", "TestAutomaticPluginCards", "TestPluginUpdateOffers", "TestCheckPluginList", "TestPluginUpdateChoices",
		"TestPluginUpdateInProgress", "TestPluginActionErrors", "TestPluginListing", "TestPluginUpdateLayout")
}

func pluginUpdateSetup(checked bool) object {
	setup := withPlugins(aPlugin("sc", "SC Link (unofficial)", []object{}, []object{}), aPlugin("lamp", "Desk lamp", []object{}, []object{}))
	setup["update"] = object{"current": "v0.9.0", "available": ""}
	data := object{"checked": "", "plugins": object{
		"sc":   object{"installed": "v1.0.0"},
		"lamp": object{},
	}}
	if checked {
		data["checked"], data["checkedNow"] = "2026-12-28T15:00:00Z", true
		data["plugins"].(object)["sc"] = pluginOffer()
	}
	setup["state"].(object)["pluginUpdates"] = data
	return setup
}

func pluginOffer() object {
	return object{"listed": true, "files": "ours", "installed": "v1.0.0", "available": "v1.1.0", "changes": []string{"<b>Fixed</b>", "New"}}
}

func (p *page) pluginOffers(sc, lamp object) {
	p.t.Helper()
	data := object{"checked": "2026-12-28T15:00:00Z", "checkedNow": true, "plugins": object{"sc": sc, "lamp": lamp}}
	p.js("standIn.pluginUpdates("+text(p.t, data)+")", nil)
	p.forward(time.Second)
}

func (p *page) pluginWords(want ...string) {
	p.t.Helper()
	got := p.say(".plugin-updates")
	for _, line := range want {
		if !strings.Contains(got, line) {
			p.t.Errorf("missing %q in %q", line, got)
		}
	}
}

func (p *page) pluginFact(what, expression string) {
	p.t.Helper()
	var ok bool
	p.js(expression, &ok)
	if !ok {
		p.t.Fatal(what, p.say("#main"))
	}
}

func TestPluginUpdateOffers(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(true)})
	p.pluginFact("dot before opening Updates", `!!document.querySelector('[data-key="nav:updates"] .offer-dot') && !document.querySelector(".foot-update")`)
	row := keyed("nav:updates")
	p.setFocus(row)
	p.press("Tab", 0)
	p.press("Tab", withShift)
	same(t, "the offer", p.hears(row), "Updates | Update available: SC Link (unofficial) 1.1.0")
	p.visitTab("updates", "")
	p.pluginWords("Plugins", "SC Link (unofficial) 1.0.0", "SC Link (unofficial) 1.1.0 is available")
	p.pluginFact("only the listed plugin and plain changes", `document.querySelectorAll(".plugin-update").length === 1 &&
 document.querySelectorAll(".plugin-update ul li").length === 2 &&
 document.querySelector(".plugin-update li").textContent === "<b>Fixed</b>" &&
 !document.querySelector(".plugin-update b") && !!document.querySelector(".plugin-update .btn.primary")`)
	p.pluginOffers(object{"listed": true, "installed": "v1.1.0"}, object{"listed": true})
	p.pluginWords("SC Link (unofficial) is up to date.", "There are no new updates for Desk lamp.")
	p.pluginOffers(pluginOffer(), object{"listed": true, "available": "v2.0.0"})
	same(t, "by name and unknown version", p.say(".plugin-update .version"), "Desk lamp")
	p.setFocus(row)
	p.press("Tab", 0)
	p.press("Tab", withShift)
	for _, name := range []string{"Desk lamp 2.0.0", "SC Link (unofficial) 1.1.0"} {
		if !strings.Contains(p.hears(row), "Update available: "+name) {
			t.Error(p.hears(row))
		}
	}
	p.rest(row)
	if !strings.Contains(p.say("#nav-tip"), "Desk lamp 2.0.0") {
		t.Error(p.say("#nav-tip"))
	}
	p.pluginOffers(object{"previous": "v0.9.0"}, object{})
	p.pluginWords("Go back to version 0.9.0")
	p.pluginOffers(object{}, object{})
	p.pluginFact("no listed plugins or previous versions", `!document.querySelector(".plugin-updates, [data-key='nav:updates'] .offer-dot")`)
}

func TestCheckPluginList(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(false)})
	p.visitTab("updates", "")
	p.pluginFact("before checking", `!document.querySelector(".plugin-update")`)
	for _, c := range p.calls() {
		if c.Call == "checkPluginUpdates" {
			t.Fatal("checked without being asked")
		}
	}
	key := keyed("checkPluginUpdates")
	p.next("checkPluginUpdates", object{"error": "offline"})
	clicking(key)(p)
	p.pluginWords("Could not check for plugin updates. Try again later.")
	p.next("checkPluginUpdates", object{"wait": true, "change": object{"checked": "today", "checkedNow": true, "plugins": object{
		"sc":   object{"listed": true, "installed": "v1.0.0"},
		"lamp": object{"listed": true, "needsCommander": true},
	}}})
	p.setFocus(key)
	p.press("Enter", 0)
	p.forward(time.Second)
	p.pluginWords("Checking")
	same(t, "the check is busy", p.attribute(key, "aria-busy"), "true")
	p.release("checkPluginUpdates", 1)
	p.forward(time.Second)
	p.focus("after the check", "checkPluginUpdates")
	p.pluginWords("SC Link (unofficial) is up to date.", "A newer version needs a newer Commander. Update Commander first.")
	p.pluginFact("only plugin checks and their result", `!document.querySelector(".plugin-updates .error") &&
 standIn.calls.filter(c => ["checkUpdate","checkDeviceUpdate","checkPluginUpdates"].includes(c.call)).length === 2`)
}

func TestPluginUpdateChoices(t *testing.T) {
	for _, choice := range []string{"use", "keep"} {
		t.Run(choice, func(t *testing.T) {
			p := open(t, screen{setup: pluginUpdateSetup(true)})
			p.visitTab("updates", "")
			done := object{"available": "", "installed": "v1.1.0", "updatedFrom": "v1.0.0", "previous": "v1.0.0", "newIcons": true}
			p.next("updatePlugin", object{"change": object{"plugins": object{"sc": done}}})
			clicking(keyed("pluginUpdate:update:sc"))(p)
			p.pluginWords("Updated from version 1.0.0.", "This version has new icons. Use them on your buttons?", "Use new icons", "Keep my icons", "Go back to version 1.0.0")
			p.pluginFact("version sent", `standIn.calls.some(c => c.call === "updatePlugin" && c.args.id === "sc" && c.args.version === "v1.1.0")`)
			p.next("pluginIcons", object{"change": object{"plugins": object{"sc": with(done, "newIcons", false)}}})
			clicking(keyed("pluginUpdate:" + choice + ":sc"))(p)
			p.pluginFact("choice sent", `standIn.calls.some(c => c.call === "pluginIcons" && c.args.id === "sc" && c.args.use === `+text(t, choice == "use")+`) && !document.querySelector(".plugin-update .icons")`)
			p.next("restorePlugin", object{"wait": true})
			clicking(keyed("pluginUpdate:restore:sc"))(p)
			p.pluginWords("Going back")
			p.release("restorePlugin", 1)
			p.pluginOffers(object{"previous": "unknown"}, object{})
			p.pluginWords("Go back to the previous version")
		})
	}
}

func TestPluginUpdateInProgress(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(true)})
	p.visitTab("updates", "")
	p.pluginOffers(pluginOffer(), object{"listed": true, "available": "v2.0.0", "previous": "v1.0.0"})
	p.next("updatePlugin", object{"wait": true, "early": true})
	key := "pluginUpdate:update:sc"
	p.setFocus(keyed(key))
	p.press("Enter", 0)
	p.forward(time.Second)
	p.focus("while updating", key)
	p.visitTab("settings", "Settings:plugins")
	p.visitTab("updates", "")
	p.pluginWords("Updating")
	p.pluginFact("busy and the other plugin disabled", `document.querySelector('[data-key="pluginUpdate:update:sc"]').getAttribute("aria-busy") === "true" &&
 document.querySelector('[data-key="pluginUpdate:update:lamp"]').disabled &&
 document.querySelector('[data-key="pluginUpdate:restore:lamp"]').disabled`)
	p.pluginOffers(object{}, object{"listed": true, "installed": "v2.0.0"})
	p.release("updatePlugin", 1)
	p.forward(time.Second)
	p.pluginWords("Desk lamp 2.0.0")
	p.pluginFact("late answer ignored", `!document.querySelector(".plugin-update .release")`)
	p.pluginOffers(with(pluginOffer(), "busy", true), object{})
	p.pluginWords("Updating")
	p.pluginOffers(with(pluginOffer(), "error", "Could not update. The drive is full."), object{})
	same(t, "failure by state", p.say(".plugin-update .error"), "Could not update. The drive is full.")
}

func TestPluginActionErrors(t *testing.T) {
	for _, c := range []struct{ key, call string }{
		{"update", "updatePlugin"}, {"restore", "restorePlugin"}, {"use", "pluginIcons"}, {"keep", "pluginIcons"},
	} {
		t.Run(c.key, func(t *testing.T) {
			p := open(t, screen{setup: pluginUpdateSetup(true)})
			p.visitTab("updates", "")
			p.pluginOffers(with(with(pluginOffer(), "newIcons", true), "previous", "v0.9.0"), object{})
			msg := "Could not update. The file is in use."
			p.next(c.call, object{"error": msg})
			clicking(keyed("pluginUpdate:" + c.key + ":sc"))(p)
			same(t, "the engine's words", p.say(".plugin-update .note.error"), msg)
			same(t, "only once", strings.Count(p.say(".plugin-update"), msg), 1)
		})
	}
}

func TestPluginListing(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(false)})
	p.visitTab("settings", "Settings:plugins")
	same(t, "installed version", p.say(".plugin:has([data-key=\"plugin:sc\"]) .note"), "Running, version 1.0.0")
	same(t, "unknown version", p.say(".plugin:has([data-key=\"plugin:lamp\"]) .note"), "Running")
	same(t, "no check yet", p.checkQuestionMarks(t, "before checking"), 0)
	p.pluginOffers(pluginOffer(), object{})
	for _, c := range []struct{ id, label, explanation string }{
		{"sc", "On the Commander plugins page", "We looked at this plugin"},
		{"lamp", "Not on the Commander plugins page", "replace its files yourself"},
	} {
		key := keyed("pluginListing:" + c.id)
		p.setFocus(key)
		if !strings.Contains(p.say(".btip"), c.explanation) || !strings.Contains(p.say("#main"), c.label) {
			t.Fatal(c.label, p.say(".btip"))
		}
		p.press("Escape", 0)
	}
}

func TestPluginUpdateLayout(t *testing.T) {
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			setup := pluginUpdateSetup(true)
			setup["state"].(object)["plugins"].([]object)[0]["name"] = strings.Repeat("W", 160)
			p := open(t, screen{width: 900, height: 600, theme: theme, setup: setup})
			p.visitTab("updates", "")
			p.pluginOffers(with(pluginOffer(), "previous", "unknown"), object{"listed": true, "updatedFrom": "v1.0.0", "newIcons": true})
			p.layout(t, "plugin updates "+theme)
			p.noFaintColors(theme)
			p.visitTab("settings", "Settings:plugins")
			p.layout(t, "plugin listing "+theme)
			p.noFaintColors(theme)
		})
	}
}

func TestAutomaticPluginSetting(t *testing.T) {
	p := open(t, screen{})
	p.visitTab("settings", "Settings:general")
	key := keyed("autoPlugins")
	same(t, "off at first", p.state(key), "false")
	clicking(key)(p)
	same(t, "enabled", p.state(key), "true")
	p.setFocus(key)
	p.press("Tab", 0)
	p.focus("help by the switch", "about:autoPlugins")
	same(t, "help", p.say(".btip"), "Installs new versions of plugins on the Commander plugins page, but never while a game is running. You can always go back to the previous version.")
	same(t, "device checks", p.state(keyed("checkDeviceUpdates")), "true")
	p.visitTab("updates", "")
	p.visitTab("settings", "Settings:general")
	same(t, "saved", p.state(key), "true")
	clicking(key)(p)
	same(t, "disabled", p.state(key), "false")
}

func TestAutomaticPluginCards(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(true)})
	p.visitTab("updates", "")
	failed := pluginOffer()
	failed["error"] = "Could not update. Version 1.1.0 didn't start, so Commander put version 1.0.0 back."
	failed["action"] = "update"
	p.pluginOffers(failed, object{})
	p.pluginWords(failed["error"].(string))
	p.pluginFact("Update stays available", `!document.querySelector(".plugin-update .btn.primary").disabled`)
	p.pluginOffers(object{"listed": true, "installed": "v1.1.0", "previous": "v1.0.0", "updatedFrom": "v1.0.0", "newIcons": true}, object{})
	p.pluginWords("Updated from version 1.0.0.", "Use new icons", "Keep my icons", "Go back to version 1.0.0")
	p.pluginFact("failure cleared", `!document.querySelector(".plugin-update .error")`)
}
