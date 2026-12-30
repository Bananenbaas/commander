// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"fmt"
	"strings"
	"testing"
)

// productLiterals are the texts of the window that may hold a device's
// product name: the product lines under a page's heading, which name the
// product and not the device, and the notice about a vendor's service,
// whose texts are written with the product's name and shown with the
// device's name as it is now (service.js, named). The keys are the texts as
// the window shows them; productLiteral matches them as the source writes
// them, with a character or its \u escape.
var productLiterals = map[string]bool{
	"Logitech G703 LIGHTSPEED · wireless mouse":           true,
	"Mountain DisplayPad · 12 buttons with a screen each": true,
	"DisplayPad":                          true,
	"G703":                                true,
	"Commander can't use the DisplayPad.": true,
	"This service also talks to the DisplayPad, so the DisplayPad's buttons and pictures may not work. Turning it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Select the ? to read more.":               true,
	"This service comes with G HUB and can keep the G703's lighting off. Turning it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it to control Logitech devices from Windows Dynamic Lighting. Select the ? to read more.": true,
}

// TestTextsNameDevicesByTheirName: no text of the window writes the KB7,
// the G703 or the DisplayPad by its product name. Each takes the name the
// device has now from the naming functions (docs/UI-TEXT.md, "A device's
// name in a text"), so a renamed device is named the same way everywhere.
func TestTextsNameDevicesByTheirName(t *testing.T) {
	for _, name := range textPages {
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		for _, lit := range jsStrings(t, name, page(t, name)) {
			if !isText(lit) && !strings.Contains(lit, " ") {
				continue
			}
			if _, ok := productLiteral(lit); ok {
				continue
			}
			for _, product := range []string{"KB7", "G703", "DisplayPad", "X570", "AORUS"} {
				if strings.Contains(lit, product) {
					t.Errorf("%s says %q, which names the %s by its product name", name, lit, product)
				}
			}
		}
	}
}

// productLiteral is the key of productLiterals that lit is, as jsStrings
// reads it from the source: as written, or with each character outside
// ASCII written as a \u escape, whose backslash jsStrings drops.
func productLiteral(lit string) (string, bool) {
	for k := range productLiterals {
		if lit == k || lit == asReadEscaped(k) {
			return k, true
		}
	}
	return "", false
}

// asReadEscaped is s with each character outside ASCII as jsStrings reads
// its \u escape: "u00b7" for "·".
func asReadEscaped(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 {
			b.WriteRune(r)
			continue
		}
		fmt.Fprintf(&b, "u%04x", r)
	}
	return b.String()
}

// TestProductLiteralsAreUsed: each text the allow-list lets through is in a
// page, so the list holds what the window shows and nothing else.
func TestProductLiteralsAreUsed(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range textPages {
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		for _, lit := range jsStrings(t, name, page(t, name)) {
			if k, ok := productLiteral(lit); ok {
				seen[k] = true
			}
		}
	}
	for k := range productLiterals {
		if !seen[k] {
			t.Errorf("no page says %q", k)
		}
	}
	if _, ok := productLiteral("Logitech G703 LIGHTSPEED u00b7 wireless mouse"); !ok {
		t.Error("the source's escape of the middle dot is not matched")
	}
}

// TestStaticLinesFollowARename: a page's lines that name a device and are
// made once are drawn again with the page, so a rename shows at once. The
// Screen tab is drawn whenever the KB7's page shows it.
func TestStaticLinesFollowARename(t *testing.T) {
	if !strings.Contains(page(t, "kb7tabs.js"), "screenEd.refresh();") {
		t.Error("kb7tabs.js does not draw the Screen tab with the page")
	}
	for name, want := range map[string]string{
		"screen.js":   `var h = hintText();`,
		"defaults.js": `setText(resetBtn, resetButton());`,
		"mouse.js":    `kids.push(api.refusedNotice(DEVICE) || api.awayNotice(DEVICE, FIND_IT));`,
		"lighting.js": `setText(keepBright.text, "Use the brightness set on " + devNames.inSentence("kb7"));`,
	} {
		if !strings.Contains(page(t, name), want) {
			t.Errorf("%s lacks %s", name, want)
		}
	}
}

// TestCapitalKeepsAGivenName: the one rule that starts a line of
// Commander's with a capital letter leaves a line alone that starts with
// the whole name a user gave a device ("keys not connected"), so the
// sidebar's foot, a popover and the Advanced tab show the name as typed and
// a screen reader hears the state after the row's name once. A name that is
// only the start of a word ("Key" before "Keys") does not count. The
// Advanced tab uses the window's rule, not a copy.
func TestCapitalKeepsAGivenName(t *testing.T) {
	words := inCreate(t, "wording.js")
	for _, want := range []string{
		"  function capital(s) {\n    if (!s || startsWithGivenName(s)) {\n      return s;\n    }\n    return capitalFirst(s);\n  }",
		`var ids = ["kb7"].concat(mods.map(function (m) {`,
		`return n.given && s.indexOf(n.name) === 0 && !/[\p{L}\p{N}]/u.test(s.charAt(n.name.length));`,
		// The reason after a lead, as api.sentences and plainError join them.
		"      b = capital(b);",
	} {
		if !strings.Contains(words, want) {
			t.Errorf("wording.js lacks %s", want)
		}
	}
	onceIn(t, "status.js", "text = capital(str(st.status));")
	// The row's name is stripped from the first line for a screen reader.
	onceIn(t, "sidebar.js", "if (line.indexOf(name + \" \") === 0) {")
	onceIn(t, "devicemarks.js", "var status = capital(str(st.status));", "var reason = capital(str(st.error));")
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js")
	for _, want := range []string{
		"names: NAMES, capital: capital,",
		// The lines from Go that go through it.
		"var why = capital(plainText(str(kb.saveError)).trim());",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app.js lacks %s", want)
		}
	}
	if n := strings.Count(app+words, "toUpperCase()"); n != 1 {
		t.Errorf("app.js and wording.js capitalize in %d places, want 1: capitalFirst", n)
	}
	defs := page(t, "defaults.js")
	if strings.Contains(defs, "function capital(") || strings.Contains(defs, "toUpperCase()") {
		t.Error("defaults.js capitalizes by a rule of its own")
	}
	if !strings.Contains(defs, "var capital = api.capital;") {
		t.Error("defaults.js does not use the window's capital")
	}
}
