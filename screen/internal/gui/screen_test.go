// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestScreenTabTexts keeps the texts of the Screen tab as approved in
// docs/design/kb7-screen.md.
func TestScreenTabTexts(t *testing.T) {
	js := page(t, "screen.js")
	for _, want := range []string{
		`"Screen timeout"`,
		`n === 1 ? "1 minute" : n + " minutes"`,
		// The texts name the KB7 by the name it has now (docs/UI-TEXT.md,
		// "A device's name in a text").
		`return names.inSentence("kb7");`,
		`return names.possessiveAtStart("kb7") + " screen turns off when you haven't touched it for this long. This applies to all game profiles.";`,
		`return "Saving to " + the();`,
		`return "Could not read the screen settings of " + the() + ".";`,
		`return "Saved. " + names.atStart("kb7") + " will get your changes when you unplug it and plug it back in.";`,
		`return { text: api.savedLater("kb7"), error: false };`,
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

// TestScreenTabIsWired keeps the Screen tab between Mixer and Advanced, its
// save on its own call and its Save in the window's save bar.
func TestScreenTabIsWired(t *testing.T) {
	app := page(t, "kb7tabs.js")
	mixer := strings.Index(app, `{ id: "mixer", label: "Mixer" },`)
	screen := strings.Index(app, `{ id: "screen", label: "Screen" },`)
	defaults := strings.Index(app, "    ADVANCED")
	if mixer < 0 || screen < 0 || defaults < 0 || !(mixer < screen && screen < defaults) {
		t.Errorf("kb7tabs.js does not put the Screen tab between Mixer and Advanced")
	}
	for _, want := range []string{
		"screenEd = window.CommanderScreen.create({",
		`out.push({ ed: screenEd, tab: "screen", panel: screenPanel, label: "Screen", resting: atRest, isSent: true });`,
		`} else if (tab === "screen" && screenEd) {`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("kb7tabs.js lacks %s", want)
		}
	}
	js := page(t, "screen.js")
	if !strings.Contains(js, `saves.send("saveScreen", { minutes: sent }, `) {
		t.Error("screen.js does not save through saveScreen")
	}
	// Its state comes with the state Commander sends: no call reads the
	// keyboard or the folder for it.
	if got := strings.Count(js, "api.call(") + strings.Count(js, "saves.send("); got != 1 {
		t.Errorf("screen.js makes %d calls, want only the save", got)
	}
	html := page(t, "index.html")
	if s := strings.Index(html, `src="screen.js"`); s < 0 || s > strings.Index(html, `src="app.js"`) {
		t.Error("index.html does not load screen.js before app.js")
	}
}
