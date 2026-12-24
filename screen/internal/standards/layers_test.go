// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"strings"
	"testing"
)

const testLayers = `# Layers

- **Base** (uses nothing): action, folder
- **Shared** (uses Base): layout, light
- **Device** (uses Base, Shared):
  - **KB7**: run, modules/kb7
  - **G703**: mouse, modules/logitech
- **Core** (uses Base, Shared): control, store
- **Commander** (uses Base, Shared, Core): cmd/commander
- **List of modules** (uses Base, modules/...): cmd/commander/modules.go
- **Tools** (uses everything): cmd/tool
- **Script base** (uses nothing): keys.js
- **Pages** (uses Script base):
  - **G703**: mouse.js, mouselight.js
  - **Games**: games.js
- **Shell** (uses everything): app.js
- **Device ids**: kb7, g703
- **May name every device**: folder, cmd/tool
`

func layerFindings(t *testing.T, files ...string) []string {
	t.Helper()
	tr := &tree{layers: testLayers}
	for i := 0; i < len(files); i += 2 {
		tr.files = append(tr.files, source(t, files[i], files[i+1]))
	}
	return worse(nil, checkLayers(tr))
}

func uses(packages ...string) string {
	text := "package a\n"
	for _, p := range packages {
		text += "import _ \"github.com/Bananenbaas/commander/screen/internal/" + p + "\"\n"
	}
	return text
}

func expect(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d messages, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("got  %s\nwant %s", got[i], want[i])
		}
	}
}

func TestPackagesUseTheLayersBelow(t *testing.T) {
	expect(t, layerFindings(t,
		"internal/action/a.go", uses("folder"),
		"internal/light/a.go", uses("action", "layout"),
		"internal/run/a.go", uses("light", "modules/kb7"),
		"internal/control/a.go", uses("light", "store"),
		"cmd/commander/a.go", uses("control"),
		"cmd/commander/modules.go", uses("modules/kb7", "modules/logitech"),
		"cmd/tool/a.go", uses("mouse", "run", "control"),
		"internal/action/a_test.go", uses("control"),
	))
	expect(t, layerFindings(t,
		"internal/action/a.go", uses("light"),
		"internal/run/a.go", uses("mouse", "store"),
		"internal/control/a.go", uses("folder", "run"),
		"internal/control/b.go", uses("run"),
		"cmd/commander/a.go", uses("modules/kb7"),
		"cmd/commander/modules.go", uses("run"),
	),
		"internal/action/a.go:2: action uses light, which is not in a layer below it (rule 4).",
		"internal/run/a.go:2: run uses mouse, which",
		"internal/run/a.go:3: run uses store, which",
		"internal/control/a.go:3: control uses run, which",
		"cmd/commander/a.go:2: cmd/commander uses modules/kb7, which",
		"cmd/commander/modules.go:2: cmd/commander/modules.go uses run, which",
	)
}

func TestAPackageWithoutALayer(t *testing.T) {
	expect(t, layerFindings(t, "internal/fresh/a.go", uses("control"), "internal/action/a.go", uses("fresh")),
		"internal/fresh/a.go:1: fresh stands in no layer (rule 4). Add it to its layer in layers.md.",
		"internal/action/a.go:2: action uses fresh, which")
}

func TestScriptsUseTheLayersBelow(t *testing.T) {
	keys := "window.CommanderKeys = {};\n"
	light := "window.CommanderMouseLight = {};\n"
	games := "window.CommanderGames = {};\nwindow.CommanderPages = window.CommanderPages || {};\n"
	expect(t, layerFindings(t,
		scriptDir+"/keys.js", keys, scriptDir+"/games.js", games, scriptDir+"/mouselight.js", light,
		scriptDir+"/mouse.js", "var k = window.CommanderKeys, l = window.CommanderMouseLight;\nwindow.CommanderPages = window.CommanderPages || {};\n",
		scriptDir+"/app.js", "window.CommanderGames.create(window.CommanderPages);\n"))
	expect(t, layerFindings(t,
		scriptDir+"/keys.js", keys+"\nvar g = window.CommanderGames;\n", scriptDir+"/games.js", games,
		scriptDir+"/mouse.js", "// window.CommanderGames\nif (window.CommanderGames === null) {\n  window.CommanderGames.ask();\n}\n"),
		scriptDir+"/keys.js:3: keys.js uses games.js, which is not in a layer below it (rule 4).",
		scriptDir+"/mouse.js:2: mouse.js uses games.js, which")
}

func TestOnlyADevicesOwnCodeNamesIt(t *testing.T) {
	folder := "package folder\n\nconst (\n\tKB7 Device = \"kb7\"\n\tG703 Device = \"g703\"\n)\n"
	expect(t, layerFindings(t,
		"internal/folder/a.go", folder,
		"internal/run/a.go", "package run\n\nconst ID = \"kb7\"\n\nvar x = ID\n",
		"cmd/tool/a.go", "package main\n\nvar x = \"g703\"\n",
		"internal/control/a.go", "package control\n\n// \"kb7\"\ntype a struct {\n\tKB7 int `json:\"kb7\"`\n}\n\nvar x = \"kb7 page\"\n",
		"internal/control/a_test.go", "package control\n\nvar x = \"kb7\"\n",
		scriptDir+"/mouse.js", "var DEVICE = \"g703\";\n",
	))
	expect(t, layerFindings(t,
		"internal/folder/a.go", folder,
		"internal/run/a.go", "package run\n\nvar x = \"g703\"\n",
		"internal/control/a.go", "package control\n\nimport \"github.com/Bananenbaas/commander/screen/internal/folder\"\n\nconst device = \"kb7\"\n\nvar x = device\n\nvar y = f(device, \"KB7\", folder.KB7)\n",
		scriptDir+"/mouse.js", "if (id === 'kb7') {}\n",
	),
		"internal/run/a.go:3: run names the device g703 (rule 4).",
		"internal/control/a.go:5: control names the device kb7 5 times (rule 4).",
		scriptDir+"/mouse.js:1: mouse.js names the device kb7 (rule 4).")
}

func TestLayersThatCannotBeRead(t *testing.T) {
	for want, text := range map[string]string{
		"layers.md:2: action stands in Base too; keep one": "- **Base** (uses nothing): action\n- **Core** (uses Base): action\n",
		"Core uses Bse, which is no layer":                 "- **Base** (uses nothing): action\n- **Core** (uses Bse): store\n",
	} {
		got := worse(nil, checkLayers(&tree{layers: text}))
		if len(got) != 1 || !strings.Contains(got[0], want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
