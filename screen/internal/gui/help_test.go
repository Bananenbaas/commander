// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// TestHelpRow keeps the sidebar's Help: the last row of the Commander
// group, after Updates. It is no page: a button reachable by keyboard like
// the other rows, never the current one, with no line under it and no
// tooltip, whose click makes only the openHelp call. Commander opens the
// address (internal/control, HelpURL); the page names none.
func TestHelpRow(t *testing.T) {
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	nav := regexp.MustCompile(`(?s)\n  function renderNav\(\) \{\n.*?\n  \}\n`).FindString(js)
	if nav == "" {
		t.Fatal("app.js has no function renderNav()")
	}
	at := 0
	for _, want := range []string{
		`kids.push(el("h2", "", "Commander"));`,
		`kids.push(attention.settingsRow(iconRow(navItem("settings", "Settings", ""), gearMark())));`,
		`kids.push(updatesRow(iconRow(navItem("updates", "Updates", ""), updatesMark(updateOffered()))));`,
		`kids.push(iconRow(helpItem(), helpMark()));`,
		`rowTips.replaceRows(kids);`,
		`renderFoot();`,
	} {
		i := strings.Index(nav[at:], want)
		if i < 0 {
			t.Fatalf("renderNav lacks %s after the parts before it", want)
		}
		at += i + len(want)
	}
	fn := regexp.MustCompile(`(?s)\n  function helpItem\(\) \{\n.*?\n  \}\n`).FindString(js)
	if fn == "" {
		t.Fatal("app.js has no function helpItem()")
	}
	for _, want := range []string{
		`var b = el("button", "nav-item");`,
		`b.type = "button";`,
		`b.setAttribute("data-key", "nav:help");`,
		`b.appendChild(el("span", "label", "Help"));`,
		`rowTips.tell(b, ["Opens in your browser"]);`,
		`run("openHelp", "openHelp", undefined, function () {});`,
	} {
		if !strings.Contains(fn, want) {
			t.Errorf("helpItem lacks %s", want)
		}
	}
	// No page: nothing sets app.page or marks the row current, and the row
	// has no tooltip and no line under it.
	for _, bad := range []string{"app.page", "aria-current", ".title", `"sub`, "whenSaved", "render("} {
		if strings.Contains(fn, bad) {
			t.Errorf("helpItem contains %s", bad)
		}
	}
	if got := literals(t, "app.js", "Help"); got != 1 {
		t.Errorf("app.js has the text %q %d times, want 1", "Help", got)
	}
	if got := strings.Count(js, `run("openHelp"`); got != 1 {
		t.Errorf("app.js makes the openHelp call %d times, want 1", got)
	}
	for _, bad := range []string{"issues/new", "github.com"} {
		if strings.Contains(js, bad) {
			t.Errorf("app.js contains %s", bad)
		}
	}
}
