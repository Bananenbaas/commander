// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// devicesTexts are the texts of the Settings section "Devices", as
// docs/design/device-modules.md has them, approved on 2026-12-02. The
// switch's label is the device's name as the sidebar shows it, and the line
// under a switch that is on is the device page's lead line, which names the
// product; both come with the state. The line under a switch that is off
// names the device as a sentence does: "the G703", "My board".
var devicesTexts = []string{
	`el("h2", "", "Devices")`,
	`"Commander only looks for the devices you turn on here. If you turn a device off here, you won't see it anywhere else in this window."`,
	`"Turned off. Commander doesn't look for " + deviceInSentence(id) + "."`,
	`m.on ? "On" : "Off"`,
	`m.on ? str(m.lead) : switchedOffLine(m.id)`,
	`var name = deviceName(m.id);`,
	`sw.setAttribute("aria-label", name);`,
	`var label = el("span", "plugin-name device-name", name);`,
	`label.title = name;`,
}

func TestDevicesSectionTexts(t *testing.T) {
	js := page(t, "settings/devices.js")
	for _, want := range append(append([]string{}, devicesTexts...), `return "Turn off " + deviceInSentence("kb7") + " in Commander?";`) {
		if !strings.Contains(js, want) {
			t.Errorf("settings/devices.js lacks %s", want)
		}
	}
	// The section's code says nothing else; "Could not save" is the lead
	// of an error under a switch, as in General.
	allowed := map[string]bool{
		"Devices": true, "On": true, "Off": true, "Could not save": true,
		"Commander only looks for the devices you turn on here. If you turn a device off here, you won't see it anywhere else in this window.": true,
		"Turned off. Commander doesn't look for ": true,
		// The question before the KB7 is switched off, approved on
		// 2026-12-02 with its two buttons.
		"Turn off ": true, " in Commander?": true,
		"Commander stops using it, and ": true, " goes back to the lighting stored on it.": true,
		"Turn off": true, "Cancel": true,
	}
	for _, lit := range jsStrings(t, "settings/devices.js", js) {
		if isText(lit) && !allowed[lit] {
			t.Errorf("the Devices section says %q, which is not an approved text", lit)
		}
	}
}

// TestDeviceNamesInSettingsAreCut: a long name on a switch and in the
// battery choice stays on one line, is cut with an ellipsis and is shown in
// full on hover, as in the sidebar, with no fixed size.
func TestDeviceNamesInSettingsAreCut(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".field.plugin > .row:has(> .device-name) { flex-wrap: nowrap; }",
		".field.plugin > .row > .device-name {\n  flex: 0 1 auto;\n  min-width: 0;\n  overflow: hidden;\n  text-overflow: ellipsis;\n  white-space: nowrap;\n}",
		".field.plugin > .row:has(> .device-name) > .toggle { flex: none; }",
		".seg.names { max-width: 100%; }",
		".seg.names button {\n  min-width: 0;\n  max-width: 100%;\n  overflow: hidden;\n  text-overflow: ellipsis;\n  white-space: nowrap;\n}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestDevicesSectionIsWired: one switch per module of the state, which
// calls setDevice and shows its answer's error under the switch, and the
// section only while Commander has modules.
func TestDevicesSectionIsWired(t *testing.T) {
	js := inCreate(t, "settings/devices.js")
	for _, want := range []string{
		`run(key, "setDevice", { id: m.id, on: on }, function (res) {`,
		"setNote(key, str(res.error), true);",
		`var key = "device:" + m.id;`,
		"if (list.length === 0) {\n      return null;",
		"return { card: devicesSection, follow: followDeviceAsk };",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings/devices.js lacks %q", want)
		}
	}
	const both = "devices: [devices, devices && api.sidebarDevices.section(el, api.toggle)],"
	onceIn(t, "settings/page.js", "var devices = deviceCards.card();", both, "drawn: deviceCards.follow,")
	onceIn(t, "settings/page.js", "drawn: deviceCards.follow,")
	onceIn(t, "drawing.js", `ask("drawn");`)
	// On the tab Devices, which comes after General and before Game profiles.
	draw := page(t, "settings/page.js")
	at, general, games := strings.Index(draw, both), strings.Index(draw, "general: [general, look, generalCards.battery(s)],"), strings.Index(draw, "games: [switching.card(s)],")
	if general < 0 || at < general || games < at {
		t.Error("the Devices section is not on the tab between General and Game profiles")
	}
}
