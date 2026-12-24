// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestStepsHaveBrowse: "Start a program" has Browse with its Program
// field, "Open" has Browse file and Browse folder with its field. In both
// they stand under the step's name, and the buttons wrap. A chosen full path
// goes in the field as typing it would, a cancel changes nothing, and one
// dialog is open at a time.
func TestStepsHaveBrowse(t *testing.T) {
	js := page(t, "buttons.js")
	for _, want := range []string{
		`add(body, withBrowse(prog, "run", [["Browse", "__pickProgram"]]), args);`,
		`add(body, withBrowse(target, "open", [["Browse file", "__pickFile"], ["Browse folder", "__pickFolder"]]));`,
		// The small helper button, kept with its field.
		`var b = smallBtn(p[0]);`,
		`var group = el("span", "bstep-path");`,
		`var btns = el("span", "bstep-browse");`,
		// Clicked while its step is not selected, it still answers.
		`b.addEventListener("mousedown", function (e) {`,
		`b.focus();`,
		// Choosing, as Browse on the game profile page.
		`var shown = on ? "Choosing" : text;`,
		`b.setAttribute("aria-label", shown + ", step " + (i + 1));`,
		`b.setAttribute("aria-busy", "true");`,
		`b.setAttribute("aria-disabled", "true");`,
		`busy(x.node, !!stepPick && stepPick.step === i && stepPick.call === x.call, x.text, i);`,
		// One dialog at a time, shared with the pictures and the font.
		`pickBusy = "step";`,
		`stepPick = { step: i, call: call };`,
		`api.call(call).then(function (res) {`,
		// The full path, through the same edit as typing in the field.
		`var path = res && typeof res.path === "string" ? res.path : "";`,
		`edit("action", function (x) {`,
		`x.steps[i][field] = path;`,
		`stepPickError = { step: i, text: api.plainError("Could not open the file dialog", err) };`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
	// The game profile page keeps the program's name only.
	if games := page(t, "games.js"); !strings.Contains(games, `var name = fileName(res && res.path);`) {
		t.Error("games.js no longer keeps the program's name only")
	}
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".bstep-path > .binput.bwide { flex: 1 1 140px; }",
		".bstep-path {\n  display: flex;\n  flex: 1 1 100%;\n  flex-wrap: wrap;",
		".bstep-browse { display: flex; flex: 0 1 auto; flex-wrap: wrap; gap: 6px 8px; min-width: 0; }",
		".bstep-browse > .bsmall { max-width: 100%; white-space: normal; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}

func TestStepNameWrapsBesideItsButtons(t *testing.T) {
	css := strings.ReplaceAll(page(t, "app.css"), "\r\n", "\n")
	for _, want := range []string{
		".bstep-what.bstep-help { cursor: help; }",
		".bstep-last { white-space: nowrap; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
	js := page(t, "buttons.js")
	for _, want := range []string{
		`var last = el("span", "bstep-last", text.slice(at));`,
		`last.appendChild(mark);`,
		`node.appendChild(last);`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("buttons.js lacks %s", want)
		}
	}
}

func TestListsCutLongNames(t *testing.T) {
	css := page(t, "app.css")
	if want := "select.binput { min-width: 0; max-width: 100%; text-overflow: ellipsis; }"; !strings.Contains(css, want) {
		t.Errorf("app.css lacks %s", want)
	}
	app := page(t, "app.js")
	for _, want := range []string{
		`document.addEventListener("mouseover", function (e) {`,
		`e.target.closest("select.binput")`,
		`var cut = whole.offsetWidth > list.offsetWidth;`,
		`list.title = text;`,
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	for _, name := range []string{"app.js", "buttons.js", "defaults.js", "displaypad.js", "games.js", "lightadv.js", "lighting.js", "lightparts.js", "motherboard.js", "mouse.js", "profile.js", "screen.js", "service.js"} {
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
		`var bars = [[bar, true], [saving, false]].filter(function (b) {`,
		`var give = Math.min(heightLacking(page), full.height * STAGE_GIVES);`,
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
	for _, want := range []string{"--lcanvas-min: 420px;", "clamp(var(--lcanvas-min), "} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css lacks %s", want)
		}
	}
}
