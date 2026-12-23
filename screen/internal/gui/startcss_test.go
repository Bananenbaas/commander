// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

// TestStartCSS checks that the window serves the sidebar's kept width as
// start.css, which index.html loads before any script runs, so the first
// paint has it; that another origin still gets 403; and that the embedded
// files are served as before.
func TestStartCSS(t *testing.T) {
	status, ctype, body := pageResource(AppOrigin+"/start.css", 300)
	if status != 200 || ctype != contentTypes[".css"] || string(body) != ":root { --side-w: 300px; }\n" {
		t.Errorf("start.css = %d %q %q", status, ctype, body)
	}
	if _, _, body := pageResource(AppOrigin+"/start.css", 0); strings.Contains(string(body), "--side-w") {
		t.Errorf("start.css without a width sets one: %q", body)
	}
	if status, _, _ := pageResource("https://example.com/start.css", 300); status != 403 {
		t.Errorf("start.css of another origin = %d, want 403", status)
	}
	if status, _, _ := Resource(AppOrigin + "/start.css"); status != 404 {
		t.Errorf("Resource serves start.css (%d): only the window makes it", status)
	}
	if status, _, _ := pageResource(AppOrigin+"/nothing.css", 300); status != 404 {
		t.Errorf("an unknown file = %d, want 404", status)
	}
	want, _, _ := Resource(AppOrigin + "/app.css")
	if got, _, _ := pageResource(AppOrigin+"/app.css", 300); got != want {
		t.Errorf("app.css = %d, want %d", got, want)
	}
	html := page(t, "index.html")
	app := strings.Index(html, `<link rel="stylesheet" href="app.css">`)
	start := strings.Index(html, `<link rel="stylesheet" href="start.css">`)
	script := strings.Index(html, "<script")
	if app < 0 || start < app || start > script {
		t.Error("index.html does not load start.css after app.css and before the scripts")
	}
}
