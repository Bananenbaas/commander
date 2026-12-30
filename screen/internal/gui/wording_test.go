// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

func wording(t *testing.T) string {
	t.Helper()
	js := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	taken := regexp.MustCompile(`(?s)\n  var el = window\.CommanderCommon\.el;\n.*?\n\n`).FindString(js)
	if taken == "" {
		t.Fatal("app.js does not take its words and names from common.js and wording.js")
	}
	return "var window = {}, app = { state: null };\n" + page(t, "common.js") + page(t, "wording.js") +
		sidebarFunc(t, js, "device") + sidebarFunc(t, js, "moduleOf") + taken
}
