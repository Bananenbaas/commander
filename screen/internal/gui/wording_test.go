// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"os/exec"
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

// TestLineThatStartsWithAGivenName: a name the user gave in small letters
// stays as typed at the start of a line, and only the whole name counts.
func TestLineThatStartsWithAGivenName(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	script := wording(t) + `
app.state = { modules: [
  { id: "kb7", name: "keys", renamed: true },
  { id: "g703", name: "my mouse", renamed: true },
  { id: "displaypad", name: "pad", renamed: false }
] };
var cases = [
  [capital("keys not connected"), "keys not connected"],
  [capital("keys"), "keys"],
  [capital("my mouse error"), "my mouse error"],
  [capital("keysmith not connected"), "Keysmith not connected"],
  [capital("my keyboard error"), "My keyboard error"],
  [capital("pad not connected"), "Pad not connected"],
  [sentences("Could not save", "keys isn't responding"), "Could not save. keys isn't responding."],
  [sentences("Could not save", "keysmith isn't responding"), "Could not save. Keysmith isn't responding."]
];
var bad = cases.filter(function (c) { return c[0] !== c[1]; });
if (bad.length) { console.log(JSON.stringify(bad)); process.exit(1); }
`
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("a line that starts with a given name: %v\n%s", err, out)
	}
}
