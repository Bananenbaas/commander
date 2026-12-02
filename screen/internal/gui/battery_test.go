// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// TestBatterySettingTexts keeps the texts of the setting "Battery in the
// notification area" as the owner approved them
// (docs/design/battery-in-tray.md), each written once.
func TestBatterySettingTexts(t *testing.T) {
	for _, text := range []string{
		"Battery in the notification area",
		"Shows a battery icon next to Commander's icon. Point at it for the exact level.",
	} {
		if got := literals(t, "app.js", text); got != 1 {
			t.Errorf("app.js has the text %q %d times, want 1", text, got)
		}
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
		`[d.id, d.name]`,
		`saveSetting("batteryTray", { batteryTray: o[0] });`,
		`el("h2", "", BATTERY_HEADING)`,
		`noteLine("batteryTray")`,
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("batterySection lacks %s", want)
		}
	}
	if !strings.Contains(app, `batteryTray: "Could not save",`) {
		t.Error("app.js has no lead for the battery setting's errors")
	}
	page := regexp.MustCompile(`(?s)\n  function settingsPage\(\) \{\n.*?\n  \}\n`).FindString(app)
	theme, battery, plugins := strings.Index(page, `noteLine("theme")`), strings.Index(page, `batterySection(s)`), strings.Index(page, `pluginsSection()`)
	if theme < 0 || battery < theme || plugins < battery {
		t.Errorf("Settings page order: theme %d, battery %d, plugins %d; want them in that order", theme, battery, plugins)
	}
}
