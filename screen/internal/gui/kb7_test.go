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
var kb7ModuleTexts = map[string]string{
	"Commander stops using it, and ":                                                                                             "settings/devices.js",
	"No devices are turned on in Commander. Turn one on in Settings.":                                                            "app.js",
	"No devices connected yet. Devices show up here when you connect them.":                                                      "app.js",
	"When you change the profile on the device you choose here, Commander switches your other devices to the same game profile.": "settings/switching.js",
	"None of the devices turned on in Commander has its own profiles.":                                                           "settings/switching.js",
}

// TestKB7ModuleTexts: each of the texts is in its script once and in no
// other, and the explanation that named the KB7 is gone.
func TestKB7ModuleTexts(t *testing.T) {
	for text, home := range kb7ModuleTexts {
		if n := literals(t, home, text); n != 1 {
			t.Errorf("%s says %q %d times, want once", home, text, n)
		}
		saidOnlyIn(t, home, text)
	}
	for _, name := range textPages {
		if strings.Contains(page(t, name), "When you change the profile on the KB7") {
			t.Errorf("%s names the KB7 in the explanation of the device to follow", name)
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
		`return deviceRow(id, deviceName(id), markOf(id));`,
		"    if (stateNow() && devices.length === 0) {\n      kids.push(el(\"p\", \"nav-note\", everyDeviceOff() ? NO_DEVICES_ON : NO_DEVICES_FOUND));",
		// Its page, and the page the window falls back to.
		"} else if (page === \"kb7\" && listed(\"kb7\")) {\n      out = kb7Page();",
		// Settings as the page fallen back to opens on the tab Devices.
		"app.page = homePage();\n    if (app.page === \"settings\") {\n      settingsPage.open(\"devices\");\n    }",
		"goHome();\n      renderMain();\n      return;",
		"var rows = sidebarDevices.shown();\n    return rows.indexOf(\"kb7\") >= 0 ? \"kb7\" : rows[0] || \"settings\";",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// The status at the top: the game profile alone.
	onceIn(t, "status.js", "} else if (!listed(\"kb7\")) {", `text = str(act.name) || str((st.desktop || {}).name) || "Desktop";`)
	told := inCreate(t, "state.js")
	for _, want := range []string{
		// Every device off is read from the modules, not from an empty
		// sidebar.
		"var list = state() && Array.isArray(state().modules) ? state().modules : [];\n    return list.length > 0 && list.every(function (m) {\n      return !(m && m.on);",
		// The KB7 is a module now, and still not drawn as one.
		`return (id === "kb7" || moduleOf(id)) && listed(id);`,
		// The button targets.
		"var onKB7 = str((state() || {}).loadError) ? [] : profiles().map(",
		"return shownDevices().filter(function (id) {\n      return id === \"kb7\" ? onKB7.length > 0 : moduleOf(id).buttons;",
	} {
		if !strings.Contains(told, want) {
			t.Errorf("state.js lacks %s", want)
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
		"devSec.node.hidden = holders.length === 0 && rows.length === 0;",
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
	app, told := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n"), inCreate(t, "state.js")
	for _, want := range []string{
		"var a = state() && state().activeGame;",
		"var f = follower();\n    var name = f ? str(f.name) : \"\";",
	} {
		if !strings.Contains(told, want) {
			t.Errorf("state.js lacks %s", want)
		}
	}
	if !strings.Contains(app, "var onDesktop = !!follower() && active < 0;") {
		t.Error("app.js lacks the line for Desktop")
	}
	if n := strings.Count(told, "state().activeGame"); n != 1 || strings.Contains(app, "stateNow().activeGame") {
		t.Errorf("state.js reads the state's activeGame in %d places, want one, and app.js in none", n)
	}
	if strings.Contains(sidebarFunc(t, told, "activeGame"), "keyboard()") {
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
	js := inCreate(t, "settings/devices.js")
	for _, want := range []string{
		"if (m.on && m.id === \"kb7\") {\n          requests.clearNote(key);\n          render();\n          askDevice(m, sw);\n          return;\n        }\n        setDevice(m, !m.on);",
		"setNote(key, str(res.error), true);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings/devices.js lacks %s", want)
		}
	}
}

// TestKB7SwitchOffDialog: the question before the KB7 is switched off is
// the ask dialog over the window, not a block under the switch: its first
// sentence is the title, the one after it the body. The KB7 stays on until
// Turn off, and the focus goes back to the switch when the dialog
// closes, also when a redraw replaced the switch meanwhile.
func TestKB7SwitchOffDialog(t *testing.T) {
	js := inCreate(t, "settings/devices.js")
	for _, want := range []string{
		`return "Turn off " + deviceInSentence("kb7") + " in Commander?";`,
		`return "Commander stops using it, and " + deviceInSentence(id) + " goes back to the lighting stored on it.";`,
		"deviceAskDlg = api.askDialog(el);",
		"deviceAskDlg.open(kb7OffQuestion(), \"Turn off\", back, function () {\n      setDevice(m, false);\n    }, offQuestionMore(m.id));",
		`deviceAskKey = str(back.getAttribute("data-key"));`,
		"deviceAskDlg.node.addEventListener(\"close\", function () {\n        var key = deviceAskKey;\n        deviceAskKey = \"\";",
		"var now = key ? document.querySelector('[data-key=\"' + key.replace(/[\"\\\\]/g, \"\") + '\"]') : null;\n        if (now && document.activeElement !== now) {\n          now.focus();\n        }",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings/devices.js lacks %s", want)
		}
	}
	app := page(t, "app.js")
	for _, gone := range []string{"deviceAsk:", "app.deviceAsk"} {
		if strings.Contains(app, gone) || strings.Contains(js, gone) {
			t.Errorf("the window still asks under the KB7's switch: %s", gone)
		}
	}
}

// TestFollowLineWithoutADevice: "Follow the profile of" stays on the
// Settings page whatever is switched on, with the other line under it while
// None is the one choice.
func TestFollowLineWithoutADevice(t *testing.T) {
	onceIn(t, "settings/page.js", "games: [switching.card(s)],")
	onceIn(t, "settings/switching.js", `f.appendChild(el("p", "note", devices.length > 0 ? FOLLOW_EXPLAINED : FOLLOW_NO_DEVICE));`)
}

// TestNavNoteIsStyled keeps the sidebar's line a style of its own.
func TestNavNoteIsStyled(t *testing.T) {
	if !strings.Contains(page(t, "app.css"), ".nav-note {") {
		t.Error("app.css lacks .nav-note")
	}
}
