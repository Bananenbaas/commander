// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// kb7ModuleTexts are the window's texts of the KB7 as a device that can be
// switched off, as docs/design/device-modules.md has them (approved on
// 2026-12-02 and 2026-12-05). The switch's label, the line under it and the
// refusals come with the state and the setDevice answer.
var kb7ModuleTexts = []string{
	"Commander stops using it, and ",
	"No devices are turned on in Commander. Turn one on in Settings.",
	"No devices connected yet. Devices show up here when you connect them.",
	"When you change the profile on the device you choose here, Commander switches your other devices to the same game profile.",
	"None of the devices turned on in Commander has its own profiles.",
}

// TestKB7ModuleTexts: each of the texts is in app.js once, and the
// explanation that named the KB7 is gone.
func TestKB7ModuleTexts(t *testing.T) {
	count := map[string]int{}
	for _, lit := range jsStrings(t, "app.js", page(t, "app.js")) {
		count[lit]++
	}
	for _, want := range kb7ModuleTexts {
		if count[want] != 1 {
			t.Errorf("app.js says %q %d times, want once", want, count[want])
		}
	}
	saidOnlyIn(t, "app.js", "When you change the profile on the device you choose here,")
	for _, name := range textPages {
		src := page(t, name)
		if strings.Contains(src, "When you change the profile on the KB7") {
			t.Errorf("%s names the KB7 in the explanation of the device to follow", name)
		}
		if name == "app.js" {
			continue
		}
		for _, text := range kb7ModuleTexts {
			if strings.Contains(src, text) {
				t.Errorf("%s says %q as well", name, text)
			}
		}
	}
}

// TestKB7ShowsOnlyWhileListed: the window draws the KB7 from the state's
// devices, as every other device: its sidebar item, its page, its place
// among the button targets and its row on a game profile's page.
func TestKB7ShowsOnlyWhileListed(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		// The sidebar: the KB7's row, inside the condition,
		// and a line while it lists no device at all.
		"    if (listed(\"kb7\")) {\n      kids.push(deviceRow(\"kb7\", deviceName(\"kb7\"), kb7Mark()));",
		"    } else if (app.state && others.length === 0) {\n      kids.push(el(\"p\", \"nav-note\", everyDeviceOff() ? NO_DEVICES_ON : NO_DEVICES_FOUND));",
		// Every device off is read from the modules, not from an empty
		// sidebar.
		"var list = app.state && Array.isArray(app.state.modules) ? app.state.modules : [];\n    return list.length > 0 && list.every(function (m) {\n      return !(m && m.on);",
		// The KB7 is a module now, and still not drawn as one.
		`return d && str(d.id) !== "kb7" && moduleOf(str(d.id)) && listed(str(d.id));`,
		// Its page, and the page the window falls back to.
		"} else if (page === \"kb7\" && listed(\"kb7\")) {\n      out = kb7Page();",
		// Settings as the page fallen back to opens on the tab Devices.
		"app.page = homePage();\n      if (app.page === \"settings\") {",
		"app.settingsTab = \"devices\";\n      }\n      renderMain();\n      return;",
		"if (listed(\"kb7\")) {\n      return \"kb7\";\n    }\n    var list = moduleDevices();\n    return list.length > 0 ? str(list[0].id) : \"settings\";",
		// The button targets.
		`if (listed("kb7") && !str(st.loadError) && profiles().length > 0) {`,
		// The status at the top: the game profile alone.
		"} else if (!listed(\"kb7\")) {",
		`text = str(act.name) || str((st.desktop || {}).name) || "Desktop";`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// The KB7's page comes before the device modules' pages, which would
	// take it for one of theirs.
	if strings.Index(app, `} else if (page === "kb7" && listed("kb7")) {`) > strings.Index(app, "} else if (moduleOf(page) && listed(page)) {") {
		t.Error("app.js routes the KB7's page after the device modules' pages")
	}
	if strings.Contains(app, `app.page = "kb7";`+"\n      out = kb7Page();") {
		t.Error("app.js still falls back to the KB7's page whatever the state")
	}

	games := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		// Without the KB7 in the window Commander answers no places, so the
		// page has no row for it.
		"placeRows.hidden = list.length === 0;",
		"devSec.node.hidden = holders === 0 && rows.length === 0;",
		// The KB7 profile a game profile names goes back as it came.
		"id: ed.id, version: str(ed.saved.version), name: sent.name, shortName: sent.shortName, program: sent.program, kb7: sent.kb7",
		`kb7: res && typeof res.kb7 === "number" ? res.kb7 : null`,
	} {
		if !strings.Contains(games, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
}

// TestActiveGameComesWithTheState: the window takes the active game profile
// from the state's activeGame and does not choose the device itself.
func TestActiveGameComesWithTheState(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		"var a = app.state && app.state.activeGame;",
		"var f = follower();\n    var name = f ? str(f.name) : \"\";",
		"var onDesktop = !!follower() && active < 0;",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if n := strings.Count(app, "app.state.activeGame"); n != 1 {
		t.Errorf("app.js reads the state's activeGame in %d places, want one", n)
	}
	a, b := strings.Index(app, "function activeGame() {"), strings.Index(app, "// plainError turns an error")
	if a < 0 || b < a {
		t.Fatal("app.js lacks activeGame before plainError")
	}
	if strings.Contains(app[a:b], "keyboard()") {
		t.Error("activeGame still asks the keyboard")
	}
	if strings.Contains(app, "keyboard().connected && active < 0") {
		t.Error("the sidebar still takes Desktop's line from the keyboard")
	}
}

// TestKB7SwitchOffIsAsked: switching the KB7 off asks first, and only the
// question's own button switches it off; the other devices have no
// question, and a refusal shows under the switch as every answer's error.
func TestKB7SwitchOffIsAsked(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		"if (m.on && m.id === \"kb7\") {\n          delete app.notes[key];\n          render();\n          askDevice(m, sw);\n          return;\n        }\n        setDevice(m, !m.on);",
		"setNote(key, str(res.error), true);",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
}

// TestKB7SwitchOffDialog: the question before the KB7 is switched off is
// the ask dialog over the window, not a block under the switch: its first
// sentence is the title, the one after it the body. The KB7 stays on until
// Turn off, and the focus goes back to the switch when the dialog
// closes, also when a redraw replaced the switch meanwhile.
func TestKB7SwitchOffDialog(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`return "Turn off " + deviceInSentence("kb7") + " in Commander?";`,
		`return "Commander stops using it, and " + deviceInSentence(id) + " goes back to the lighting stored on it.";`,
		"deviceAskDlg = window.CommanderGames.askDialog(el);",
		"deviceAskDlg.open(kb7OffQuestion(), \"Turn off\", back, function () {\n      setDevice(m, false);\n    }, offQuestionMore(m.id));",
		`deviceAskKey = str(back.getAttribute("data-key"));`,
		"deviceAskDlg.node.addEventListener(\"close\", function () {\n        var key = deviceAskKey;\n        deviceAskKey = \"\";",
		"var now = key ? document.querySelector('[data-key=\"' + key.replace(/[\"\\\\]/g, \"\") + '\"]') : null;\n        if (now && document.activeElement !== now) {\n          now.focus();\n        }",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	for _, gone := range []string{"deviceAsk:", "app.deviceAsk"} {
		if strings.Contains(app, gone) {
			t.Errorf("app.js still asks under the KB7's switch: %s", gone)
		}
	}
}

// TestFollowLineWithoutADevice: "Follow the profile of" stays on the
// Settings page whatever is switched on, with the other line under it while
// None is the one choice.
func TestFollowLineWithoutADevice(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		"games: [switchingSection(s)],",
		`f.appendChild(el("p", "note", devices.length > 0 ? FOLLOW_EXPLAINED : FOLLOW_NO_DEVICE));`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
}

// TestNavNoteIsStyled keeps the sidebar's line a style of its own.
func TestNavNoteIsStyled(t *testing.T) {
	if !strings.Contains(page(t, "app.css"), ".nav-note {") {
		t.Error("app.css lacks .nav-note")
	}
}
