// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

func TestGameProfileKeepsTheNameOfItsProgram(t *testing.T) {
	if games := page(t, "games.js"); !strings.Contains(games, `var name = fileName(res && res.path);`) {
		t.Error("games.js no longer keeps the program's name only")
	}
}

func TestListsCutLongNames(t *testing.T) {
	css := page(t, "app.css")
	if want := "select.binput { min-width: 0; max-width: 100%; text-overflow: ellipsis; }"; !strings.Contains(css, want) {
		t.Errorf("app.css lacks %s", want)
	}
	frame := page(t, "frame.js")
	for _, want := range []string{
		`document.addEventListener("mouseover", function (e) {`,
		`e.target.closest("select.binput")`,
		`var cut = whole.offsetWidth > list.offsetWidth;`,
		`list.title = text;`,
	} {
		if !strings.Contains(frame, want) {
			t.Errorf("frame.js lacks %s", want)
		}
	}
	for _, name := range append([]string{"app.js", "buttons/fields.js", "defaults.js", "displaypad.js", "games.js", "lightadv.js", "lighting.js", "lightparts.js", "motherboard.js", "mouse.js", "mixer.js", "screen.js", "service.js"}, takenOut...) {
		for _, line := range strings.Split(page(t, name), "\n") {
			if strings.Contains(line, `el("select"`) && !strings.Contains(line, `el("select", "binput`) {
				t.Errorf("%s has a list without the class binput: %s", name, strings.TrimSpace(line))
			}
		}
	}
}

func TestLightingPictureGivesHeight(t *testing.T) {
	js := strings.ReplaceAll(page(t, "lighting.js"), "\r\n", "\n")
	for _, want := range []string{
		`getPropertyValue("--lcanvas-min")`,
		`if (place === fittedFor && (isDirty() || rec || ed.picking || ed.notes.length > 0)) {`,
		`var bars = [bar, saving].filter(Boolean).map(function (b) {`,
		`var give = Math.min(Math.max(0, now.tallest - now.room), full.height * STAGE_GIVES);`,
		`dock.style.setProperty("--dock-rest", now.room + full.height - height + "px");`,
		`ed.draft.light.layers.forEach(function (l, i) {`,
		"          api.onDirtyChange(dirty);\n        }\n      }\n      fitStage();\n",
		"      geom = null;\n      fitStage();\n",
		`new window.ResizeObserver(fitStage).observe(dock);`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("lighting.js lacks %q", want)
		}
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{"--lcanvas-min: 396px;", "clamp(var(--lcanvas-min), "} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
