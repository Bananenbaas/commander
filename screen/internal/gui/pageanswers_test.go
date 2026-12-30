// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"regexp"
	"strings"
	"testing"
)

// TestPagesGiveWhatIsAsked: the window goes through its pages in one order
// and asks each of them by the name of an answer. A page leaves out what it
// has nothing to say on, so a name that no page gives would go unnoticed.
func TestPagesGiveWhatIsAsked(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	if want := "var pages = [kb7Page, gamePages, mousePage, modulePages, settingsPage, updatesPage];"; strings.Count(app, want) != 1 {
		t.Errorf("app.js lacks %s", want)
	}
	given := map[string]bool{}
	for name, start := range map[string]string{
		"kb7page.js": "\n  return {\n", "gamepage.js": "\n  return {\n", "mousepage.js": "\n  return {\n", "modulepages.js": "\n  return {\n",
		"settings/page.js": "\n  return {\n", "app.js": "\n  var updatesPage = {\n",
	} {
		js := app
		if name != "app.js" {
			js = inCreate(t, name)
		}
		at := strings.LastIndex(js, start)
		if at < 0 {
			t.Errorf("%s gives no page", name)
			continue
		}
		answers, _, _ := strings.Cut(js[at:], "\n  };")
		for _, m := range regexp.MustCompile(`(\w+): `).FindAllStringSubmatch(answers, -1) {
			given[m[1]] = true
		}
		for _, always := range []string{"takes: ", "draw: "} {
			if !strings.Contains(answers, always) {
				t.Errorf("the page of %s does not give %s", name, always)
			}
		}
	}
	asked := regexp.MustCompile(`\bask\("(\w+)"`).FindAllStringSubmatch(app+page(t, "pages.js")+page(t, "drawing.js"), -1)
	if len(asked) == 0 {
		t.Error("the window asks its pages nothing")
	}
	for _, m := range asked {
		if !given[m[1]] {
			t.Errorf("the window asks its pages for %s, which none of them gives", m[1])
		}
	}
}
