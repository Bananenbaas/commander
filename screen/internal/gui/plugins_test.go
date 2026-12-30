// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

// The texts of plugins, as approved in docs/design/plugins.md, by the page that shows them. The status texts
// and "<plugin> is off." come from Commander (package plugin).
var pluginTexts = map[string][]string{
	"settings/plugins.js": {
		"Plugins",
		`No plugins yet. Get one below, or put a plugin's folder in the plugins folder of your configuration folder.`,
		"On", "Off",
		`Turn on the plugin "`,
		`"?`,
		"The plugin's files changed since you turned it on.",
		`Commander will run this program with the same access to this PC that you have. Only turn on plugins you trust.`,
		"Turn on",
	},
	"games.js":         {"Cancel"},
	"buttons/words.js": {"Plugin", "{value} is replaced by the plugin's value.", "Plugin action"},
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
		"Could not turn on the plugin":  true,
		"Could not turn off the plugin": true,
		"Choose":                        true, // the first line of the list of signals, as of every list of the lighting
	}
	for _, list := range pluginTexts {
		for _, s := range list {
			allowed[s] = true
		}
	}
	for _, part := range []struct{ file, from, to string }{
		{"app.js", "function receivePlugins(", "var settingsPage = "},
		{"state.js", "function plugins() {", "function progress() {"},
		{"settings/plugins.js", "(function () {", "window.CommanderSettingsPlugins ="},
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

// TestPluginTileSaysTheStatus: a plugin's tile shows the status Commander
// gives in one note as it is, so a plugin whose files changed reads the
// text of package plugin, which the window does not hold a copy of.
func TestPluginTileSaysTheStatus(t *testing.T) {
	app, js := page(t, "app.js"), page(t, "settings/plugins.js")
	updates := page(t, "pluginupdates.js")
	if !strings.Contains(app, `pluginUpdates: window.CommanderPluginUpdates,`) || !strings.Contains(js, `api.pluginUpdates.status(f, p, api.state().pluginUpdates, el)`) || !strings.Contains(updates, `field.appendChild(el("p", "note", words));`) {
		t.Error("the plugin tile does not show its status in a note")
	}
	if n := strings.Count(updates, "p.status"); n != 1 {
		t.Errorf("pluginupdates.js reads p.status %d times, want once: as it is, in the note", n)
	}
	if strings.Contains(app, plugin.StatusChanged) || strings.Contains(js, plugin.StatusChanged) {
		t.Errorf("app.js or settings/plugins.js holds its own copy of %q", plugin.StatusChanged)
	}
	if plugin.StatusChanged != "Off. The plugin's files changed since you turned it on. Turn it on again if you trust the new files." {
		t.Errorf("the tile of a plugin whose files changed says %q", plugin.StatusChanged)
	}
}

// TestPluginsReachTheEditors: the KB7's and the DisplayPad's Buttons page
// and the lighting get the plugins of the state, only the DisplayPad's
// buttons can show a plugin's value (the KB7 shows none, decided on
// 2026-12-02), and Commander says
// whether the question is asked before a plugin is switched on.
func TestPluginsReachTheEditors(t *testing.T) {
	for file, wants := range map[string][]string{
		"app.js": {
			"state: stateNow, plugins: plugins, targets: buttonTargets, games: gameProfileNames,",
			"plugins: plugins, receivePlugins: receivePlugins,",
		},
		"kb7tabs.js": {
			"atRest: atRest, targets: o.targets, plugins: plugins",
			"atRest: atRest, plugins: plugins, names: NAMES\n",
		},
		"settings/page.js": {`api.requests.run("plugins", "plugins", undefined, function (res) {`},
		"settings/plugins.js": {
			`setPlugin(p.id, !p.on, "");`,
			"if (res && res.question) {\n          askPlugin(id, res.question);\n        }",
			"setPlugin(id, true, str(question.files));",
		},
		"displaypad.js": {"plugins: api.plugins,", "can: { value: true }"},
		"kb7buttons.js": {"can: { value: false }"},
		"lighting.js":   {"plugins: api.plugins,", `A.signalPicker(el, "Name", api.plugins,`},
		"lightadv.js":   {`o.value = str(p.id) + "." + str(s.id);`, "g.label = str(p.name) || str(p.id);"},
	} {
		src := strings.ReplaceAll(page(t, file), "\r\n", "\n")
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %s", file, want)
			}
		}
	}
}

// TestPluginQuestionDialog: the question before a plugin is switched on is
// the ask dialog over the window (the work dialog's look), not a block in
// the plugin's tile: its first sentence is the title, the two after it the
// body that describes the dialog, after a sentence that says the files
// changed when they did. The switch stays off until Turn on, and
// the focus goes back to the switch when the dialog closes.
func TestPluginQuestionDialog(t *testing.T) {
	js := inCreate(t, "settings/plugins.js")
	for _, want := range []string{
		"return \"Turn on the plugin \\\"\" + name + \"\\\"?\";",
		"pluginAskDlg = api.askDialog(el);",
		"pluginAskDlg.open(pluginQuestion(name), \"Turn on\", back, function () {\n      setPlugin(id, true, str(question.files));\n    }, [question.changed === true ? PLUGIN_CHANGED : \"\", PLUGIN_QUESTION_MORE]);",
		`sw.setAttribute("aria-checked", p.on ? "true" : "false");`,
		"if (pluginAskDlg && pluginAskDlg.isOpen()) {\n      pluginAsks.push({ id: id, question: question });\n      return;\n    }",
		"while (pluginAsks.length > 0 && !pluginAskDlg.isOpen()) {",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings/plugins.js lacks %s", want)
		}
	}
	app := page(t, "app.js")
	if !strings.Contains(app, "askDialog: function (by) { return window.CommanderGames.askDialog(by); }") {
		t.Error("app.js does not give Settings the ask dialog")
	}
	for _, gone := range []string{"pluginAsk:", "app.pluginAsk"} {
		if strings.Contains(app, gone) || strings.Contains(js, gone) {
			t.Errorf("the plugin's tile still asks: %s", gone)
		}
	}
	games := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	dlg := games[strings.Index(games, "function createAskDialog(el) {"):]
	dlg = dlg[:strings.Index(dlg, "\n  }\n")]
	for _, want := range []string{
		`var body = el("p", "work-note");`,
		"body.hidden = !more;",
		`dlg.setAttribute("aria-describedby", body.id);`,
		`dlg.removeAttribute("aria-describedby");`,
		"dlg.appendChild(question);\n    dlg.appendChild(body);\n    dlg.appendChild(row);",
	} {
		if !strings.Contains(dlg, want) {
			t.Errorf("the ask dialog lacks %s", want)
		}
	}
	if !strings.Contains(games, "askDialog: createAskDialog") {
		t.Error("games.js does not offer the ask dialog to the window")
	}
}

// TestPluginQuestionFocusAfterRedraw: a redraw while the question is open
// replaces the switch, so on close the focus goes to the switch with the
// same data-key that is in the page then, and to nothing when there is none.
func TestPluginQuestionFocusAfterRedraw(t *testing.T) {
	js := inCreate(t, "settings/plugins.js")
	for _, want := range []string{
		`pluginAskKey = str(back.getAttribute("data-key"));`,
		"pluginAskDlg.node.addEventListener(\"close\", function () {\n        var key = pluginAskKey;\n        pluginAskKey = \"\";",
		"var now = key ? document.querySelector('[data-key=\"' + key.replace(/[\"\\\\]/g, \"\") + '\"]') : null;\n        if (now && document.activeElement !== now) {\n          now.focus();\n        }",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings/plugins.js lacks %s", want)
		}
	}
}
