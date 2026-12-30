// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

func TestAdvancedTabIsShared(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	tabs := inCreate(t, "tabs.js")
	onceIn(t, "tabs.js", `{ id: "advanced", label: "Advanced" }`)
	if got := strings.Count(app+tabs, `label: "Advanced"`); got != 1 {
		t.Errorf("app.js and tabs.js name the Advanced tab %d times, want 1", got)
	}
	inOrder(t, "advancedTab", fnBody(t, tabs, "tabs.js", "advancedTab", "name, notice, cards"), []string{
		`return cards || (notice && notice.installed()) ? list.concat([ADVANCED]) : list;`,
		`var list = cards ? cards() : [];`,
		`var service = notice ? notice.card() : null;`,
		`(service ? list.concat([service]) : list).forEach(function (c) {`,
		`node.querySelector('[role="tab"][aria-selected="true"]');`,
		`to.focus({ preventScroll: true });`,
	})
	if got := strings.Count(app, "tabBar: tabBar, advancedTab: advancedTab,"); got != 2 {
		t.Errorf("app.js hands advancedTab to %d kinds of page, want 2", got)
	}
	for file, made := range map[string]string{
		"displaypad.js": `var advanced = api.advancedTab(DEVICE, notice, null);`,
		"mouse.js":      `var advanced = api.advancedTab(DEVICE, notice, function () {`,
	} {
		js := page(t, file)
		for _, want := range []string{made, "advanced.tabs(TABS)", "advanced.node()", "advanced.refocus(node, key)"} {
			if got := strings.Count(js, want); got != 1 {
				t.Errorf("%s has %s %d times, want 1", file, want, got)
			}
		}
		for _, own := range []string{`"Advanced"`, "notice.card(", "notice.installed("} {
			if strings.Contains(js, own) {
				t.Errorf("%s has an Advanced tab of its own: %s", file, own)
			}
		}
	}
}

func TestServiceCard(t *testing.T) {
	js := strings.ReplaceAll(page(t, "service.js"), "\r\n", "\n")
	card := fnBody(t, js, "service.js", "card", "")
	inOrder(t, "card", card, []string{
		`var c = CASES[which()];`,
		`return null;`,
		`var sec = el("section", "section");`,
		`sec.appendChild(el("h2", "", dev.phrase));`,
		`sec.appendChild(boxOf(c));`,
	})
	if strings.Contains(card, "opts.shown") {
		t.Error("the card asks whether the page's notice shows")
	}
	inOrder(t, "service.js", js, []string{
		"      card: card,\n",
		"      installed: function () {\n        return which() !== \"\";\n",
		"      running: function () {\n        var c = CASES[which()];\n        return !!c && c.on === false && c !== CASES.automatic;\n",
		"      busy: function () {\n        return sv.switching || sv.busy;\n",
	})
}
