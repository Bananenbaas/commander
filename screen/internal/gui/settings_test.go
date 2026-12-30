// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// inCreate is the script name with two spaces less before each line: the
// functions inside its create then stand as those of app.js do.
func inCreate(t *testing.T, name string) string {
	t.Helper()
	return strings.ReplaceAll(strings.ReplaceAll(page(t, name), "\r\n", "\n"), "\n  ", "\n")
}

// settingsPageSource is the function settingsPage of app.js.
func settingsPageSource(t *testing.T, app string) string {
	t.Helper()
	fn := regexp.MustCompile(`(?s)\n  function settingsPage\(\) \{\n.*?\n  \}\n`).FindString(app)
	if fn == "" {
		t.Fatal("app.js has no function settingsPage()")
	}
	return fn
}

// TestSettingsGrid keeps the cards of a Settings tab as
// docs/design/window-redesign.md has them built: in rows in the order of
// the tab, General and Theme beside each other, the other cards over the
// full width.
func TestSettingsGrid(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`var general = el("section", "section half");`,
		`var look = el("section", "section half");`,
		"var panel = settingsGrid(blocks[app.settingsTab]);",
		"function settingsGrid(cards) {",
		`if (!c.classList.contains("half")) {`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if n := strings.Count(app, `el("section", "section half")`); n != 4 {
		t.Errorf("app.js has %d short cards, want 4: General, Theme, the battery, Switching game profiles", n)
	}
	if n := strings.Count(app, `el("section", "section cols")`); n != 1 {
		t.Errorf("app.js has %d cards with columns, want 1: Devices", n)
	}
	if n := strings.Count(page(t, "settings/plugins.js"), `el("section", "section cols")`); n != 1 {
		t.Errorf("settings/plugins.js has %d cards with columns, want 1: Plugins", n)
	}
	css := page(t, "app.css")
	for _, want := range []string{
		".sgrid {",
		".sgrid .section {",
		"grid-template-columns: repeat(auto-fit, minmax(340px, 1fr));",
		".sgrid .cols > .card {",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestSettingsTabs keeps the five tabs of the Settings page, their names
// and their order, and the cards of each: every card of the page on one
// tab, once.
func TestSettingsTabs(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	tabs := `  var SETTINGS_TABS = [
    { id: "general", label: "General" },
    { id: "devices", label: "Devices" },
    { id: "games", label: "Game profiles" },
    { id: "plugins", label: "Plugins" },
    { id: "files", label: "Logging and files" }
  ];
`
	if !strings.Contains(app, tabs) {
		t.Errorf("app.js lacks the Settings tabs in this order:\n%s", tabs)
	}
	fn := settingsPageSource(t, app)
	blocks := `    var blocks = {
      general: [general, look, batterySection(s)],
      devices: [devices, devices && sidebarDevices.section(el, toggle)],
      games: [switchingSection(s)],
      plugins: pluginCards.cards(),
      files: [files]
    };
`
	if !strings.Contains(fn, blocks) {
		t.Errorf("settingsPage lacks the cards of each tab:\n%s", blocks)
	}
	// Each card of the page is made once, with its heading.
	for _, heading := range []string{
		`.appendChild(el("h2", "", "General")`,
		`.appendChild(el("h2", "", "Theme")`,
		`.appendChild(el("h2", "", BATTERY_HEADING)`,
		`.appendChild(el("h2", "", "Devices")`,
		`.appendChild(el("h2", "", "Switching game profiles")`,
		`.appendChild(el("h2", "", "Plugins")`,
		`.appendChild(el("h2", "", "Files")`,
	} {
		if n := strings.Count(app+page(t, "settings/plugins.js"), heading); n != 1 {
			t.Errorf("Settings has %s %d times, want 1", heading, n)
		}
	}
	for _, card := range []string{"batterySection(s)", "devicesSection()", "switchingSection(s)", "pluginCards.cards()"} {
		if n := strings.Count(fn, card); n != 1 {
			t.Errorf("settingsPage calls %s %d times, want 1", card, n)
		}
	}
	if !strings.Contains(app, `var BATTERY_HEADING = "System tray";`) {
		t.Error(`app.js lacks the heading "System tray"`)
	}
	// The place of Commander's icon has one name in what the window says:
	// "system tray", never "tray" alone or "notification area".
	alone := regexp.MustCompile(`(?i)notification area|(^|[^m] )tray\b`)
	for _, name := range textPages {
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		for _, lit := range jsStrings(t, name, strings.ReplaceAll(page(t, name), "\r\n", "\n")) {
			if alone.MatchString(lit) {
				t.Errorf("%s says %q", name, lit)
			}
		}
	}
	// The open tab is the page's own: kept in app, never saved.
	if !strings.Contains(app, `settingsTab: "general", // the tab of the Settings page that shows`) {
		t.Error("app.js does not keep the open Settings tab in app")
	}
	if strings.Count(app, "settingsTab:") != 1 || strings.Contains(app, "settingsTab: app.settingsTab") {
		t.Error("app.js sends the open Settings tab to Commander")
	}
}

// TestSettingsTabsAreTheDevicePagesTabs: the row of tabs on the Settings
// page is the one the device pages use (tabBar, as the G703's and the
// DisplayPad's), and its panel is marked as theirs.
func TestSettingsTabsAreTheDevicePagesTabs(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	fn := settingsPageSource(t, app)
	for _, want := range []string{
		`out.push(tabBar("Settings", shown, app.settingsTab, function (id) {`,
		`panel.classList.add("tabpanel");`,
		`panel.id = "tabpanel-Settings";`,
		`panel.setAttribute("role", "tabpanel");`,
		`panel.setAttribute("aria-labelledby", "tab-Settings-" + app.settingsTab);`,
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("settingsPage lacks %s", want)
		}
	}
	// No row of tabs of its own.
	for _, own := range []string{`"tablist"`, `"role", "tab"`, `el("button", "tab"`, "ArrowRight"} {
		if strings.Contains(fn, own) {
			t.Errorf("settingsPage makes tabs of its own: %s", own)
		}
	}
	for _, file := range []string{"mouse.js", "displaypad.js"} {
		if !strings.Contains(page(t, file), "api.tabBar(DEVICE, tabs, pg.tab,") {
			t.Errorf("%s no longer uses tabBar: the Settings tabs and the device tabs must stay one form", file)
		}
	}
}
