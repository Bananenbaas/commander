// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// logTexts are the approved texts of "Log detail" and "Maximum log size"
// in the Files card of Settings.
var logTexts = []string{
	"Log detail",
	"Normal", "Detailed",
	"Detailed also writes what was saved and what was sent to each device. Switch it on when something goes wrong, so the log shows what happened.",
	"Maximum log size",
	" MB",
	"When the logs reach this size, Commander deletes the oldest part.",
	"No limit",
	" MB used for logs",
	"Less than 1 MB used for logs",
}

// TestLogSettingsTexts: the page says the approved texts, and the part made
// for the log settings says nothing else ("Saved" and "Could not save" are
// the lines every setting has).
func TestLogSettingsTexts(t *testing.T) {
	src := page(t, "app.js")
	has := map[string]bool{}
	for _, lit := range jsStrings(t, "app.js", src) {
		has[lit] = true
	}
	allowed := map[string]bool{"Saved": true, "Could not save": true}
	for _, want := range logTexts {
		if !has[want] {
			t.Errorf("app.js lacks %q", want)
		}
		allowed[want] = true
	}
	from, to := "// The texts of the log settings", "// settingsGrid puts the cards"
	a := strings.Index(src, from)
	b := strings.Index(src, to)
	if a < 0 || b < a {
		t.Fatalf("app.js lacks %q before %q", from, to)
	}
	for _, lit := range jsStrings(t, "app.js", src[a:b]) {
		if isText(lit) && !allowed[lit] {
			t.Errorf("app.js says %q, which is not an approved text", lit)
		}
	}
}

// TestLogSettingsWiring: both fields are in the Files card under the Log
// row, in reading order; the choice is a segmented control like the
// Theme's; the slider is the window's range with its value beside it, takes
// 2 to 128, is labeled and described, and is off while "No limit" is
// ticked; each saves through saveSettings with the fields Commander knows.
func TestLogSettingsWiring(t *testing.T) {
	src := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		"fc.appendChild(log);\n    fc.appendChild(logDetailField(s));\n    fc.appendChild(logLimitField(s));\n    files.appendChild(fc);",
		`[["normal", "Normal"], ["detailed", "Detailed"]].forEach(function (o) {`,
		`seg.setAttribute("aria-labelledby", "log-detail-label");`,
		`seg.setAttribute("aria-describedby", "log-detail-hint");`,
		`saveSetting("logDetail", { logDetail: o[0] });`,
		`var range = el("input", "brange");`,
		`range.type = "range";`,
		"var LOG_MIN = 2;",
		"var LOG_MAX = 128;",
		`range.setAttribute("aria-labelledby", "log-limit-label");`,
		`range.setAttribute("aria-describedby", "log-limit-hint");`,
		"range.disabled = s.logNoLimit === true;",
		`var val = el("span", "bconfirm-val", logMB(v));`,
		`run("logLimit", "saveSettings", { logLimitMB: v }, function (result) {`,
		`var check = el("label", "bcheck");`,
		`box.type = "checkbox";`,
		`saveSetting("logNoLimit", { logNoLimit: box.checked });`,
		`return n > 0 ? n + " MB used for logs" : LOG_USED_LESS;`,
		`logDetail: "Could not save",`,
		`logLimit: "Could not save",`,
		`logNoLimit: "Could not save",`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	// Reading order inside the slider's field: the slider, No limit, the
	// hint, the counter.
	a := strings.Index(src, "function logLimitField(s) {")
	if a < 0 {
		t.Fatal("app.js lacks logLimitField")
	}
	body := src[a:]
	order := []string{"f.appendChild(row);", "f.appendChild(check);", "f.appendChild(hint);", "logUsed(typeof s.logUsedMB"}
	last := -1
	for _, o := range order {
		i := strings.Index(body, o)
		if i < 0 || i < last {
			t.Fatalf("logLimitField does not have %q in its place", o)
		}
		last = i
	}
}
