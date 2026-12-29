// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestPluginsBeforeACheck", "TestWhereAPluginCameFrom", "TestWordsAfterGoingBack",
		"TestPluginErrorsKeepTheirLine", "TestFocusAfterAPluginUpdate", "TestSwitchesWhileAPluginDownloads", "TestPluginActionsInTheNextWindow")
}

func (p *page) pluginState(data object) {
	p.t.Helper()
	p.js("standIn.pluginUpdates("+text(p.t, data)+")", nil)
	p.forward(time.Second)
}

func savedList(sc, lamp object) object {
	return object{"checked": "2026-06-28T15:00:00Z", "plugins": object{"sc": sc, "lamp": lamp}, "available": []object{}}
}

func TestPluginsBeforeACheck(t *testing.T) {
	const hint = "Select Check now to look for a newer version."
	p := open(t, screen{setup: pluginUpdateSetup(false)})
	p.visitTab("updates", "")
	p.pluginWords(hint)
	listed := object{"listed": true, "installed": "v1.1.0"}
	p.pluginState(savedList(listed, object{"listed": true}))
	same(t, "the hint for both", strings.Count(p.say(".plugin-updates"), hint), 1)
	p.pluginFact("nothing about up to date", `!/up to date|no new updates/.test(document.querySelector(".plugin-updates").textContent)`)
	p.pluginState(savedList(pluginOffer(), object{"listed": true}))
	p.pluginWords("SC Link (unofficial) 1.1.0 is available")
	same(t, "the hint beside an offer", strings.Count(p.say(".plugin-updates"), hint), 0)
	p.layout(t, "an offer of the saved list")

	p.visitTab("settings", "Settings:plugins")
	same(t, "get plugins", p.say(".get-plugins .note"), "Select Check now to see the plugins on the Commander plugins page.")
	failed := with(savedList(listed, object{"listed": true}), "checkError", "Could not check for plugin updates. Try again later.")
	p.pluginState(failed)
	same(t, "after a check that failed", p.say(".get-plugins .card"), "Get plugins / Check now / Could not check for plugins. Try again later.")
	p.visitTab("updates", "")
	same(t, "no hint after a check that failed", strings.Count(p.say(".plugin-updates"), hint), 0)
	p.pluginState(with(savedList(listed, object{"listed": true}), "checkedNow", true))
	p.pluginWords("SC Link (unofficial) is up to date.", "There are no new updates for Desk lamp.")
	same(t, "after a check", strings.Count(p.say(".plugin-updates"), hint), 0)
	p.visitTab("settings", "Settings:plugins")
	same(t, "all of them", p.say(".get-plugins .note"), "You have all plugins from the Commander plugins page.")
}

func TestWhereAPluginCameFrom(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(true)})
	p.visitTab("settings", "Settings:plugins")
	for _, c := range []struct{ files, label, help string }{
		{"ours", "On the Commander plugins page", "We looked at this plugin, and we approve each new version before Commander offers it."},
		{"other", "Not installed by Commander", "This plugin has the same name as one on the Commander plugins page, but Commander didn't install its files. They may not be the ones we looked at."},
	} {
		p.pluginOffers(with(pluginOffer(), "files", c.files), object{})
		p.setFocus(keyed("pluginListing:sc"))
		same(t, c.files, p.say(".btip"), c.help)
		if !strings.Contains(p.say(`.plugin:has([data-key="plugin:sc"])`), c.label) {
			t.Error(c.files, p.say(`.plugin:has([data-key="plugin:sc"])`))
		}
		p.layout(t, "a plugin with files that are "+c.files)
		p.press("Escape", 0)
		p.setFocus(keyed("plugin:sc"))
	}
	p.pluginOffers(object{"listed": true, "installed": "v1.0.0"}, object{})
	p.pluginFact("nothing while Commander doesn't know", `!document.querySelector('[data-key="pluginListing:sc"]') && !!document.querySelector('[data-key="pluginListing:lamp"]')`)
	p.visitTab("updates", "")
	p.pluginOffers(with(pluginOffer(), "files", "other"), object{})
	p.pluginFact("an update all the same", `!document.querySelector('[data-key="pluginUpdate:update:sc"]').disabled`)
}

func TestWordsAfterGoingBack(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(true)})
	p.visitTab("updates", "")
	back := object{"installed": "v1.0.0", "updatedFrom": "v1.1.0", "wentBack": true}
	for _, c := range []struct {
		from, want string
		listed     bool
	}{
		{"v1.1.0", "You went back from version 1.1.0 to this one.", true},
		{"unknown", "You went back from the previous version to this one.", false},
	} {
		p.pluginOffers(with(with(back, "updatedFrom", c.from), "listed", c.listed), object{})
		p.pluginWords("SC Link (unofficial) 1.0.0", c.want)
		p.pluginFact("no other words", `!/Updated from|Go back/.test(document.querySelector(".plugin-updates").textContent)`)
	}
}

func TestPluginErrorsKeepTheirLine(t *testing.T) {
	const words = "Could not update. The drive is full."
	p := open(t, screen{setup: getSetup(true)})
	p.visitTab("updates", "")
	broken := func(installed string) object {
		data := savedList(object{"listed": true, "installed": installed, "available": "v3.0.0", "action": "update", "error": words}, object{"listed": true, "action": "remove", "error": words})
		data["checkError"] = "Could not check for plugin updates. Try again later."
		data["available"] = []object{{"id": "weather", "name": "Weather", "version": "v1.0.0", "error": words}}
		return data
	}
	for _, place := range []struct{ page, tab, root string }{{"updates", "", ".plugin-updates"}, {"settings", "Settings:plugins", "#main"}} {
		p.visitTab(place.page, place.tab)
		p.pluginState(broken("v1.0.0"))
		p.js(`window.kept = Array.from(document.querySelectorAll("`+place.root+` .error")); null`, nil)
		p.pluginState(broken("v2.0.0"))
		p.pluginFact("the same lines on "+place.page, `kept.length > 1 && kept.every(n => n.isConnected && n.getAttribute("aria-live") === "polite") &&
 document.querySelectorAll("`+place.root+` .error").length === kept.length && !document.querySelector("#main [role=alert]")`)
		p.layout(t, "errors on "+place.page)
		fine := savedList(object{"listed": true, "installed": "v1.0.0", "available": "v3.0.0"}, object{"listed": true})
		fine["available"] = []object{{"id": "weather", "name": "Weather", "version": "v1.0.0"}}
		p.pluginState(fine)
		p.pluginFact("gone on "+place.page, `!document.querySelector("#main .card .error") && kept.every(n => n.isConnected && n.textContent === "")`)
	}
}

func TestFocusAfterAPluginUpdate(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(true)})
	p.visitTab("updates", "")
	done := object{"available": "", "installed": "v1.1.0", "updatedFrom": "v1.0.0", "previous": "v1.0.0"}
	p.next("updatePlugin", object{"change": object{"plugins": object{"sc": done}}})
	p.setFocus(keyed("pluginUpdate:update:sc"))
	p.press("Enter", 0)
	p.forward(time.Second)
	onTitle := `document.activeElement.id === "plugin-version-sc" && document.activeElement.textContent === "SC Link (unofficial) 1.1.0"`
	p.pluginFact("the focus is on the title", onTitle)
	p.pluginOffers(with(done, "listed", true), object{"listed": true})
	p.pluginFact("the focus stays there", onTitle)
}

func TestSwitchesWhileAPluginDownloads(t *testing.T) {
	p := open(t, screen{setup: pluginUpdateSetup(true)})
	p.visitTab("settings", "Settings:plugins")
	data := savedList(with(with(pluginOffer(), "busy", true), "action", "update"), object{})
	for _, holding := range []bool{false, true} {
		p.pluginState(with(data, "holding", holding))
		for _, id := range []string{"sc", "lamp"} {
			key := keyed("plugin:" + id)
			same(t, id+" held", p.attribute(key, "aria-disabled") == "true", holding)
			p.fromNow()
			p.click(key)
			p.forward(time.Second)
			same(t, id+" switched", len(p.asked("setPlugin")) == 1, !holding)
		}
		p.pluginFact("Remove waits", `document.querySelector('[data-key="removePlugin:lamp"]').disabled`)
	}
}

func TestPluginActionsInTheNextWindow(t *testing.T) {
	setup := getSetup(true)
	data := setup["state"].(object)["pluginUpdates"].(object)
	data["plugins"].(object)["sc"] = with(with(pluginOffer(), "busy", true), "action", "update")
	p := open(t, screen{setup: setup})
	p.visitTab("updates", "")
	key := keyed("pluginUpdate:update:sc")
	same(t, "still updating", p.say(key), "Updating")
	same(t, "busy", p.attribute(key, "aria-busy"), "true")
	words := "Version 1.1.0 didn't start, so Commander put version 1.0.0 back."
	p.pluginOffers(with(with(pluginOffer(), "error", words), "action", "update"), object{})
	same(t, "how it ended", p.say(".plugin-update .error"), words)
	p.pluginOffers(object{"listed": true, "installed": "v1.1.0", "updatedFrom": "v1.0.0"}, object{})
	p.pluginWords("SC Link (unofficial) 1.1.0", "Updated from version 1.0.0.")
	p.visitTab("settings", "Settings:plugins")
	install := with(savedList(object{}, object{}), "available", []object{{"id": "weather", "name": "Weather", "version": "v1.0.0", "busy": true}})
	p.pluginState(install)
	same(t, "still installing", p.say(keyed("installPlugin:weather")), "Installing")
	p.pluginState(savedList(object{"busy": true, "action": "remove"}, object{}))
	same(t, "still removing", p.say(keyed("removePlugin:sc")), "Removing")
}
