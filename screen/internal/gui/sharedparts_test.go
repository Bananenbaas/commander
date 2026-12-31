// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"os"
	"regexp"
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

func TestEveryWordAndPartOfTheButtonsIsUsed(t *testing.T) {
	used := map[string]string{}
	for _, name := range textPages {
		if strings.HasSuffix(name, ".js") && name != "buttons/words.js" {
			used[name] = page(t, name)
		}
	}
	arithmetic, err := os.ReadFile("browsertest/buttonpicture_test.go")
	if err != nil {
		t.Fatal(err)
	}
	isUsed := func(name, but string) bool {
		is := regexp.MustCompile(`(\.|")` + name + `\b`)
		for in, src := range used {
			if in != but && is.MatchString(src) {
				return true
			}
		}
		return but == "buttons/crop.js" && is.Match(arithmetic)
	}
	for _, m := range regexp.MustCompile(`(?m)^    (\w+): `).FindAllStringSubmatch(page(t, "buttons/words.js"), -1) {
		if m[1] != "page" && !isUsed(m[1], "") {
			t.Errorf("no script uses the text %s of buttons/words.js", m[1])
		}
	}
	for name, src := range used {
		for _, m := range regexp.MustCompile(`(?s)window\.Commander\w+ = \{([^{}]*)\};`).FindAllStringSubmatch(src, -1) {
			for _, part := range regexp.MustCompile(`(\w+): `).FindAllStringSubmatch(m[1], -1) {
				if strings.HasPrefix(name, "buttons/") && !isUsed(part[1], name) {
					t.Errorf("only %s itself uses %s, which it hands to the other scripts", name, part[1])
				}
			}
		}
	}
}

func saidOnlyIn(t *testing.T, home string, texts ...string) {
	t.Helper()
	for _, name := range textPages {
		src := page(t, name)
		for _, text := range texts {
			if has := strings.Contains(src, text); has != (name == home) {
				t.Errorf("%s says %q: %v, and it belongs in %s alone", name, text, has, home)
			}
		}
	}
}

func TestLightingPagesShareTheirControls(t *testing.T) {
	saidOnlyIn(t, "lightpage.js", "You haven't set any lighting here yet. Choose an effect to start.", "'s lighting. Choose an effect to give it its own.")
	for _, name := range []string{"everest.js", "devicepage.js"} {
		js := page(t, name)
		if !strings.Contains(js, "window.CommanderLightPage.create(el, kit, {") {
			t.Errorf("%s doesn't use the shared controls", name)
		}
		for _, own := range []string{`"lcolor"`, `"ltiles"`, `"Remove lighting"`, "kit.slider("} {
			if strings.Contains(js, own) {
				t.Errorf("%s makes %s itself", name, own)
			}
		}
	}
}

func TestDevicePagesShareTheirNotices(t *testing.T) {
	saidOnlyIn(t, "work.js", "will get your changes when you connect it.")
	saidOnlyIn(t, "kb7saved.js", "will get your changes when you restore your Commander settings.")
	onceIn(t, "devicemarks.js", "return deviceName(id) + NOT_CONNECTED;")
	app := strings.ReplaceAll(page(t, "app.js"), "\r\n", "\n") + inCreate(t, "work.js") + inCreate(t, "pagenotices.js")
	for _, want := range []string{
		`return "Saved. " + deviceAtStart(id) + " will get your changes when you connect it.";`,
		`return notices.problem(id, failedLines(id)) || notices.away(id, [notConnectedText(id) + "."].concat(advice || []));`,
		`return d.failed ? ["Commander can't use " + deviceInSentence(id) + ".", IN_LOG] : [];`,
		"savedLater: savedLaterText, folderBanner: folderBanner, problemNotice: notices.problem, refusedNotice: refusedNotice, awayNotice: awayNotice,",
		"names: NAMES, problemNotice: notices.problem, refusedNotice: refusedNotice, awayNotice: awayNotice,",
		"return notices.problem(id, refusedLines(id));",
	} {
		if n := strings.Count(app, want); n != 1 {
			t.Errorf("app.js, work.js, and pagenotices.js have %s %d times, want 1", want, n)
		}
	}
	for _, name := range []string{"displaypad.js", "motherboard.js"} {
		js := page(t, name)
		for _, want := range []string{"api.savedLater(DEVICE)", "api.folderBanner("} {
			if !strings.Contains(js, want) {
				t.Errorf("%s lacks %s", name, want)
			}
		}
		for _, own := range []string{`" not connected."`, "Could not read the configuration folder"} {
			if strings.Contains(js, own) {
				t.Errorf("%s words %q itself", name, own)
			}
		}
	}
	for _, name := range []string{"displaypad.js", "motherboard.js", "mouse.js"} {
		js := page(t, name)
		for _, want := range []string{"api.refusedNotice(DEVICE)", "api.awayNotice(DEVICE", "api.problemNotice(DEVICE, "} {
			if !strings.Contains(js, want) {
				t.Errorf("%s does not show the shared notice %s", name, want)
			}
		}
		if strings.Contains(js, `"banner"`) {
			t.Errorf("%s makes a notice of its own form", name)
		}
	}
	for _, name := range textPages {
		for _, text := range []string{"is connected, but Commander", "Check for a Commander update", "select Help to report"} {
			if strings.Contains(page(t, name), text) {
				t.Errorf("%s says %q itself: Commander sends the sentences", name, text)
			}
		}
	}
	if n := literals(t, "pagenotices.js", "Could not read the configuration folder"); n != 1 {
		t.Errorf("pagenotices.js has the folder banner's head %d times, want 1", n)
	}
}
