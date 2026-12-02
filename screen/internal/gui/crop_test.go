// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// cropTexts are the texts of choosing what part of a picture shows, as the
// owner approved them in docs/design/picture-crop.md.
var cropTexts = []string{
	"Drag the picture to choose what shows.",
	"Zoom",
	"Fit", "Fill", "Reset picture",
}

// section is the part of js from the line from up to the line to.
func section(t *testing.T, name, js, from, to string) string {
	t.Helper()
	a := strings.Index(js, from)
	if a < 0 {
		t.Fatalf("%s lacks %q", name, from)
	}
	b := strings.Index(js[a:], to)
	if b < 0 {
		t.Fatalf("%s lacks %q after %q", name, to, from)
	}
	return js[a : a+b]
}

// TestCropTexts: the button editor writes the approved texts once, its
// crop controls and the DisplayPad's lock picture say nothing else, and
// the DisplayPad page takes them from the editor.
func TestCropTexts(t *testing.T) {
	js := page(t, "buttons.js")
	texts := section(t, "buttons.js", js, "// The texts of choosing what part of a picture shows", "// dragSignal tells")
	for _, want := range cropTexts {
		if !strings.Contains(texts, `"`+want+`"`) {
			t.Errorf("buttons.js lacks %q", want)
		}
	}
	allowed := map[string]bool{}
	for _, s := range cropTexts {
		allowed[s] = true
	}
	// Not shown: the keys the previews answer and the space between class
	// names.
	for _, s := range []string{"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", " "} {
		allowed[s] = true
	}
	for _, part := range []struct{ name, js, from, to string }{
		{"buttons.js", js, "// The texts of choosing what part of a picture shows", "// dragSignal tells"},
		{"buttons.js", js, "// What part of the own picture shows: the preview", `add(pictureBox, el("p", "note",`},
		{"displaypad.js", page(t, "displaypad.js"), "// What part of the lock picture shows", "lockCard.appendChild(lockHint);"},
	} {
		for _, lit := range jsStrings(t, part.name, section(t, part.name, part.js, part.from, part.to)) {
			if isText(lit) && !allowed[lit] && lit != "Could not use this file" {
				t.Errorf("%s says %q, which is not an approved text", part.name, lit)
			}
		}
	}
	pad := page(t, "displaypad.js")
	for _, s := range cropTexts {
		if strings.Contains(pad, `"`+s+`"`) {
			t.Errorf("displaypad.js writes %q itself, not the editor's", s)
		}
	}
	for _, want := range []string{"L.CROP_TEXTS.drag", "L.CROP_TEXTS.zoom", "L.CROP_TEXTS.fit", "L.CROP_TEXTS.fill", "L.CROP_TEXTS.reset"} {
		if !strings.Contains(pad, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
}

// TestCropIsWired: the button keeps its crop in its own fields, which go
// to Commander for the picture and are cleared with the picture; the
// frame comes from Commander's drawing; the lock picture is drawn and
// saved with its crop; and the window's redraws wait for a drag on a
// preview.
func TestCropIsWired(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range []string{
		`symbol: "", picture: "", pictureZoom: null, pictureX: null, pictureY: null,`,
		"look.pictureZoom = numOrNull(b.pictureZoom);",
		"frames[look.picture] = res.picture;",
		`cropPreview.addEventListener("pointerdown", function (e) {`,
		`cropPreview.addEventListener("keydown", function (e) {`,
		"cropPreview.tabIndex = 0;",
		`cropPreview.setAttribute("aria-describedby", "bp-crop-note");`,
		`zoomHead.htmlFor = "bp-zoom";`,
		"setZoom(fillZoom(f));",
		`edit("picture", noCrop);`,
		"x.picture = \"\";\n          noCrop(x);",
		"rim: d.frame && d.frame.side > 0 ? d.frame.margin / d.frame.side : 0,",
		"dragSignal(true);",
		"dragSignal(false);",
		"holdRedraws(zoomIn);",
	} {
		if !strings.Contains(strings.ReplaceAll(js, "\r\n", "\n"), want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
	pad := page(t, "displaypad.js")
	for _, want := range []string{
		`api.call("renderLockPicture", { picture: s.lockPicture, zoom: s.lockZoom, x: s.lockX, y: s.lockY })`,
		"lockZoom: pg.draft.lockZoom, lockX: pg.draft.lockX, lockY: pg.draft.lockY",
		"lockZoom: numOrNull(p.lockZoom), lockX: numOrNull(p.lockX), lockY: numOrNull(p.lockY)",
		`var cropPreview = el("div", "bpreview lock");`,
		"L.dragSignal(true);",
		"L.holdRedraws(zoomIn);",
	} {
		if !strings.Contains(pad, want) {
			t.Errorf("displaypad.js lacks %s", want)
		}
	}
	app := page(t, "app.js")
	for _, want := range []string{`document.addEventListener("previewdragstart", function () {`, `document.addEventListener("previewdragend", function () {`} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	css := page(t, "app.css")
	for _, want := range []string{".bpreview.lock { width: 100%; max-width: 480px; aspect-ratio: 800 / 240; background: #000; }", ".bpreview-rim {"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
