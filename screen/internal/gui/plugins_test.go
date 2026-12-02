// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// The texts of plugins, as the owner approved them in
// docs/design/plugins.md, by the page that shows them. The status texts
// and "<plugin> is off." come from Commander (package plugin).
var pluginTexts = map[string][]string{
	"app.js": {
		"Plugins",
		`No plugins found. A plugin is a folder in plugins\ in the configuration folder.`,
		"On", "Off",
		`Switch on the plugin "`,
		`"? It is a program that runs on this PC with your rights, started by Commander. Only switch on plugins you trust.`,
		"Switch on", "Cancel",
	},
	"buttons.js": {
		"Shows", "Title", "Plugin value",
		"Plugin", "Value", "Text",
		"{value} is replaced by the plugin's value.",
		// The step and its two fields, named for each step as the other
		// steps' fields are.
		"Plugin action", "Plugin, step ", "Action, step ",
	},
}

// TestPluginTexts: the pages say the approved texts, and the parts made
// for plugins say nothing else (texts they share with the rest of the page
// excepted, as listed).
func TestPluginTexts(t *testing.T) {
	for file, texts := range pluginTexts {
		has := map[string]bool{}
		for _, lit := range jsStrings(t, file, page(t, file)) {
			has[lit] = true
		}
		for _, want := range texts {
			if !has[want] {
				t.Errorf("%s lacks %q", file, want)
			}
		}
	}
	allowed := map[string]bool{
		"Could not save": true, // the lead of an error under a switch, as in General
		"Choose":         true, // the first line of the list of signals, as of every list of the lighting
	}
	for _, list := range pluginTexts {
		for _, s := range list {
			allowed[s] = true
		}
	}
	for _, part := range []struct{ file, from, to string }{
		{"app.js", "// plugins are the plugins Commander found", "function settingsPage() {"},
		{"buttons.js", "// What the button shows: its title, or a value of a plugin", "// Where the title is, its size and its font"},
		{"lightadv.js", "// signalPicker lists the signals of the plugins", "window.CommanderLightAdvanced ="},
	} {
		src := page(t, part.file)
		a, b := strings.Index(src, part.from), strings.Index(src, part.to)
		if a < 0 || b < a {
			t.Fatalf("%s lacks %q before %q", part.file, part.from, part.to)
		}
		for _, lit := range jsStrings(t, part.file, src[a:b]) {
			if isText(lit) && !allowed[lit] {
				t.Errorf("%s says %q, which is not an approved text", part.file, lit)
			}
		}
	}
}

// TestPluginsReachTheEditors: the KB7's and the DisplayPad's button editor
// and the lighting get the plugins of the state, only the DisplayPad's
// editor offers "Shows" (the KB7 shows no plugin values, the owner's
// decision of 2026-12-02) while both offer the Plugin action step, and the
// question is asked before switching a plugin on the first time only.
func TestPluginsReachTheEditors(t *testing.T) {
	for file, wants := range map[string][]string{
		"app.js": {
			"atRest: atRest, targets: buttonTargets, plugins: plugins",
			"atRest: atRest, plugins: plugins",
			"plugins: plugins\n",
			"if (!p.on && !p.asked) {",
			"setPlugin(p, true, true);",
			`call("plugins")`,
		},
		"displaypad.js": {"plugins: api.plugins,", "pluginValues: true,"},
		"lighting.js":   {"plugins: api.plugins,", `A.signalPicker(el, "Name", api.plugins,`},
		"lightadv.js":   {`o.value = str(p.id) + "." + str(s.id);`, "g.label = str(p.name) || str(p.id);"},
		"buttons.js": {
			`["plugin", "Plugin action"]`,
			"if (steps.length === 0 && !b.state && !b.plugin) {",
			"look.plugin = str(b.plugin);",
			"box: pictureBox(0, 0), rim: 0, newTitle: null, pluginValues: false",
			"pluginValues: d.pluginValues === true",
			"var on = dev.pluginValues && !!str(b.plugin);",
			"showsBox.hidden = !dev.pluginValues || (!on && plugins().length === 0);",
		},
	} {
		src := strings.ReplaceAll(page(t, file), "\r\n", "\n")
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %s", file, want)
			}
		}
	}
}
