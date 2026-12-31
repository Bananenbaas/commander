// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// takenOut are the scripts whose code came out of app.js: what a test wants
// in no page by its list of scripts, it wants in none of these either.
var takenOut = []string{
	"frame.js", "marks.js", "devicemarks.js", "sidebar.js", "sidefoot.js", "status.js", "unsaved.js", "drawing.js", "pages.js", "kb7page.js", "kb7tabs.js", "mousepage.js", "modulepages.js", "gamepage.js", "missingfile.js", "pagenotices.js", "kb7saved.js", "requests.js", "settings/devices.js", "settings/folders.js", "settings/general.js", "settings/log.js", "settings/page.js",
	"settings/plugins.js", "settings/switch.js", "settings/switching.js", "state.js", "settingsstate.js", "updatestate.js", "tabs.js", "wording.js",
}

// inCreate is the script name with two spaces less before each line: the
// functions inside its create then stand as those of app.js do.
func inCreate(t *testing.T, name string) string {
	t.Helper()
	return strings.ReplaceAll(strings.ReplaceAll(page(t, name), "\r\n", "\n"), "\n  ", "\n")
}

// settingsPageSource is the function that draws the Settings page.
func settingsPageSource(t *testing.T) string {
	t.Helper()
	fn := regexp.MustCompile(`(?s)\n  function draw\(\) \{\n.*?\n  \}\n`).FindString(inCreate(t, "settings/page.js"))
	if fn == "" {
		t.Fatal("settings/page.js has no function draw()")
	}
	return fn
}

// settingsScripts are the scripts of the Settings page, one after the other.
func settingsScripts(t *testing.T) string {
	t.Helper()
	all := ""
	for _, name := range textPages {
		if strings.HasPrefix(name, "settings/") {
			all += page(t, name)
		}
	}
	return all
}

// TestSettingsGrid keeps the cards of a Settings tab as
// docs/design/window-redesign.md has them built: in rows in the order of
// the tab, General and Theme beside each other, the other cards over the
// full width.
func TestSettingsGrid(t *testing.T) {
	onceIn(t, "settings/general.js", `var general = el("section", "section half");`, `var look = el("section", "section half");`)
	onceIn(t, "settings/page.js",
		"var general = generalCards.general(s);",
		"var look = generalCards.theme(s);",
		"var panel = settingsGrid(blocks[openTab]);",
		"function settingsGrid(cards) {",
		`if (!c.classList.contains("half")) {`,
	)
	if n := strings.Count(settingsScripts(t), `el("section", "section half")`); n != 4 {
		t.Errorf("Settings has %d short cards, want 4: General, Theme, the battery, Switching game profiles", n)
	}
	if n := strings.Count(settingsScripts(t), `el("section", "section cols")`); n != 2 {
		t.Errorf("Settings has %d cards with columns, want 2: Devices and Plugins", n)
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
	js := strings.ReplaceAll(page(t, "settings/page.js"), "\r\n", "\n")
	tabs := `  var SETTINGS_TABS = [
    { id: "general", label: "General" },
    { id: "devices", label: "Devices" },
    { id: "games", label: "Game profiles" },
    { id: "plugins", label: "Plugins" },
    { id: "files", label: "Logging and files" }
  ];
`
	if !strings.Contains(js, tabs) {
		t.Errorf("settings/page.js lacks the Settings tabs in this order:\n%s", tabs)
	}
	fn := settingsPageSource(t)
	blocks := `    var blocks = {
      general: [general, look, generalCards.battery(s)],
      devices: [devices, devices && api.sidebarDevices.section(el, api.toggle)],
      games: [switching.card(s)],
      plugins: pluginCards.cards(),
      files: [files]
    };
`
	if !strings.Contains(fn, blocks) {
		t.Errorf("the Settings page lacks the cards of each tab:\n%s", blocks)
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
		if n := strings.Count(settingsScripts(t), heading); n != 1 {
			t.Errorf("Settings has %s %d times, want 1", heading, n)
		}
	}
	for _, card := range []string{"generalCards.general(s)", "generalCards.theme(s)", "generalCards.battery(s)", "deviceCards.card()", "switching.card(s)", "pluginCards.cards()"} {
		if n := strings.Count(fn, card); n != 1 {
			t.Errorf("the Settings page calls %s %d times, want 1", card, n)
		}
	}
	onceIn(t, "settings/general.js", `var BATTERY_HEADING = "System tray";`)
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
	// The open tab is the page's own: kept there, never saved.
	onceIn(t, "settings/page.js", `var openTab = "general";`)
	if strings.Contains(js, ": openTab") || strings.Contains(js, "openTab }") || strings.Contains(page(t, "app.js"), ": settingsPage.tab()") {
		t.Error("the open Settings tab goes to Commander")
	}
}

// TestSettingsTabsAreTheDevicePagesTabs: the row of tabs on the Settings
// page is the one the device pages use (tabBar, as the G703's and the
// DisplayPad's), and its panel is marked as theirs.
func TestSettingsTabsAreTheDevicePagesTabs(t *testing.T) {
	fn := settingsPageSource(t)
	for _, want := range []string{
		`out.push(api.tabBar("Settings", shown, openTab, function (id) {`,
		`panel.classList.add("tabpanel");`,
		`panel.id = "tabpanel-Settings";`,
		`panel.setAttribute("role", "tabpanel");`,
		`panel.setAttribute("aria-labelledby", "tab-Settings-" + openTab);`,
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("the Settings page lacks %s", want)
		}
	}
	// No row of tabs of its own.
	for _, own := range []string{`"tablist"`, `"role", "tab"`, `el("button", "tab"`, "ArrowRight"} {
		if strings.Contains(fn, own) {
			t.Errorf("the Settings page makes tabs of its own: %s", own)
		}
	}
	for _, file := range []string{"mouse.js", "displaypad.js"} {
		if !strings.Contains(page(t, file), "api.tabBar(DEVICE, tabs, pg.tab,") {
			t.Errorf("%s no longer uses tabBar: the Settings tabs and the device tabs must stay one form", file)
		}
	}
}
