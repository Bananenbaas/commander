// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

var boardTexts = []string{
	"Lighting", "Effect", "One color", "Color cycle", "Breathing", "Off", "Not set by Commander",
	"Color", "Speed", "Slow", "Fast", "Brightness", " %",
	"RGB Fusion is running and controls ", "Close RGB Fusion to use ", " here.",
	"Saved to ", "Could not save", "Commander did not say why",
}

func TestMotherboardSaysOnlyApprovedTexts(t *testing.T) {
	allowed := map[string]bool{" ": true}
	for _, s := range boardTexts {
		allowed[s] = true
	}
	seen := map[string]bool{}
	for _, lit := range jsStrings(t, "motherboard.js", page(t, "motherboard.js")) {
		if !isText(lit) {
			continue
		}
		if !allowed[lit] {
			t.Errorf("motherboard.js says %q, which is not an approved text", lit)
		}
		seen[lit] = true
	}
	for _, s := range boardTexts {
		if !seen[s] {
			t.Errorf("motherboard.js does not say %q", s)
		}
	}
	onceIn(t, "motherboard.js",
		`return ["RGB Fusion is running and controls " + n.inSentence(DEVICE) + ".", "Close RGB Fusion to use " + n.inSentence(DEVICE) + " here."];`,
		`window.CommanderHeld[DEVICE] = fusionLines;`,
		`"Saved to " + names.inSentence(DEVICE) + "." : api.savedLater(DEVICE)`,
	)
}

func TestMotherboardPageHoldsNoBoard(t *testing.T) {
	js := page(t, "motherboard.js")
	for _, bad := range []string{"X570", "AORUS", "Gigabyte", "D_LED", "LED_C", "I/O cover", "PCIe", "d_led", "io_cover", "led_c"} {
		if strings.Contains(js, bad) {
			t.Errorf("motherboard.js names %s: a board's name and zones come with the state", bad)
		}
	}
	for _, want := range []string{"title: z.label,", "return own ? str(own.lead) : \"\";"} {
		if !strings.Contains(js, want) {
			t.Errorf("motherboard.js lacks %s", want)
		}
	}
}

func TestMotherboardPageIsWired(t *testing.T) {
	js := strings.ReplaceAll(page(t, "motherboard.js"), "\r\n", "\n")
	for _, want := range []string{
		`var DEVICE = "motherboard";`,
		"window.CommanderPages[DEVICE] = { create: create };",
		`api.call("saveMotherboard", { zones: list })`,
		"return !!board().held || (!!pg.heldBy && pg.heldBy === state().motherboard);",
		"return held() || !!pg.saving;",
		"if (can.speed) {",
		"if (can.brightness) {",
		"window.CommanderCrop.holdRedraws(made.input);",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("motherboard.js lacks %s", want)
		}
	}
	if n := strings.Count(js, "api.call("); n != 1 {
		t.Errorf("motherboard.js makes %d calls, want 1: only a save reaches Commander", n)
	}
	inOrder(t, "save", fnBody(t, js, "motherboard.js", "save", ""), []string{
		"var list = changed();",
		"if (held()) {",
		"return Promise.resolve(false);",
		"pg.saving = api.call(",
	})
	inOrder(t, "parts", fnBody(t, js, "motherboard.js", "parts", ""), []string{
		"var refusal = held() ? null : api.refusedNotice(DEVICE);",
		"if (!board().connected && !held() && !refusal) {",
		"api.notConnected(DEVICE)",
		"api.folderBanner(board().loadError)",
		"api.tabBar(DEVICE, TABS, TABS[0].id,",
		"api.problemNotice(DEVICE, fusionLines(names))",
		"var box = notice.node();",
		"panel.appendChild(box);",
		"panel.appendChild(refusal);",
		"panel.appendChild(dock(zone));",
		"panel.appendChild(status);",
	})
	for _, want := range []string{
		"var notice = window.CommanderService.create(api, {\n      device: DEVICE,\n      redraw: function () {\n        pg.drawn = \"\";\n        draw();\n      },\n      shown: function () {\n        return !held();\n      }\n    });",
		"draw: function () {\n        readNotice();\n        draw();\n      },",
		"refresh: function () {\n        if (!held()) {\n          notice.load();\n        }\n      },",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("motherboard.js lacks %s", want)
		}
	}
	inOrder(t, "readNotice", fnBody(t, js, "motherboard.js", "readNotice", ""), []string{
		"var now = held();",
		"if (!now && pg.wasHeld) {",
		"notice.forget();",
		"if (!now && (pg.wasHeld || !node.isConnected)) {",
		"notice.load();",
		"pg.wasHeld = now;",
	})
	html := page(t, "index.html")
	at := -1
	for _, name := range []string{"buttons/crop.js", "mousepic.js", "lightparts.js", "mouse.js", "motherboard.js", "app.js"} {
		i := strings.Index(html, `src="`+name+`"`)
		if i <= at {
			t.Errorf("index.html does not load %s after the scripts before it", name)
		}
		at = i
	}
}
