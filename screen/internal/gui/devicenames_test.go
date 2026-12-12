// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// productLiterals are the texts of the window that may hold a device's
// product name: the product lines under a page's heading, which name the
// product and not the device, and the notice about a vendor's service,
// whose texts are written with the product's name and shown with the
// device's name as it is now (service.js, named).
var productLiterals = map[string]bool{
	"Logitech G703 LIGHTSPEED u00b7 wireless mouse":           true,
	"Mountain DisplayPad u00b7 12 buttons with a screen each": true,
	"DisplayPad":                          true,
	"G703":                                true,
	"Commander can't use the DisplayPad.": true,
	"This service also talks to the DisplayPad, so buttons and pictures can fail. Switching it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Select the ? to read more.":                                    true,
	"This service came with G HUB and can leave the G703's lighting off. Switching it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it to control Logitech devices from Windows Dynamic Lighting. Select the ? to read more.": true,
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
			if productLiterals[lit] {
				continue
			}
			for _, product := range []string{"KB7", "G703", "DisplayPad"} {
				if strings.Contains(lit, product) {
					t.Errorf("%s says %q, which names the %s by its product name", name, lit, product)
				}
			}
		}
	}
}

// TestStaticLinesFollowARename: a page's lines that name a device and are
// made once are drawn again with the page, so a rename shows at once. The
// Screen tab is drawn whenever the KB7's page shows it.
func TestStaticLinesFollowARename(t *testing.T) {
	if !strings.Contains(page(t, "app.js"), "screenEd.refresh();") {
		t.Error("app.js does not draw the Screen tab with the page")
	}
	for name, want := range map[string]string{
		"screen.js":   `var h = hintText();`,
		"defaults.js": `setText(resetBtn, resetButton());`,
		"mouse.js":    `setText(absent, notFound());`,
		"lighting.js": `setText(keepBright.text, "Keep " + devNames.possessive("kb7") + " brightness");`,
	} {
		if !strings.Contains(page(t, name), want) {
			t.Errorf("%s lacks %s", name, want)
		}
	}
}
