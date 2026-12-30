// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestOnlyTheHeadersOfTheBoardAreAskedAbout(t *testing.T) {
	b := asrockBench(t, "00 00 00 00 02 01 01 28 28 03 05 07 28", "00", "00 00 00 00 01 9d", asrockZones(nil)...)
	b.press("1", "", "2", "", "", "", "", "1", "n", "n", "y", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wants(t, "screen", b.out.String(), textHeaders+"\n1  RGB LED header 1\n2  Addressable header 1\n3  Addressable header 2\n4  Addressable header 3\n"+textConnections+"\n")
	wants(t, "report", b.report.String(), "Answer: 2\n",
		"  RGB LED header 1: "+textEmptyChannel+"\n  RGB LED header 2: "+textNoPart+"\n  addressable header 1: The right colors: red, green, blue, off\n  addressable header 2: "+textEmptyChannel+"\n",
		"The tester says that nothing is connected to addressable header 3.\n", "  the audio part or addressable header 3: "+textNoneTyped+"\n")
	colors := map[byte]bool{}
	for _, p := range b.fakes[0].Sent {
		if p[1] == 0x10 {
			colors[p[3]] = true
		}
	}
	if len(colors) != 3 || !colors[2] || !colors[4] || !colors[7] {
		t.Errorf("colors for parts %v", colors)
	}
}

func TestAControllerThatNamesItsPartsIsNotAskedAbout(t *testing.T) {
	b := nzxtBench(t, 0x2012, 64)
	b.setup = nzxtAnswers(t, 64, " 03 15 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00")
	b.press("1", "").press(zoneKeys...).press("", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if strings.Contains(b.out.String(), "Which channels") {
		t.Error("asks what the controller already said")
	}
	b = nzxtBench(t, 0x2012, 64)
	b.setup = func(f *Fake) { f.reads = nil }
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), fmt.Sprintf(textChannels, 3))
}

func TestADarkPartOfSomebodyWhoDidNotKnow(t *testing.T) {
	b := hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.press("1", "", "?", "n", "maybe", "n", "", "", "", "", "5", "y", "n", "?").press(zoneKeys...).press("", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wants(t, "screen", b.out.String(), "\nIs anything connected to channel 1?\n"+textYesNoUnknown+"\n")
	if n := strings.Count(b.out.String(), "Is anything connected to"); n != 4 {
		t.Errorf("asked %d times, want twice for channel 1 and once for channels 2 and 3", n)
	}
	wants(t, "report", b.report.String(),
		"  channel 1: nothing lit up (nothing is connected to it)\n  channel 2: nothing lit up (something is connected to it)\n  channel 3: nothing lit up (the tester doesn't know if something is connected to it)\n  channel 4: the colors were right\n",
		"Question: Is anything connected to channel 1?\n", "  channel 1: "+textNoneTyped+"; connected: no\n", "  channel 2: Nothing; connected: yes\n", "  channel 3: "+textNoneTyped+"; connected: unknown\n")

	b = hubBench(t, "LianLi-UNI FAN-SL-v1.8")
	b.press("1", "", "1", "n", "", "n", "")
	b.run()
	if strings.Contains(b.out.String(), "Is anything connected to") {
		t.Error("asks again about a channel that was chosen")
	}
}

func TestADarkPartIsAskedAboutAfterTheSecondTry(t *testing.T) {
	b := nzxtBench(t, 0x2012, 64)
	b.setup = func(f *Fake) { f.reads = nil }
	b.press("1", "", "?", "n", "n", "n", "n", "stop", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "  channel 1: nothing lit up. Second try: nothing lit up (nothing is connected to it)\n",
		"  channel 1: "+textNoneTyped+"; second form: "+textNoneTyped+"; connected: no\n")
}

func TestTheNumberOfStepsStaysTheSame(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "", "n", "", "", "", "", "r").press(zoneKeys...).press("n", "n", "")
	b.run()
	want := [][2]int{{1, 12}, {5, 12}, {6, 12}, {7, 12}, {8, 12}, {5, 12}, {6, 12}, {7, 12}, {8, 12}, {9, 12}}
	if got := b.steps(); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if n := strings.Count(b.out.String(), textDarkPart+"\n"); n != 2 {
		t.Errorf("says %d times that the rest of a part is skipped, want 2", n)
	}

	board, hub := featureDevice(), outputDevice(2, 0xe0, 353)
	board.Programs, hub.Programs = nil, board.Programs
	b = newBench(t, board, hub)
	b.press("all", "", "").then(key2{after: 3e9, do: func() { b.running = []string{"BoardStudio.exe"} }})
	b.press("s", "", "n", "n", "n").then(key2{after: 3e9, do: func() { b.running = nil }}).press("n", "n", "")
	b.run()
	want = [][2]int{{1, 16}, {2, 16}, {3, 16}, {1, 16}, {5, 16}, {9, 16}, {13, 16}}
	if got := b.steps(); !slices.Equal(got, want) {
		t.Errorf("a device put aside: %v, want %v\n%s", got, want, b.out.String())
	}

	b = newBench(t, hub, board)
	b.running = []string{"BoardStudio.exe"}
	b.press("all", "", "s", "", "n", "stop", "n", "")
	b.run()
	if got := b.steps(); !slices.Equal(got, [][2]int{{1, 16}, {5, 16}}) {
		t.Errorf("a device skipped at once: %v", got)
	}

	b = asrockBench(t, "00 00 00 00 02 01 01 28 28 03 05 07 28", "00", "00 00 00 00 01 9d", asrockZones(nil)...)
	b.press("1", "", "none", "n", "n", "y", "n", "")
	b.run()
	if got := b.steps(); !slices.Equal(got, [][2]int{{17, 32}, {29, 32}}) {
		t.Errorf("parts the board doesn't have: %v", got)
	}
}
