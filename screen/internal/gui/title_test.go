// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// titleTexts are the texts of placing a button's title and choosing its
// font, as the owner approved them in docs/design/title-and-fonts.md.
var titleTexts = []string{
	"Drag the title to place it.",
	"Title size",
	"Small", "Medium", "Large",
	"Reset title position",
	"Font",
	"Choose font", "Default font",
	"Could not use this font file.",
}

func TestTitleAndFontTexts(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range titleTexts {
		if !strings.Contains(js, `"`+want+`"`) {
			t.Errorf("buttons.js lacks %q", want)
		}
	}
	// The texts of the title's controls are the approved ones, the font
	// names and the KB7 texts they reuse; nothing else.
	allowed := map[string]bool{"Choosing": true}
	// Not shown: the keys the preview answers and the space between class names.
	for _, s := range []string{"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", " "} {
		allowed[s] = true
	}
	for _, s := range titleTexts {
		allowed[s] = true
	}
	for _, s := range picture.Fonts() {
		allowed[s] = true
	}
	for _, part := range []struct{ from, to string }{
		{"// Where the title is, its size and its font", "// drawFonts fills the font list"},
		{"// chooseFont asks for a font file", "function setMenu("},
	} {
		a, b := strings.Index(js, part.from), strings.Index(js, part.to)
		if a < 0 || b < a {
			t.Fatalf("buttons.js lacks %q before %q", part.from, part.to)
		}
		for _, lit := range jsStrings(t, "buttons.js", js[a:b]) {
			if isText(lit) && !allowed[lit] {
				t.Errorf("buttons.js says %q, which is not an approved text", lit)
			}
		}
	}
}

// TestEditorFontsAreCommanders: the editor lists the fonts built into
// Commander, in its order, the default first.
func TestEditorFontsAreCommanders(t *testing.T) {
	quoted := make([]string, 0, len(picture.Fonts()))
	for _, f := range picture.Fonts() {
		quoted = append(quoted, fmt.Sprintf("%q", f))
	}
	want := "var FONTS = [" + strings.Join(quoted, ", ") + "];"
	if js := page(t, "buttons.js"); !strings.Contains(js, want) {
		t.Errorf("buttons.js lacks %s", want)
	}
}

// TestTitleIsPlacedOnThePreview: the preview is dragged with the pointer
// and moved with the arrow keys, a choice is saved in the button's own
// fields, and the DisplayPad's preview is its whole key with the rim, with
// new buttons' titles in the middle.
func TestTitleIsPlacedOnThePreview(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range []string{
		`preview.addEventListener("pointerdown", function (e) {`,
		`preview.addEventListener("pointermove", function (e) {`,
		`preview.addEventListener("keydown", function (e) {`,
		"preview.tabIndex = 0;",
		`preview.setAttribute("aria-describedby", "bp-drag-note");`,
		`api.call("__pickFont")`,
		`api.call("importFont", { path: path })`,
		"pickError.font = FONT_FAILED;",
		"ed.draft.push(newButton(ed.page, position, dev.newTitle));",
		"return canonical([b.title, b.titleX, b.titleY, b.titleSize, b.font, b.label, b.color, b.symbol, b.picture, str(b.plugin), str(b.pluginValue), str(b.pluginText), numOrNull(b.pictureZoom), numOrNull(b.pictureX), numOrNull(b.pictureY)]);",
		`var BAND_TITLE = { x: 0.5, y: 130 / 148 };`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
	pad := page(t, "displaypad.js")
	for _, want := range []string{
		fmt.Sprintf("frame: { side: %d, margin: %d },", displaypad.Side, displaypad.Margin),
		"newTitle: { x: 0.5, y: 0.5 },",
	} {
		if !strings.Contains(pad, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	css := page(t, "app.css")
	for _, want := range []string{".bpreview.pad { width: 204px; aspect-ratio: 1 / 1; background: #000; }", "touch-action: none;"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
