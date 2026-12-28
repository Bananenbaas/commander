// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestUpdateFactsWiring: the Updates page shows the sentence the update call
// carries as a plain line under the version, and only when it carries one.
func TestUpdateFactsWiring(t *testing.T) {
	src := strings.ReplaceAll(page(t, "updates.js"), "\r\n", "\n")
	want := "card.appendChild(el(\"p\", \"version\", \"Version \" + version.replace(/^v/, \"\")));\n" +
		"    if (u && str(u.updated)) {\n" +
		"      card.appendChild(el(\"p\", \"\", str(u.updated)));\n" +
		"    }\n"
	if !strings.Contains(src, want) {
		t.Errorf("updates.js lacks the line of the update under the version:\n%s", want)
	}
}

// TestLogFailedWiring: Settings shows the sentence the settings call carries
// as an error note under the Log row, and only when it carries one.
func TestLogFailedWiring(t *testing.T) {
	src := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	want := "log.appendChild(lrow);\n" +
		"    if (str(s.logError)) {\n" +
		"      log.appendChild(el(\"p\", \"note error\", str(s.logError)));\n" +
		"    }\n"
	if !strings.Contains(src, want) {
		t.Errorf("app.js lacks the error note under the Log row:\n%s", want)
	}
}
