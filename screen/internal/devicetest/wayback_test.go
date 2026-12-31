// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTheTesterTellsWhetherUnpluggingHelped(t *testing.T) {
	const ask = "Unplug the mouse and plug it in again. Did your old lighting come back?"
	for answer, want := range map[string]struct {
		keys  []string
		brief string
		start bool
	}{
		"yes":            {[]string{"y"}, "yes", false},
		"no":             {[]string{"n"}, "no", true},
		"something else": {[]string{"o", "a rainbow"}, "something else: a rainbow", true},
	} {
		b := razerBench(t)
		closed := false
		b.press("1", "", "n", "n").then(key2{text: "n", after: 3e9}).then(key2{text: want.keys[0], after: 3e9, do: func() { closed = b.fakes[0].Closed }}).press(want.keys[1:]...).press("n", "")
		if code := b.run(); code != 0 {
			t.Fatalf("%s: code %d\n%s", answer, code, b.out.String())
		}
		if !closed {
			t.Errorf("%s: the mouse was still open while it was unplugged", answer)
		}
		wants(t, "screen", b.out.String(), "The Razer Basilisk V3 test is done.\nThe test never sent a command that saves colors on the mouse.\n\n"+ask+"\n"+textYesNoOther+"\n")
		wants(t, "report", b.report.String(), "Question: "+ask+"\n", "  Old lighting back after unplugging: "+want.brief+"\n")
		if got := strings.Contains(b.out.String(), textRazerStart+"\n"); got != want.start {
			t.Errorf("%s: names Synapse: %v", answer, got)
		}
		if strings.Contains(b.out.String(), "it isn't tested yet") {
			t.Errorf("%s: says that unplugging isn't tested", answer)
		}
	}
}

func TestSynapseComesFirstWhenTheTestStops(t *testing.T) {
	for _, keys := range [][]string{{"1", "", "stop", "n", ""}, {"1", "", "n", "n", "n", "stop", "n", ""}} {
		b := razerBench(t)
		b.press(keys...)
		b.run()
		want := "The test never sent a command that saves colors on the mouse.\n" + textRazerStart + "\nIf you don't have Razer Synapse, unplug the mouse and plug it in again. This may bring your old lighting back, but it isn't tested yet.\n"
		if n := strings.Count(b.report.String(), want); n != 1 {
			t.Errorf("%q: the way back is %d times in the report, want once:\n%s", keys, n, b.report.String())
		}
	}
}

func TestTheTesterTellsWhetherTheBoardLooksAsBefore(t *testing.T) {
	for key, want := range map[string]string{"y": "yes", "n": "no"} {
		b := asrockBench(t, "00 00 00 00 00 01 1e 1e 1e 1e 1e 1e 1e", "00", "00 00 00 00 00 01", asrockZones(nil)...)
		b.press("1", "", "1", "n", key, "n", "")
		if code := b.run(); code != 0 {
			t.Fatalf("code %d\n%s", code, b.out.String())
		}
		wants(t, "screen", b.out.String(), textPutBack+"\n\n"+textOldBack+"\n"+textYesNoOther+"\n")
		wants(t, "report", b.report.String(), "  Old lighting back after the test: "+want+"\n")
		if got := strings.Contains(b.out.String(), textASRockNotBack); got != (key == "n") {
			t.Errorf("%s: says what to do: %v", key, got)
		}
		if strings.Contains(b.out.String(), textASRockBack) {
			t.Error("asks to check the lighting twice")
		}
	}
}

func TestOtherColorsAreAskedOneByOne(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "", "", "", "", "", "3p", "2", "1", "4", "n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	equal(t, b.sent(), boardStart(), boardZone(1), boardZone(1), boardZone(2)[:2], boardZone(2)[6:], boardZone(3)[:2], boardZone(3)[6:])
	wants(t, "report", b.report.String(), "  Header 1: Other colors: green, red, another color (photo taken)\n", "  Header 1: green, red, another color (photo taken)\n",
		"Question: What color do you see on Header 1? Watch for 2 seconds before you answer.\n")
	if got := fmt.Sprint(b.steps()); got != "[[1 12] [2 12] [3 12] [4 12] [1 12] [2 12] [3 12] [4 12] [5 12] [9 12]]" {
		t.Errorf("steps %s", got)
	}
}

func TestOtherLightsCanChangeToo(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "", "", "", "", "", "2", "the cooler too", "n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wants(t, "screen", b.out.String(), "  1  The right colors: red, green, blue, off\n  2  "+textAnswerMore+"\n  3  Other colors\n", textWhichLights)
	wants(t, "report", b.report.String(), "  Header 1: "+textAnswerMore+": the cooler too\n")
}

func TestAPartThatGotNoColorHasNoTestColor(t *testing.T) {
	b := asrockBench(t, "00 00 00 00 00 01 01 1e 1e 1e 1e 1e 1e", "00", "00 00 00 00 00 03", asrockZones(map[int]string{1: "00 00 00 00 01 e3"})...)
	b.press("1", "", "?", "", "", "", "").then(key2{text: "1", after: 3 * time.Second, do: func() { b.running = []string{"AsrPolychromeRGB.exe"} }})
	b.press("s", "").then(key2{text: "s", after: 3 * time.Second, do: func() { b.running = nil }}).press("n", "n", "")
	b.run()
	for _, f := range b.fakes {
		for _, p := range f.Sent {
			if p[1] == 0x10 && p[3] == 1 {
				t.Fatalf("header 2 got % x", p[:10])
			}
		}
	}
	wants(t, "report", b.report.String(), "  RGB LED header 1: The right colors", "  RGB LED header 2: "+textNotTested+"\n", textPutBack)
	if strings.Contains(b.report.String(), "keep the last test color") {
		t.Error("a part without a color has the last test color")
	}
}
