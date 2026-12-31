// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func asrockBench(t *testing.T, leds, order, exist string, zones ...string) *bench {
	b := newBench(t, deviceOf(t, 0x26ce, 0x01a2))
	b.cs = []device.HIDCollection{{
		Path: "the board's colors", Vendor: 0x26ce, Product: 0x01a2, Release: 0x0100, Name: "LED Controller", Interface: 0, Number: -1, UsagePage: 0xff00, Usage: 1, InputLen: 65, OutputLen: 65,
		Caps: []device.HIDCap{{Kind: device.InputReport, BitSize: 8, Count: 64}, {Kind: device.OutputReport, BitSize: 8, Count: 64}},
	}}
	b.setup = func(f *Fake) {
		f.reads = f.reads[:11]
		for i, s := range append([]string{leds, order, exist}, zones...) {
			if f.reads[i].Example = nil; s != "" {
				f.reads[i].Example = filled(t, 65, s)
				if i < 3 {
					f.reads[i].Example[4] = []byte{2, 3, 1}[i]
				}
			}
		}
		f.OnSend = func(r []byte) error {
			if r[1] == 0x10 {
				f.Queue = append(f.Queue, filled(t, 65, "00 10 00 00 aa"))
			}
			return nil
		}
	}
	return b
}

func asrockReads() []string {
	out := []string{"00 14 00 02", "00 14 00 03", "00 14 00 01"}
	for z := range 8 {
		out = append(out, fmt.Sprintf("00 11 00 %02x", z))
	}
	return out
}

func asrockColors(zone int, swapped bool) []string {
	red, green := "00 ff 00", "ff 00 00"
	if swapped {
		red, green = green, red
	}
	var out []string
	for _, c := range []string{red, green, "00 00 ff", "00 00 00"} {
		out = append(out, fmt.Sprintf("00 10 00 %02x 01 %s 00 ff", zone, c))
	}
	return out
}

func asrockZones(set map[int]string) []string {
	out := make([]string, 8)
	for z := range out {
		out[z] = fmt.Sprintf("00 00 00 00 %02x 01 0a 0b 0c 00", z)
		if s, ok := set[z]; ok {
			out[z] = s
		}
	}
	return out
}

func TestEmptyHeadersLeaveTheBoardLights(t *testing.T) {
	b := asrockBench(t, "", "", "", asrockZones(nil)...)
	b.press("1", "", "none", "n", "n", "n", "n", "n", "n", "")
	b.run()
	for _, p := range b.fakes[0].Sent {
		if p[1] == 0x10 && p[3] < 4 {
			t.Errorf("sent a setting to an empty header: %x", p)
		}
	}
	wants(t, "report", b.report.String(), "RGB LED header 1: nothing connected", "addressable header 2: nothing connected", "the chipset: "+textNoneTyped)
}

func TestTheASRockBoard(t *testing.T) {
	b := asrockBench(t, "00 00 00 00 00 01 1e 32 1e 08 0c 05 1e", "00 00 00 00 00 20", "00 00 00 00 00 35", asrockZones(map[int]string{
		2: "00 00 00 00 02 0e 00 00 00 40",
		4: "00 00 00 00 04 02 11 22 33 e0",
		5: "00 00 00 00 05 03 44 55 66 80 77",
	})...)
	b.press("1", "", "?").press(zoneKeys...).press(zoneKeys...).press(zoneKeys...).press(zoneKeys...).press("n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wantSent(t, b.fakes[0].Sent, 65, slices.Concat(asrockReads(),
		asrockColors(0, false), asrockColors(2, false), asrockColors(4, false), asrockColors(5, true),
		[]string{
			"00 10 00 00 01 0a 0b 0c 00 ff",
			"00 10 00 02 0e 00 00 00 40 ff",
			"00 10 00 04 02 11 22 33 e0 ff",
			"00 10 00 05 03 44 55 66 80 ff",
		})...)
	wants(t, "report", b.report.String(),
		"LEDs per part: 1, 30, 50, 30, 8, 12, 5, 30\n",
		"Parts the board has: 1, 3, 5, 6\n",
		"read input report 00 + 64 bytes left out\n",
		" Step 1 of 32: RGB LED header 1 turns red.\n", " Step 9 of 32: addressable header 1 turns red.\n", " Step 21 of 32: the I/O cover turns red.\n",
		"  RGB LED header 2: "+textNoPart+"\n", "  the circuit board (PCB): "+textNoPart+"\n", "  the chipset: The right colors", "Old lighting back", textASRockNotBack)
	if strings.Contains(b.report.String(), textBackNotSent) {
		t.Error("the way back failed")
	}
}

func TestASRockPartsThatCannotBePutBack(t *testing.T) {
	for name, before := range map[string]string{
		"per LED":          "00 00 00 00 00 e3",
		"chroma":           "00 00 00 00 00 e2",
		"mode 0f":          "00 00 00 00 00 0f 01 02 03 04",
		"another zone":     "00 00 00 00 04 02 11 22 33 e0",
		"no answer":        "",
		"the save command": "00 00 00 00 12 02 11 22 33 e0",
	} {
		b := asrockBench(t, "00 00 00 00 00 01 01 1e 1e 1e 1e 1e 1e", "00", "00 00 00 00 00 03", asrockZones(map[int]string{0: before})...)
		b.press("1", "", "?").press(zoneKeys...).press("", "stop", "n", "")
		b.run()
		wantSent(t, b.fakes[0].Sent, 65, slices.Concat(asrockReads(), asrockColors(0, false), asrockColors(1, false)[:2], []string{"00 10 00 01 01 0a 0b 0c 00 ff"})...)
		wants(t, name, b.report.String(), fmt.Sprintf(textNotPutBack, "RGB LED header 1"))
	}
}

func TestASRockWithoutTheBoardsLists(t *testing.T) {
	b := asrockBench(t, "", "", "", asrockZones(nil)...)
	b.press("1", "", "?").press(slices.Repeat([]string{"n", "?"}, 4)...).press("n", "n", "n", "n", "?", "n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	want := asrockReads()
	for z := range 8 {
		c := asrockColors(z, false)
		want = append(want, c[0], c[3])
	}
	for z := range 8 {
		want = append(want, fmt.Sprintf("00 10 00 %02x 01 0a 0b 0c 00 ff", z))
	}
	wantSent(t, b.fakes[0].Sent, 65, want...)
	wants(t, "report", b.report.String(), "RGB LED header 1: "+textOrderUnknown+"\n")
}

func TestTheOldLightingIsTheFirstAnswer(t *testing.T) {
	first := asrockZones(map[int]string{0: "00 00 00 00 00 02 11 22 33 e0", 1: ""})
	b := asrockBench(t, "00 00 00 00 00 01 01 1e 1e 1e 1e 1e 1e", "00", "00 00 00 00 00 03", first...)
	setup := b.setup
	b.setup = func(f *Fake) {
		setup(f)
		if len(b.fakes) > 0 {
			f.reads[3].Example = filled(t, 65, "00 00 00 00 00 01 00 ff 00 00")
			f.reads[4].Example = filled(t, 65, "00 00 00 00 01 01 00 ff 00 00")
		}
	}
	b.press("1", "", "?", "").then(key2{after: 3 * time.Second, do: func() { b.running = []string{"AsrPolychromeRGB.exe"} }})
	b.then(key2{after: time.Second, do: func() { b.running = nil }}).press("n", "n", "stop", "n", "")
	b.run()
	if b.opened != 2 {
		t.Fatalf("opened %d times", b.opened)
	}
	got := b.fakes[1].Sent
	wantSent(t, got[len(got)-1:], 65, "00 10 00 00 02 11 22 33 e0 ff")
	wants(t, "report", b.report.String(), fmt.Sprintf(textNotPutBack, "RGB LED header 2"))
}

func TestTheOldLightingComesBackAfterAPause(t *testing.T) {
	b := asrockBench(t, "00 00 00 00 00 01 1e 1e 1e 1e 1e 1e 1e", "00", "00 00 00 00 00 01", asrockZones(nil)...)
	b.press("1", "", "?", "").then(key2{after: 3 * time.Second, do: func() { b.running = []string{"AsrPolychromeRGB.exe"} }})
	b.then(key2{after: time.Second, do: func() { b.running = nil }, text: "stop"}).press("n", "")
	b.run()
	if b.opened != 2 {
		t.Fatalf("opened %d times", b.opened)
	}
	wantSent(t, b.fakes[1].Sent, 65, "00 10 00 00 01 0a 0b 0c 00 ff")

	b = asrockBench(t, "00 00 00 00 00 01 1e 1e 1e 1e 1e 1e 1e", "00", "00 00 00 00 00 01", asrockZones(nil)...)
	b.press("1", "", "?", "").then(key2{after: 3 * time.Second, do: func() { b.running = []string{"AsrPolychromeRGB.exe"} }}).press("stop", "n", "")
	b.run()
	if b.opened != 1 {
		t.Errorf("opened %d times while Polychrome ran", b.opened)
	}
	wants(t, "report", b.report.String(), textBackNotSent)
	if strings.Contains(b.report.String(), textPutBack) {
		t.Error("it says the old settings went back")
	}
}

func TestTheGateTakesOnlyTheCopyOfTheFirstAnswer(t *testing.T) {
	d := deviceOf(t, 0x26ce, 0x01a2)
	o := openGate(t, d, nil)
	old := outputPacket(filled(t, 10, "00 10 00 05 02 11 22 33 e0 ff")...)
	if err := o.g.send(old); !errors.Is(err, ErrRefused) {
		t.Errorf("before the read: %v", err)
	}
	o.f.reads[8].Example = filled(t, 65, "00 00 00 00 05 02 11 22 33 e0")
	if _, err := o.g.read(d.Reads[8]); err != nil {
		t.Fatal(err)
	}
	if err := o.g.send(old); err != nil {
		t.Errorf("after the read: %v", err)
	}
	for _, s := range []string{"00 10 00 05 02 11 22 33 e0", "00 10 00 05 02 11 22 34 e0 ff", "00 10 00 04 02 11 22 33 e0 ff", "00 00 00 00 05 02 11 22 33 e0"} {
		if err := o.g.send(outputPacket(filled(t, 10, s)...)); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v", s, err)
		}
	}
	o.f.reads[9].Example = filled(t, 65, "00 00 00 00 06 02 11 22 33 e0")
	if _, err := o.g.read(d.Reads[9]); err != nil {
		t.Fatal(err)
	}
	if err := o.g.send(outputPacket(filled(t, 10, "00 10 00 06 02 11 22 33 e0 ff")...)); !errors.Is(err, ErrRefused) {
		t.Errorf("an answer after the first write counts: %v", err)
	}
}

func TestASRockPacketsThatAreNeverSent(t *testing.T) {
	d := deviceOf(t, 0x26ce, 0x01a2)
	refuses(t, d, device.OutputReport,
		"00 12", "00 12 00 01", "00 15", "00 15 00 02 01 01", "00 15 00 03 00", "00 a4", "00 10 00 ff e3", "00 10 00 ff e4", "00 10 00 ff 01 00 ff 00 00 ff",
		"00 10 00 00 01 00 ff 00 00 ff 00 00 00 00 00 00 01", "00 10 00 08 01 00 ff 00 00 ff", "00 10 00 00 e3", "00 10 00 00 02 00 ff 00 00 ff", "00 10",
		"00 10 00 00 01 00 ff 00 e0 ff", "00 14 00 04", "00 11 00 08", "00 14")
	for _, named := range []Forbidden{{Prefix: []byte{0, 0x12}}, {Prefix: []byte{0, 0x15}}, {Prefix: []byte{0, 0xa4}}, {Prefix: []byte{0, 0x10, 0, 0xff}}, {At: 16, Prefix: []byte{1}}} {
		if !slices.ContainsFunc(d.Never, func(f Forbidden) bool { return f.At == named.At && slices.Equal(f.Prefix, named.Prefix) }) {
			t.Errorf("% x isn't named as never sent", named.Prefix)
		}
	}
}

func TestTheScreenSaysThatASilentBoardTakesTime(t *testing.T) {
	b := asrockBench(t, "00 00 00 00 00 01 1e 1e 1e 1e 1e 1e 1e", "00", "00 00 00 00 00 01", asrockZones(nil)...)
	b.press("1", "", "?", "n", "n", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "Next: the ASRock lighting controller.\nReading the ASRock lighting controller. Don't unplug it. This can take up to 11 seconds.\n", "\nThe test skips RGB LED header 2: the motherboard doesn't have it.\n")

	b = nzxtBench(t, 0x2012, 64)
	b.press("1", "", "stop", "n", "")
	b.run()
	if strings.Count(b.out.String(), "Reading the NZXT RGB Controller. ") != 1 {
		t.Error("two seconds need no text")
	}
}

func TestPolychromeBlocks(t *testing.T) {
	for file, want := range map[string]string{
		"AsrPolychromeRGB.exe": "ASRock Polychrome", "AsrRgbLed.exe": "ASRock Polychrome", "ASRRGBLED.exe": "ASRock Polychrome", "asrsetup.exe": "",
	} {
		if got := strings.Join(programsIn([]string{file}, deviceOf(t, 0x26ce, 0x01a2).Programs), ","); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
}

func TestAColorThatLooksLikeTextStillGoesBack(t *testing.T) {
	b := asrockBench(t, "00 00 00 00 00 50 32 64 78 1e 1e 1e 1e", "00", "00 00 00 00 00 ff", asrockZones(map[int]string{0: "00 00 00 00 00 02 6a 4d 79 64"})...)
	b.press("1", "", "?").press(zoneKeys...).press("n", "?", "n", "?", "n", "?", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	var back []string
	for _, p := range b.fakes[0].Sent {
		if p[1] == 0x10 && p[4] != 1 {
			back = append(back, fmt.Sprintf("% x", p[:10]))
		}
	}
	if want := []string{"00 10 00 00 02 6a 4d 79 64 ff"}; !slices.Equal(back, want) {
		t.Errorf("%q went back, want %q", back, want)
	}
	report := b.report.String()
	wants(t, "report", report, "read input report 00 00 00 00 00 02 + 4 bytes left out", "sent output report 00 10 00 00 02 + 4 bytes left out + ff + 55 x 00\n", "LEDs per part: left out, because it has text where numbers belong\n", "  the chipset: "+textNoPart+"\n")
	for _, leak := range []string{"6a 4d", "4d 79", "80, 50", "100, 120"} {
		if strings.Contains(report, leak) {
			t.Errorf("the report has %q", leak)
		}
	}
	if strings.Contains(report, "couldn't read the old setting") {
		t.Error("the old setting counts as not read")
	}
}
