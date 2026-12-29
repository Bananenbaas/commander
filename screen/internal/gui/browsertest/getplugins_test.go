// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"strings"
	"testing"
	"time"
)

func init() {
	notCompared = append(notCompared, "TestGetPluginsCheck", "TestGetPluginsLayout", "TestInstallationFromSettings", "TestRemovalFromSettings", "TestPluginFolderErrors", "TestLaterPluginAnswers")
}

func getSetup(checked bool) object {
	setup := pluginUpdateSetup(checked)
	data := setup["state"].(object)["pluginUpdates"].(object)
	if checked {
		data["available"] = []object{
			{"id": "weather", "name": "Weather", "version": "v1.0.0", "description": "What it's like outside."},
			{"id": "later", "name": "Later", "needsCommander": true},
		}
	}
	return setup
}

func TestGetPluginsCheck(t *testing.T) {
	setup := getSetup(false)
	setup["state"].(object)["plugins"] = []object{}
	p := open(t, screen{setup: setup})
	p.visitTab("settings", "Settings:plugins")
	same(t, "first check", p.say(".get-plugins .note"), "Select Check now to see the plugins on the Commander plugins page.")
	p.pluginFact("no automatic check", `!standIn.calls.some(c => c.call === "checkPluginUpdates")`)
	if !strings.Contains(p.say("#main"), "No plugins yet. Get one below, or put a plugin's folder in the plugins folder of your configuration folder.") {
		t.Fatal(p.say("#main"))
	}
	key := keyed("checkPluginUpdates")
	p.next("checkPluginUpdates", object{"error": "offline"})
	clicking(key)(p)
	same(t, "failure", p.say(".get-plugins .error"), "Could not check for plugins. Try again later.")
	p.next("checkPluginUpdates", object{"wait": true, "change": object{"checked": "today", "checkedNow": true, "available": []object{}}})
	p.setFocus(key)
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "checking", p.say(key), "Checking")
	same(t, "busy", p.attribute(key, "aria-busy"), "true")
	p.release("checkPluginUpdates", 1)
	p.forward(time.Second)
	p.focus("checked", "checkPluginUpdates")
	same(t, "all installed", p.say(".get-plugins .note"), "You have all plugins from the Commander plugins page.")
}

func TestGetPluginsLayout(t *testing.T) {
	for _, theme := range themes {
		t.Run(theme, func(t *testing.T) {
			setup := getSetup(true)
			state := setup["state"].(object)
			state["plugins"].([]object)[0]["name"] = strings.Repeat("W", 64)
			first := state["pluginUpdates"].(object)["available"].([]object)[0]
			first["name"] = strings.Repeat("W", 64)
			first["description"] = "<b>" + strings.Repeat("W", 197)
			p := open(t, screen{width: 900, height: 600, theme: theme, setup: setup})
			p.visitTab("settings", "Settings:plugins")
			p.pluginFact("text and one install button", `!document.querySelector(".get-plugins b") && document.querySelectorAll(".get-plugins .plugin button").length === 1`)
			p.layout(t, "Get plugins "+theme)
			p.noFaintColors(theme)
		})
	}
}

func TestInstallationFromSettings(t *testing.T) {
	setup := getSetup(true)
	state := setup["state"].(object)
	newOne := switchedOff(aPlugin("weather", "Weather", []object{}, []object{}))
	next := append(state["plugins"].([]object), newOne)
	p := open(t, screen{setup: setup})
	p.visitTab("settings", "Settings:plugins")
	for _, words := range []string{"Get plugins", "What it's like outside.", "Version 1.0.0", "Needs a newer Commander."} {
		if !strings.Contains(p.say(".get-plugins"), words) {
			t.Fatal(words)
		}
	}
	p.next("installPlugin", object{"wait": true, "change": object{
		"available": []object{}, "installed": next,
		"plugins": object{"weather": object{"installed": "v1.0.0", "listed": true, "fresh": true}},
	}})
	p.fromNow()
	key := keyed("installPlugin:weather")
	p.setFocus(key)
	p.press("Enter", 0)
	p.forward(time.Second)
	same(t, "busy", p.say(key), "Installing")
	same(t, "version", p.asked("installPlugin"), []string{`installPlugin {"id":"weather","version":"v1.0.0"}`})
	p.visitTab("updates", "")
	p.visitTab("settings", "Settings:plugins")
	same(t, "still busy", p.attribute(key, "aria-busy"), "true")
	p.setFocus(key)
	p.release("installPlugin", 1)
	p.forward(time.Second)
	p.focus("installed", "plugin:weather")
	same(t, "off", p.state(keyed("plugin:weather")), "false")
	same(t, "status", p.say(`.plugin:has([data-key="plugin:weather"]) .note`), "Installed, version 1.0.0. Turn it on to use it.")
}

func TestRemovalFromSettings(t *testing.T) {
	setup := getSetup(true)
	list := setup["state"].(object)["plugins"].([]object)
	p := open(t, screen{setup: setup})
	p.visitTab("settings", "Settings:plugins")
	for i, entry := range list {
		id := entry["id"].(string)
		key := "removePlugin:" + id
		p.setFocus(keyed(key))
		p.press("Enter", 0)
		p.forward(time.Second)
		last := "install it again."
		if i == 1 {
			last = "put it back."
		}
		d := p.say("dialog[open]")
		for _, line := range []string{"Remove " + entry["name"].(string) + "?", "Your buttons stay, but they do nothing until you " + last, "Commander keeps the plugin's own data.", "Cancel"} {
			if !strings.Contains(d, line) {
				t.Fatal(d, line)
			}
		}
		p.press("Escape", 0)
		p.forward(time.Second)
		p.focus("canceled", key)
		p.next("removePlugin", object{"wait": true, "change": object{"installed": list[i+1:]}})
		p.click(keyed(key))
		p.click(dialogGo)
		p.forward(time.Second)
		same(t, "removing", p.say(keyed(key)), "Removing")
		same(t, "busy", p.attribute(keyed(key), "aria-busy"), "true")
		p.release("removePlugin", 1)
		p.forward(time.Second)
		if i == 0 {
			p.focus("next", "removePlugin:"+list[1]["id"].(string))
		} else {
			p.focus("no plugins left", "checkPluginUpdates")
		}
	}
}

func TestPluginFolderErrors(t *testing.T) {
	p := open(t, screen{setup: getSetup(true)})
	p.visitTab("settings", "Settings:plugins")
	for _, a := range []struct{ call, id, text string }{
		{"installPlugin", "weather", "Could not install. The drive is full."},
		{"removePlugin", "lamp", "Could not remove. The folder is in use."},
	} {
		p.next(a.call, object{"error": a.text})
		key := keyed(a.call + ":" + a.id)
		p.click(key)
		if a.call == "removePlugin" {
			p.click(dialogGo)
		}
		p.forward(time.Second)
		p.pluginFact("one error", `Array.from(document.querySelectorAll("#main .note.error")).filter(n => n.textContent === `+text(t, a.text)+`).length === 1`)
		same(t, "under its button", p.say(".plugin:has("+key+") .note.error"), a.text)
	}
}

func TestLaterPluginAnswers(t *testing.T) {
	p := open(t, screen{setup: getSetup(true)})
	p.visitTab("settings", "Settings:plugins")
	p.next("installPlugin", object{"wait": true, "early": true, "error": "Could not install. The drive is full."})
	p.click(keyed("installPlugin:weather"))
	data := object{"checked": "later", "plugins": object{}, "available": []object{{"id": "different", "name": "Different", "version": "v2.0.0"}}}
	p.js("standIn.pluginUpdates("+text(t, data)+")", nil)
	p.forward(time.Second)
	p.release("installPlugin", 1)
	p.forward(time.Second)
	same(t, "the next tile", p.say(keyed("installPlugin:different")), "Install")
	p.pluginFact("late error ignored", `!document.querySelector(".get-plugins .error")`)
}

func TestUnfinishedPluginSwitch(t *testing.T) {
	setup := getSetup(true)
	first := setup["state"].(object)["plugins"].([]object)[0]
	first["unfinished"] = true
	first["on"] = false
	first["status"] = "An earlier update couldn't be finished. Restart Commander to try again."
	p := open(t, screen{setup: setup})
	p.visitTab("settings", "Settings:plugins")
	key := keyed("plugin:sc")
	same(t, "held", p.attribute(key, "aria-disabled"), "true")
	p.click(key)
	p.forward(time.Second)
	p.pluginFact("no switch call", `!standIn.calls.some(c => c.call === "setPlugin")`)
}

func TestWithdrawnInstallInSettings(t *testing.T) {
	p := open(t, screen{setup: getSetup(true)})
	p.visitTab("settings", "Settings:plugins")
	message := "Could not install. That version isn't on offer anymore."
	p.next("installPlugin", object{"wait": true, "error": message})
	p.click(keyed("installPlugin:weather"))
	data := object{"checked": "later", "plugins": object{}, "available": []object{{"id": "weather", "name": "Weather", "error": message}}}
	p.js("standIn.pluginUpdates("+text(t, data)+")", nil)
	p.release("installPlugin", 1)
	p.forward(time.Second)
	same(t, "error", p.say(".get-plugins .note.error"), message)
	p.pluginFact("name without install", `document.querySelector(".get-plugins .plugin-name").textContent === "Weather" && !document.querySelector('[data-key="installPlugin:weather"]')`)
}

func TestSwitchErrorsAfterRemoval(t *testing.T) {
	setup := getSetup(true)
	list := setup["state"].(object)["plugins"].([]object)
	p := open(t, screen{setup: setup})
	p.visitTab("settings", "Settings:plugins")
	key := keyed("plugin:sc")
	for _, late := range []bool{false, true} {
		p.next("setPlugin", object{"error": "setPlugin: the drive is full", "wait": late})
		p.click(key)
		p.forward(time.Second)
		if !late && !strings.Contains(p.say(".plugin:has("+key+") .error"), "drive is full") {
			t.Fatal("missing switch error")
		}
		p.pluginsNow(list[1])
		p.pluginsNow(list...)
		if late {
			p.release("setPlugin", 1)
			p.forward(time.Second)
		}
		p.pluginFact("new copy without a switch error", `!document.querySelector('.plugin:has([data-key="plugin:sc"]) .error')`)
	}
	p.next("setPlugin", object{"wait": true, "early": true})
	p.click(key)
	p.forward(time.Second)
	p.pluginsNow(list[1])
	p.pluginsNow(list...)
	p.release("setPlugin", 1)
	p.forward(time.Second)
	same(t, "late success ignored", p.state(key), "true")
}
