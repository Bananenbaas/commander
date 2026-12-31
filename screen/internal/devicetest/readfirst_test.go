// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func krakenReads(request []byte) []byte { return []byte{request[0] + 1, request[1]} }

func TestTheReadsComeBeforeTheFirstColor(t *testing.T) {
	b := newBench(t, deviceOf(t, 0x1532, 0x0099), deviceOf(t, 0x048d, 0x5711), deviceOf(t, 0x0cf2, 0xa100), deviceOf(t, 0x1e71, 0x2012))
	b.cs = append(b.cs, nzxtCollection(0x300c, 64, []byte{0x10, 0x30, 0x74}, []byte{0x11, 0x31, 0x75}),
		device.HIDCollection{Path: "a", Vendor: 0x1b1c, Product: 0x1c1f, Name: "HX1500i Power Supply", Interface: -1, Number: -1, InputLen: 65, OutputLen: 65})
	all := b.reads(func(request []byte) []byte {
		if request[0] == 0 {
			return razerAnswers(request)
		}
		return krakenReads(request)
	})
	b.press("all", "", "stop", "n", "")
	if code := b.run(); code != 1 {
		t.Errorf("code %d", code)
	}
	if len(*all) != 2 {
		t.Errorf("read %d devices as the device test does, want the mouse and the cooler", len(*all))
	}
	before, _, _ := strings.Cut(b.report.String(), "turns red")
	wants(t, "report before the first color", before,
		"Device Razer Basilisk V3 (1532:0099)", "\nRazer requests (", "  firmware (00 81): v0.0\n",
		"Device Gigabyte lighting controller (048d:5711)", "Read: information about the controller\n", "sent feature report cc 60 + 62 x 00\n",
		"Device Lian Li UNI FAN SL controller (0cf2:a100)", "output report e0",
		"Device NZXT RGB Controller (1e71:2012)", "\nKraken requests (", "Device HX1500i Power Supply (1b1c:1c1f)")
	if n := strings.Count(b.report.String(), ", release "); n != 6 {
		t.Errorf("%d devices in the report, want 6", n)
	}
}

func TestADeviceNextToItsMakersProgramIsRead(t *testing.T) {
	b := newBench(t, deviceOf(t, 0x1532, 0x0099), deviceOf(t, 0x1532, 0x0287), deviceOf(t, 0x0fd9, 0x006c), deviceOf(t, 0x048d, 0x5711))
	b.cs[1].FeatureLen = 91
	b.running = []string{"RazerAppEngine.exe", "StreamDeck.exe", "RGBFusion.exe"}
	all := b.reads(razerAnswers)
	b.press("all", "").press(slices.Repeat([]string{"s", ""}, 4)...).press("s", "", "s", "", "s", "", "s", "n", "")
	b.run()
	if b.opened != 0 || len(b.early) != 0 || len(*all) != 3 {
		t.Errorf("opened %d and %d times for colors, %d times for the reads", b.opened, len(b.early), len(*all))
	}
	wants(t, "report", b.report.String(), "  firmware (00 81): v0.0\n", "OpenRazer lists it as BLACKWIDOW_V4", "\nStream Deck requests (",
		"Not everything has been read yet (running: RGB Fusion). The color test will try again.\n", "  the logo: "+textNotTested)
	wants(t, "screen", b.out.String(), "The report now has the information from the Razer Basilisk V3.\n", "The report now has the information from Windows about the Gigabyte lighting controller.\n")
}

func TestTwoOfTheSameDeviceAreEachRead(t *testing.T) {
	b := razerBench(t)
	second := b.cs[1]
	second.Path = "the second mouse"
	b.cs = append(b.cs, second)
	all := b.reads(razerAnswers)
	b.press("all", "", "stop", "n", "")
	b.run()
	if len(*all) != 2 || (*all)[0].c.Path != "the mouse's colors" || (*all)[1].c.Path != "the second mouse" {
		t.Errorf("read %d devices, or one of them twice", len(*all))
	}
}

func TestASilentColorDeviceIsNotSentAway(t *testing.T) {
	b := razerBench(t)
	b.reads(nil)
	b.press("1", "", "n", "n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d", code)
	}
	wants(t, "screen", b.out.String(), "The Razer Basilisk V3 didn't answer.\n\nNext: the Razer Basilisk V3.\n")
	wants(t, "report", b.report.String(), "  the logo: "+textNoneTyped)
}

func TestAnNZXTControllerIsNotOpenedBeforeThePumpIsRead(t *testing.T) {
	c := pumpBench(t, 0x300c, 64, bothNZXT(t)...)
	c.press("1 2", "", "stop", "n", "")
	c.run()
	if len(c.early) != 0 || c.order[0] != "300c" {
		t.Errorf("%d devices opened early, %s first", len(c.early), c.order[0])
	}
}

func TestAChosenKrakenGetsNothingAfterAnAlarm(t *testing.T) {
	for name, answer := range map[string]string{"stopped": pumpStopped, "no reading": pumpNothing} {
		c := pumpBench(t, 0x3012, 512, bothNZXT(t)[0])
		all := c.reads(krakenReads)
		reads := -1
		c.press("all", "", "").then(key2{after: 3 * time.Second, do: func() { c.answer, reads = answer, len(*all) }})
		c.startCAM(time.Hour).press("n", "")
		if code := c.run(); code != 0 {
			t.Fatalf("%s: code %d\n%s", name, code, c.out.String())
		}
		if len(*all) != 1 || reads != 1 {
			t.Fatalf("%s: read %d times, %d before the alarm", name, len(*all), reads)
		}
		wantSent(t, (*all)[0].sent, 512, "10 01", "74 01")
		_, after, _ := strings.Cut(c.out.String(), "To be safe, ")
		if after == "" || strings.Contains(after, "Reading the ") {
			t.Errorf("%s: after the alarm:\n%s", name, after)
		}
	}
}

func TestStoppingDuringTheReads(t *testing.T) {
	b := newBench(t, featureDevice(), outputDevice(2, 0xe0, 353))
	b.press("all", "").then(key2{text: ""}).then(key2{text: "Stop"}).press("n", "")
	if code := b.run(); code != 1 || b.opened != 0 || len(b.early) != 1 {
		t.Errorf("code %d, opened %d and %d times", code, len(b.early), b.opened)
	}
	wants(t, "screen", b.out.String(), textStopped, textNothingShown)
}

func TestTheSummaryTellsWhatWasNotRead(t *testing.T) {
	b := newBench(t)
	b.cs = []device.HIDCollection{
		{Path: "a", Vendor: 0x1b1c, Product: 0x1c1f, Name: "A power supply", Interface: -1, Number: -1},
		{Path: "b", Vendor: 0x1038, Product: 0x12e5, Name: "Headphones", Interface: -1, Number: -1},
	}
	b.press("all", "").then(key2{text: "stop"}).press("n", "")
	b.run()
	wants(t, "report", b.report.String(), "A power supply (1b1c:1c1f): The report now has the information from Windows about the A power supply.\nHeadphones (1038:12e5): not read\n")
}

func TestTheReportHasTheNameWindowsGives(t *testing.T) {
	b := hubBench(t, "LianLi-UNI FAN-SL-v1.7")
	b.press("1", "", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "Device Lian Li UNI FAN SL controller (0cf2:a100), release 0100\nWindows calls it: LianLi-UNI FAN-SL-v1.7\n")
	b = keyboardBench(t)
	b.cs[2].Name = "Jane's lamps"
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "\nWindows calls it: RzVirt_01, (name left out)'s lamps\n")
	if got := (System{}).windowsNames([]device.HIDCollection{{}}); got != "" {
		t.Errorf("without a name: %q", got)
	}
}

func TestANameThatLooksLikeAByteLeavesTheAnswersWhole(t *testing.T) {
	b := newBench(t)
	b.sys.Personal = []string{"Ed", "Eddy"}
	b.cs = []device.HIDCollection{{Path: "a", Vendor: 0x1532, Product: 0x007d, Name: "Ed's mouse", Interface: 0, Number: -1, FeatureLen: 91}}
	b.reads(func(request []byte) []byte {
		a := razerAnswers(request)
		a[9] = 0xed
		a[89] = razerSum(a)
		return a
	})
	b.press("1", "", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "answer 00 02 3f 00 00 00 02 00 81 ed 00 + 78 x 00", "Windows calls it: (name left out)'s mouse")
}

func TestTwoRazerDevicesInARow(t *testing.T) {
	b := newBench(t, deviceOf(t, 0x1532, 0x0099), deviceOf(t, 0x1532, 0x0287))
	b.press("all", "").press("n", "n", "").press("n", "n", "n", "y").press("n", "")
	if code := b.run(); code != 0 {
		t.Errorf("code %d\n%s", code, b.out.String())
	}
	wants(t, "screen", b.out.String(),
		"Unplug the keyboard and plug it in again. Did your old lighting come back?\n"+textYesNoOther+"\n"+textRazerStart+"\n",
		"Unplug the mouse and plug it in again. Did your old lighting come back?\n"+textYesNoOther+"\n\n")
}

func TestShortDevicesGoFirstAndCAMStaysClosedBriefly(t *testing.T) {
	devs := AllDevices()
	var cs []device.HIDCollection
	for _, d := range devs {
		cs = append(cs, d.Example)
	}
	var got []string
	for _, j := range (System{Devices: devs}).jobsFrom(cs) {
		got = append(got, j.ids)
	}
	want := []string{"1532:0287", "0fd9:006c", "1532:0099", "048d:8297", "0cf2:a100", "26ce:01a2", "1e71:201f", "1e71:2012", "048d:5711"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestTheUserKnowsHowLongItTakes(t *testing.T) {
	b := newBench(t, featureDevice(), outputDevice(2, 0xe0, 353))
	b.press("all", "stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "Up to 16 steps, about 4 minutes. Each step shows one color.\n"+textSplit+"\n"+textStart+"\n")
	b = deckBench(t)
	b.press("1", "stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "Up to 6 steps, about 2 minutes. Each step shows one color, or tries one thing on the Stream Deck.\n"+textStart+"\n")
}

func TestOnlyEnterGoesOn(t *testing.T) {
	b := newBench(t, featureDevice())
	b.press("1", "n", "no", "stop", "n", "")
	if code := b.run(); code != 1 || b.opened+len(b.early) != 0 {
		t.Errorf("code %d, opened %d times", code, b.opened+len(b.early))
	}
	if n := strings.Count(b.out.String(), textStart); n != 3 {
		t.Errorf("asked %d times", n)
	}
	b = deckBench(t)
	b.press("1", "", "", "n", "stop", "n", "")
	b.run()
	if got := deckSent(t, b.fakes[0]); got != "" {
		t.Errorf("sent %q", got)
	}
	step := "Step 2 of 6: the brightness goes to 30%. " + textGoOn + "\n"
	if n := strings.Count(b.out.String(), step); n != 2 {
		t.Errorf("asked %d times", n)
	}
}

func (b *bench) onlyReads(f *Fake) {
	b.t.Helper()
	i := slices.IndexFunc(b.sys.Devices, func(d Device) bool { return d.takes(f.c) })
	if i < 0 {
		b.t.Fatalf("%04x:%04x was opened before the colors", f.c.Vendor, f.c.Product)
	}
	for _, s := range f.Sent {
		if !slices.ContainsFunc(b.sys.Devices[i].Reads, func(r Read) bool {
			return len(r.Ask.Bytes) > 0 && bytes.HasPrefix(s, r.Ask.Bytes) && zero(s[len(r.Ask.Bytes):])
		}) {
			b.t.Errorf("%04x:%04x got % x before the colors", f.c.Vendor, f.c.Product, s)
		}
	}
}
