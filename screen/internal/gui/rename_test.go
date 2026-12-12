// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

// renameTexts are the texts of renaming a device, as
// docs/design/device-modules.md has them, approved on 2026-12-02; Save and
// Cancel are the window's words for those buttons.
var renameTexts = []string{"Rename", "Name", "Use the product name", "Save", "Cancel", "Could not save"}

func TestRenameTexts(t *testing.T) {
	app := page(t, "app.js")
	a, b := strings.Index(app, "// Renaming the device of a module:"), strings.Index(app, "// pageOf is the page of the game")
	if a < 0 || b < a {
		t.Fatal("app.js lacks the renaming of a device before pageOf")
	}
	part := app[a:b]
	has := map[string]bool{}
	// The keys that save and close the field are key names, not texts.
	allowed := map[string]bool{"Enter": true, "Escape": true}
	for _, s := range renameTexts {
		allowed[s] = true
	}
	for _, lit := range jsStrings(t, "app.js", part) {
		has[lit] = true
		if isText(lit) && !allowed[lit] {
			t.Errorf("the renaming says %q, which is not an approved text", lit)
		}
	}
	for _, want := range renameTexts {
		if !has[want] {
			t.Errorf("the renaming lacks %q", want)
		}
	}
}

// TestRenameIsWired: every device's page has Rename, beside its heading,
// which shows the device's name; the field takes at most the
// names Commander keeps, and Use the product name shows only for a device
// with a name of its own.
func TestRenameIsWired(t *testing.T) {
	app := page(t, "app.js")
	for _, want := range []string{
		"var MAX_NAME = 32;",
		"r.input.maxLength = MAX_NAME;",
		`run(key, "renameDevice", { id: id, name: name }, function (res) {`,
		`renameSave(id, "");`,
		"r.product.hidden = !(m && m.renamed);",
		"var name = m ? str(m.name) : id;",
		"var out = head(name, pg.lead());\n    out.push(renameRow(id));",
	} {
		if !strings.Contains(strings.ReplaceAll(app, "\r\n", "\n"), want) {
			t.Errorf("app.js lacks %q", want)
		}
	}
	if want := fmt.Sprintf("var MAX_NAME = %d;", module.MaxName); !strings.Contains(app, want) {
		t.Errorf("app.js lacks %q: the field takes other names than Commander keeps", want)
	}
	lf := strings.ReplaceAll(app, "\r\n", "\n")
	if !strings.Contains(lf, "if (moduleOf(\"g703\")) {\n      out.push(renameRow(\"g703\"));") {
		t.Error("the G703's page has no Rename")
	}
	// The KB7's page has the same Rename, beside its heading as the G703's.
	if !strings.Contains(lf, "var out = head(deviceName(\"kb7\"), \"Turtle Beach Command Series \\u00b7 touchscreen, per-key lighting, volume mixer\");\n    if (moduleOf(\"kb7\")) {\n      out.push(renameRow(\"kb7\"));\n    }\n    out = besideHead(out);") {
		t.Error("the KB7's page has no Rename beside its heading")
	}
	if n := strings.Count(app, "renameRow("); n != 4 {
		t.Errorf("renameRow appears %d times, want 4: its function and its uses, on a device module's page, the G703's and the KB7's", n)
	}
}
