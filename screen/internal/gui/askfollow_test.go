// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// These tests read the window's scripts as text: the Go tests run no
// JavaScript, so they check that the parts are wired, not how a page
// behaves. The behavior (a disabled first button while the change cannot
// be made, a dialog that closes with its page, a busy opener) is checked
// on renderings in a headless browser.

// TestAskDialogCanWait: the ask dialog's first button can be disabled from
// outside while the change cannot be made, and a click on it then does
// nothing and leaves the dialog open, so Yes never closes without a word.
// Each question opens with the button usable, and the dialog can be closed
// from outside when its question no longer applies.
func TestAskDialogCanWait(t *testing.T) {
	games := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	dlg := games[strings.Index(games, "function createAskDialog(el) {"):]
	dlg = dlg[:strings.Index(dlg, "\n  }\n")]
	for _, want := range []string{
		"function hold(off) {\n      if (off) {\n        goBtn.setAttribute(\"aria-disabled\", \"true\");\n      } else {\n        goBtn.removeAttribute(\"aria-disabled\");\n      }",
		"if (!a || goBtn.getAttribute(\"aria-disabled\") === \"true\") {\n        return;\n      }\n      ask = { back: a.back, onGo: null };\n      dlg.close();",
		"setMore(more);\n      hold(false);\n      goBtn.textContent = goText;",
		"hold: hold,",
		"setMore: setMore,",
		"close: function () {\n        if (dlg.open) {\n          dlg.close();\n        }",
	} {
		if !strings.Contains(dlg, want) {
			t.Errorf("the ask dialog lacks %s", want)
		}
	}
	// The disabled look every big button has: faded, with no hover or
	// press.
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		":is(.chip, .btn, .ltile):is(:disabled, [aria-disabled=\"true\"]):not([aria-pressed=\"true\"], .on, [aria-busy=\"true\"]),\n.lpart-name:disabled {\n  opacity: var(--dim);\n}",
		":is(button.chip, .btn, .ltile, .lstate-item, .bplace):not(:disabled, [aria-disabled=\"true\"], [aria-busy=\"true\"]):hover,",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

// TestAskDialogsFollowTheState: every question that opens in the ask
// dialog follows its page after each redraw, as its box in the page did:
// its first button waits while the change cannot be made, and the dialog
// closes once the question no longer applies or its page is gone.
func TestAskDialogsFollowTheState(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "mousepage.js") + inCreate(t, "kb7tabs.js") + inCreate(t, "gamepage.js") + inCreate(t, "settings/page.js") + inCreate(t, "drawing.js")
	for _, want := range []string{
		// The pages whose questions open in the dialog leave with the page.
		"if (mousePg && !mousePg.node.isConnected) {\n      mousePg.leave();\n    }",
		"if (defaultsTab && !defaultsTab.node.isConnected) {\n      defaultsTab.leave();\n    }",
		"if (game && !game.node.isConnected) {\n      game.leave();\n    }",
		"draw: draw, drawn: deviceCards.follow,",
		"ask(\"drawn\");",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js, drawing.js, and the scripts of the pages lack %s", want)
		}
	}

	onceIn(t, "settings/page.js", "draw: draw, drawn: deviceCards.follow,")
	devices := inCreate(t, "settings/devices.js")
	for _, want := range []string{
		"return { card: devicesSection, follow: followDeviceAsk };",
		// The KB7's switch: gone or Off closes, busy waits.
		"if (!sw || sw.getAttribute(\"aria-checked\") !== \"true\") {\n      deviceAskDlg.close();\n      return;\n    }\n    deviceAskDlg.hold(sw.getAttribute(\"aria-busy\") === \"true\");",
	} {
		if !strings.Contains(devices, want) {
			t.Errorf("settings/devices.js lacks %s", want)
		}
	}

	mouse := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	for _, want := range []string{
		"focusKey(key.replace(/[\"\\\\]/g, \"\"))) {\n        advanced.refocus(node, key);\n      }\n      followAsk();\n    }",
		"leave: function () {\n        if (askDlg) {\n          askDlg.close();\n        }",
	} {
		if !strings.Contains(mouse, want) {
			t.Errorf("mouse.js lacks %s", want)
		}
	}

	defaults := strings.ReplaceAll(page(t, "defaults.js"), "\r\n", "\n")
	for _, want := range []string{
		// blocked() is what request() refuses on: the button waits for the same.
		"var off = blocked();",
		"followAsk(off);\n    }",
		"askDlg.hold(off);\n      if (sd.asked === saveBtn) {\n        askDlg.setMore(saveMore());\n      }",
		"askDlg.open(text, goText, opener, onGo, more, danger);\n      sd.asked = opener;",
		"sd.asked = null;",
		"return { node: node, refresh: refresh, leave: leave };",
	} {
		if !strings.Contains(defaults, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}

	games := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	for _, want := range []string{
		// doDefault refuses while a save, a delete or the change runs: the
		// button waits for the same.
		"if (defaultAsked !== ed.gen || !ready || defaultBtn.hidden) {\n        askDlg.close();\n        return;\n      }\n      askDlg.hold(held());",
		"followDefaultAsk(ready);\n      kept.draw();",
		"if (askDlg.isOpen()) {\n        defaultAsked = gen;\n      }",
		"leave: function () {\n        if (defaultAsked >= 0) {\n          askDlg.close();\n        }",
	} {
		if !strings.Contains(games, want) {
			t.Errorf("games.js lacks %s", want)
		}
	}
	if !strings.Contains(games, "if (held() || !ed.saved) {\n        return;\n      }\n      var gen = ed.gen;\n      ed.making = true;") {
		t.Error("doDefault no longer refuses on what the dialog's button waits for")
	}
}

// TestAskOpenersShowBusy: the button that opened a question shows busy
// while the request it asked for runs, as the question's own button did,
// with the busy look these buttons already have.
func TestAskOpenersShowBusy(t *testing.T) {
	defaults := page(t, "defaults.js")
	for _, want := range []string{
		`hold(toBtn, off && now !== "restoreDefaults", now === "restoreDefaults");`,
		`hold(saveBtn, off && now !== "saveDefaultsAgain", now === "saveDefaultsAgain");`,
		`hold(resetBtn, off && now !== "factoryReset", now === "factoryReset");`,
	} {
		if !strings.Contains(defaults, want) {
			t.Errorf("defaults.js lacks %s", want)
		}
	}
	games := strings.ReplaceAll(page(t, "games.js"), "\r\n", "\n")
	if !strings.Contains(games, "if (ed.making) {\n          defaultBtn.setAttribute(\"aria-busy\", \"true\");\n          defaultBtn.setAttribute(\"aria-disabled\", \"true\");\n        } else {\n          defaultBtn.removeAttribute(\"aria-busy\");") {
		t.Error("games.js does not show Make this the default profile busy while the change runs")
	}
	mouse := strings.ReplaceAll(page(t, "mouse.js"), "\r\n", "\n")
	if !strings.Contains(mouse, "if (pg.running === \"restore\") {\n        go.setAttribute(\"aria-busy\", \"true\");") {
		t.Error("mouse.js does not show Restore default settings busy while it runs")
	}
}
