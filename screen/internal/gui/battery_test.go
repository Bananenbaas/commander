// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// TestBatterySettingTexts keeps the texts of the setting "Battery" in the
// card "Notification area" as approved in docs/design/battery-in-tray.md,
// each written once.
func TestBatterySettingTexts(t *testing.T) {
	for _, text := range []string{
		"System tray",
		"Show it as",
		"Commander's icon",
		"Separate icon",
		"Commander's icon turns into a battery. If something is wrong, Commander's helmet icon comes back with a warning. Point to the icon to see the exact level.",
		"Shows a battery icon next to Commander's icon. Windows hides new icons behind the arrow at first, so drag it onto the taskbar once. Point to it to see the exact level.",
	} {
		if got := literals(t, "app.js", text); got != 1 {
			t.Errorf("app.js has the text %q %d times, want 1", text, got)
		}
	}
	// The label of the setting itself, over Off and the devices.
	if !strings.Contains(page(t, "app.js"), `var BATTERY_LABEL = "Battery";`) {
		t.Error("app.js lacks the label Battery")
	}
}

// TestBatterySettingIsWired keeps the setting on the Settings page after
// the theme: Off and the devices Commander offers, saved with saveSettings
// as batteryTray, with the lead of every other setting for its error.
func TestBatterySettingIsWired(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	fn := regexp.MustCompile(`(?s)\n  function batterySection\(s\) \{\n.*?\n  \}\n`).FindString(app)
	if fn == "" {
		t.Fatal("app.js has no function batterySection(s)")
	}
	for _, want := range []string{
		`s.batteryDevices`,
		`s.batteryTray`,
		`[["", "Off"]]`,
		// A device is named as the sidebar names it, in full on hover.
		`[d.id, moduleOf(d.id) ? deviceName(d.id) : d.name]`,
		`b.title = o[1];`,
		`el("div", "seg names")`,
		`saveSetting("batteryTray", { batteryTray: o[0] });`,
		`el("h2", "", BATTERY_HEADING)`,
		`card.appendChild(el("p", "label-caps", BATTERY_LABEL));`,
		`seg.setAttribute("aria-label", BATTERY_LABEL);`,
		`noteLine("batteryTray")`,
		// "Show it as" is there only while a device is chosen, Commander's
		// icon first, and saves under the same key.
		`if (chosen) {`,
		`s.batteryOwnIcon === true`,
		`[[false, "Commander's icon"], [true, "Separate icon"]]`,
		`saveSetting("batteryTray", { batteryOwnIcon: o[0] });`,
		`own ? BATTERY_OWN_NOTE : BATTERY_MAIN_NOTE`,
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("batterySection lacks %s", want)
		}
	}
	if !strings.Contains(app, `batteryTray: "Could not save",`) {
		t.Error("app.js has no lead for the battery setting's errors")
	}
	page := regexp.MustCompile(`(?s)\n  function settingsPage\(\) \{\n.*?\n  \}\n`).FindString(app)
	theme, battery, plugins := strings.Index(page, `noteLine("theme")`), strings.Index(page, `batterySection(s)`), strings.Index(page, `pluginCards.cards()`)
	if theme < 0 || battery < theme || plugins < battery {
		t.Errorf("Settings page order: theme %d, battery %d, plugins %d; want them in that order", theme, battery, plugins)
	}
}
