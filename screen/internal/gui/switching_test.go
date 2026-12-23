// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// switchingTexts are the texts of switching game profiles, as approved in
// docs/design/switching-game-profiles.md, by the page that shows them.
var switchingTexts = map[string][]string{
	"app.js": {
		"Switching game profiles",
		"Follow the profile of",
		"None",
		// The explanation names no device since the KB7 can be switched
		// off, and another line stands in its place while Commander has no
		// device to offer (docs/design/device-modules.md, 2026-12-05).
		"When you change the profile on that device itself, Commander switches to the game profile that uses it, and the other devices follow.",
		"None of the devices that are switched on has profiles of its own.",
	},
	"buttons.js": {
		"Switch game profile",
		// The step's one field, named for each step as the other steps'
		// fields are.
		"Game profile, step ",
	},
}

// TestSwitchingTexts: the pages say the approved texts, and the parts made
// for switching game profiles say nothing else.
func TestSwitchingTexts(t *testing.T) {
	for file, texts := range switchingTexts {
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
		"Desktop": true, // the name of Desktop while the state has none
	}
	for _, list := range switchingTexts {
		for _, s := range list {
			allowed[s] = true
		}
	}
	for _, part := range []struct{ file, from, to string }{
		{"app.js", `// The texts of "Switching game profiles"`, "// plugins are the plugins Commander found"},
		{"app.js", "// gameProfileNames are the names of the game profiles", "// activeGame is the index"},
		{"buttons.js", "// gameNames are the names of the game profiles", "function stepsShape(b) {"},
		{"buttons.js", `} else if (kind === "game") {`, "} else {"},
	} {
		src := page(t, part.file)
		a := strings.Index(src, part.from)
		b := a + strings.Index(src[max(a, 0):], part.to)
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

// TestSwitchingReachesThePages: the Settings page offers the choice and
// saves it with the other settings; both button editors offer the step with
// the game profiles of the sidebar, Desktop first.
func TestSwitchingReachesThePages(t *testing.T) {
	for file, wants := range map[string][]string{
		"app.js": {
			"games: [switchingSection(s)],",
			// None, then the devices Commander offers: the KB7, whose name
			// comes with the settings.
			"s.followDevices",
			`[["none", "None"]].concat(devices.map(function (d) {`,
			"// Named as the sidebar names it, so a rename shows at once.",
			"return [d.id, moduleOf(d.id) ? deviceName(d.id) : d.name];",
			`saveSetting("follow", { follow: o[0] });`,
			`follow: "Could not save",`,
			"atRest: atRest, targets: buttonTargets, plugins: plugins, games: gameProfileNames,",
			"games: gameProfileNames\n",
			`var names = [str(desk.name) || "Desktop"];`,
		},
		"displaypad.js": {"games: api.games,"},
		"buttons.js": {
			`["game", "Switch game profile"]`,
			`if (typeof s.game === "string") {`,
			"step = { game: gameNames()[0] };",
			"b.steps[i].game = v;",
			`var list = typeof api.games === "function" ? api.games() : [];`,
		},
	} {
		src := strings.ReplaceAll(page(t, file), "\r\n", "\n")
		for _, want := range wants {
			if !strings.Contains(src, want) {
				t.Errorf("%s lacks %s", file, want)
			}
		}
	}
	// The Settings section is the one card of the tab Game profiles, after
	// Devices and before Plugins.
	app := page(t, "app.js")
	dev, sw, plugins := strings.Index(app, "devices: [devicesSection()],"), strings.Index(app, "games: [switchingSection(s)],"), strings.Index(app, "plugins: [pluginsSection()],")
	if !(0 <= dev && dev < sw && sw < plugins) {
		t.Errorf("app.js does not put Switching game profiles on its tab between Devices and Plugins")
	}
}
