// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"strings"
	"testing"
)

func TestLightPartsAreShared(t *testing.T) {
	for _, name := range []string{"mouse.js", "motherboard.js"} {
		js := page(t, name)
		if !strings.Contains(js, "window.CommanderLightParts.create(el)") {
			t.Errorf("%s does not use the shared parts of a Lighting tab", name)
		}
		for _, own := range []string{`"lpart-name"`, `"ltile-bar"`, `"ltile-name"`, `"ldot"`, `"lfld"`, `"lrange-val"`} {
			if strings.Contains(js, own) {
				t.Errorf("%s makes %s itself", name, own)
			}
		}
	}
	for _, lit := range jsStrings(t, "lightparts.js", page(t, "lightparts.js")) {
		if isText(lit) && !strings.HasPrefix(lit, " ") {
			t.Errorf("lightparts.js says %q: the texts are the page's", lit)
		}
	}
}

func TestDevicePagesShareTheirNotices(t *testing.T) {
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n")
	for _, want := range []string{
		`return "Saved. It goes to " + deviceInSentence(id) + " when it is connected.";`,
		"return deviceName(id) + NOT_CONNECTED;",
		`return notConnectedText(id) + ".";`,
		"savedLater: savedLaterText, folderBanner: folderBanner, problemNotice: problemNotice,",
	} {
		if n := strings.Count(app, want); n != 1 {
			t.Errorf("app.js has %s %d times, want 1", want, n)
		}
	}
	for _, name := range []string{"displaypad.js", "motherboard.js"} {
		js := page(t, name)
		for _, want := range []string{"api.savedLater(DEVICE)", "api.notConnected(DEVICE)", "api.folderBanner("} {
			if !strings.Contains(js, want) {
				t.Errorf("%s lacks %s", name, want)
			}
		}
		for _, own := range []string{"when it is connected", `" not connected."`, "Could not read the configuration folder"} {
			if strings.Contains(js, own) {
				t.Errorf("%s words %q itself", name, own)
			}
		}
	}
	if n := literals(t, "app.js", "Could not read the configuration folder"); n != 1 {
		t.Errorf("app.js has the folder banner's head %d times, want 1", n)
	}
}
