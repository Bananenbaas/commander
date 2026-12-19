// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"os/exec"
	"strings"
	"testing"
)

// TestAtStartCapitalizesGivenName: the window's names.atStart builds on
// capitalFirst, which makes the first code point of a name the user gave a
// capital and leaves the rest alone. The function is run with node, the
// same cases as module.DeviceName.AtStart in Go.
func TestAtStartCapitalizesGivenName(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		"return n.given ? capitalFirst(n.name) : \"The \" + n.name;",
		"function devicePossessiveAtStart(id) {\n    return deviceAtStart(id) + \"'s\";\n  }",
		"return n.given ? n.name : \"the \" + n.name;",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %q", want)
		}
	}
	start := strings.Index(app, "function capitalFirst(s) {")
	if start < 0 {
		t.Fatal("app.js has no capitalFirst")
	}
	end := strings.Index(app[start:], "\n  }\n")
	if end < 0 {
		t.Fatal("capitalFirst has no end")
	}
	fn := app[start : start+end+4]
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	script := fn + `
var cases = [
  ["my mouse", "My mouse"],
  ["My board", "My board"],
  ["iPhone", "IPhone"],
  ["\u00e9clair", "\u00c9clair"],
  ["3 keys", "3 keys"],
  ["\u{1F3AE} pad", "\u{1F3AE} pad"],
  ["", ""],
  ["kb7", "Kb7"]
];
var bad = cases.filter(function (c) { return capitalFirst(c[0]) !== c[1]; });
if (bad.length) { console.log(JSON.stringify(bad)); process.exit(1); }
`
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("capitalFirst: %v\n%s", err, out)
	}
}