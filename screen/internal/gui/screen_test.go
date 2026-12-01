// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestScreenTabTexts keeps the texts of the Screen tab as the owner approved
// them (docs/design/kb7-screen.md).
func TestScreenTabTexts(t *testing.T) {
	js := page(t, "screen.js")
	for _, want := range []string{
		`"Turn off screen after"`,
		`n === 1 ? "1 minute" : n + " minutes"`,
		`"The KB7 turns its screen off when it has not been touched for this long. This applies to all profiles."`,
		`var SAVING = "Saving to the KB7";`,
		`var READ_FAILED = "Could not read the screen settings of the KB7.";`,
		`var WRITE_FAILED = "Saved. Could not save to the KB7: it did not answer. Commander tries again when the KB7 is connected again.";`,
		`var NOT_CONNECTED = "Saved. It goes to the KB7 when it is connected.";`,
		`var MAX = 30;`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("screen.js lacks %s", want)
		}
	}
	// The general sentence for a save the KB7 did not answer does not fit:
	// the value is saved in the folder by then.
	if strings.Contains(js, "Nothing has been changed.") {
		t.Error("screen.js says nothing has been changed after a save")
	}
}

// TestScreenTabIsWired keeps the Screen tab between Profile and Defaults, its
// save on its own call and its Save in the window's save bar.
func TestScreenTabIsWired(t *testing.T) {
	app := page(t, "app.js")
	profile := strings.Index(app, `{ id: "profile", label: "Profile" },`)
	screen := strings.Index(app, `{ id: "screen", label: "Screen" },`)
	defaults := strings.Index(app, `{ id: "defaults", label: "Defaults" }`)
	if profile < 0 || screen < 0 || defaults < 0 || !(profile < screen && screen < defaults) {
		t.Errorf("app.js does not put the Screen tab between Profile and Defaults")
	}
	for _, want := range []string{
		"screenEd = window.CommanderScreen.create({",
		`out.push({ ed: screenEd, tab: "screen", panel: screenPanel, label: "Screen" });`,
		`} else if (app.tab === "screen" && screenEd) {`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	js := page(t, "screen.js")
	if !strings.Contains(js, `api.call("saveScreen", { minutes: sent })`) {
		t.Error("screen.js does not save through saveScreen")
	}
	// Its state comes with the state Commander sends: no call reads the
	// keyboard or the folder for it.
	if got := strings.Count(js, "api.call("); got != 1 {
		t.Errorf("screen.js makes %d calls, want only the save", got)
	}
	html := page(t, "index.html")
	if s := strings.Index(html, `src="screen.js"`); s < 0 || s > strings.Index(html, `src="app.js"`) {
		t.Error("index.html does not load screen.js before app.js")
	}
}
