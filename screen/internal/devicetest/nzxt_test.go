// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func filled(t *testing.T, length int, start string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(start, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > length {
		t.Fatalf("%q is longer than %d bytes", start, length)
	}
	return append(b, make([]byte, length-len(b))...)
}

func wantSent(t *testing.T, got [][]byte, length int, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%d reports sent, want %d", len(got), len(want))
	}
	for i := range min(len(got), len(want)) {
		if w := filled(t, length, want[i]); !bytes.Equal(got[i], w) {
			t.Fatalf("report %d\n got % x\nwant % x", i+1, got[i], w)
		}
	}
}

func refuses(t *testing.T, d Device, kind device.ReportKind, never ...string) {
	t.Helper()
	o := openGate(t, d, nil)
	for _, s := range never {
		if o.g.send(Packet{Kind: kind, Bytes: filled(t, len(strings.ReplaceAll(s, " ", ""))/2, s)}) == nil {
			t.Errorf("%s: %s passed", d.Name, s)
		}
	}
	if len(o.f.Sent) != 0 {
		t.Errorf("%s: sent % x", d.Name, o.f.Sent)
	}
}

func deviceOf(t *testing.T, vendor, product uint16) Device {
	t.Helper()
	for _, d := range AllDevices() {
		if d.Vendor == vendor && d.Product == product {
			return d
		}
	}
	t.Fatalf("%04x:%04x isn't in the list", vendor, product)
	return Device{}
}

func nzxtCollection(product uint16, length int, out, in []byte) device.HIDCollection {
	c := device.HIDCollection{
		Path: "the NZXT device", Vendor: 0x1e71, Product: product, Release: 0x0200, Interface: 0, Number: -1,
		UsagePage: 0xff00, Usage: 1, InputLen: length, OutputLen: length,
	}
	for _, id := range out {
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.OutputReport, ReportID: id})
	}
	for _, id := range in {
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.InputReport, ReportID: id})
	}
	return c
}

func nzxtBench(t *testing.T, product uint16, length int) *bench {
	b := newBench(t, deviceOf(t, 0x1e71, product))
	b.cs = []device.HIDCollection{nzxtCollection(product, length, []byte{0x10, 0x20, 0x22, 0x60, 0x62}, []byte{0x11, 0x21, 0x67})}
	return b
}

func nzxtColor(mask string, last string) []string {
	var out []string
	for _, led := range []string{"00 ff 00", "ff 00 00", "00 00 ff", "00 00 00"} {
		out = append(out,
			"22 10 "+mask+" 00 "+strings.Repeat(led, 20),
			"22 11 "+mask+" 00 "+strings.Repeat(led, 20),
			"22 a0 "+mask+" 00 "+last)
	}
	return out
}

const (
	openRGBForm = "01 00 00 28 00 00 80 00 32 00 00 01"
	form2012    = "01 00 00 08 00 00 80 00 32 00 00 01"
	form2020    = "01 00 00 00 00 00 64 00 32 00 00 01"
	chipNumber  = "53 45 52 49 41 4c 53 45 52 49 41 4c"
)

var nzxtReads = []string{"10 01", "20 03"}

func nzxtAnswers(t *testing.T, length int, connected string) func(*Fake) {
	return func(f *Fake) {
		f.reads[0].Example = filled(t, length, "11 01 "+chipNumber+" 00 00 00 01 05 02")
		f.reads[1].Example = filled(t, length, "21 03 "+chipNumber+connected)
	}
}

func TestTheNZXTControllers(t *testing.T) {
	for _, tt := range []struct {
		product uint16
		length  int
		masks   []string
		steps   int
	}{
		{0x2012, 64, []string{"01", "02", "04"}, 12},
		{0x201f, 64, []string{"01", "02", "04", "08", "10", "20"}, 24},
		{0x201f, 512, []string{"01", "02", "04", "08", "10", "20"}, 24},
	} {
		b := nzxtBench(t, tt.product, tt.length)
		b.setup = nzxtAnswers(t, tt.length, " 06"+strings.Repeat(" 13 00 00 00 00 00", 6))
		b.press("1", "")
		want := slices.Clone(nzxtReads)
		for _, m := range tt.masks {
			b.press(zoneKeys...)
			want = append(want, nzxtColor(m, openRGBForm)...)
		}
		b.press("", "n", "")
		if code := b.run(); code != 0 {
			t.Fatalf("%04x: code %d\n%s", tt.product, code, b.out.String())
		}
		wantSent(t, b.fakes[0].Sent, tt.length, want...)
		wants(t, "report", b.report.String(),
			"read input report 11 01 xx xx xx xx xx xx xx xx xx xx xx xx 00 00 00 01 05 02 + ",
			"read input report 21 03 xx xx xx xx xx xx xx xx xx xx xx xx 06 13",
			"Version 1.5.2\n",
			fmt.Sprintf(" Step 1 of %d: channel 1 turns red.\n", tt.steps),
			fmt.Sprintf(" Step %d of %d: channel %d turns off.\n", tt.steps, tt.steps, len(tt.masks)),
			"  channel 1: The right colors: red, green, blue, off\n")
	}
}

func TestAnNZXTChannelWithNothingConnectedIsLeftOut(t *testing.T) {
	b := nzxtBench(t, 0x2012, 64)
	b.setup = nzxtAnswers(t, 64, " 03 00 00 00 00 00 00 13 13 00 00 00 00 00 00 00 00 00 00")
	b.press("1", "").press(zoneKeys...).press("", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wantSent(t, b.fakes[0].Sent, 64, slices.Concat(nzxtReads, nzxtColor("02", openRGBForm))...)
	wants(t, "report", b.report.String(),
		"Connected: channel 1: nothing; channel 2: 13 13; channel 3: nothing\n",
		" Step 5 of 12: channel 2 turns red.\n",
		"  channel 1: "+textNothingThere+"\n  channel 2: The right colors: red, green, blue, off\n  channel 3: "+textNothingThere+"\n")
}

func TestWithoutTheListEveryNZXTChannelIsTried(t *testing.T) {
	for name, setup := range map[string]func(*Fake){
		"no answer":   func(f *Fake) { f.reads = nil },
		"no channels": nzxtAnswers(t, 64, " 00"),
	} {
		b := nzxtBench(t, 0x2012, 64)
		b.setup = setup
		b.press("1", "", "?").press(zoneKeys...).press(zoneKeys...).press(zoneKeys...).press("", "n", "")
		if code := b.run(); code != 0 {
			t.Fatalf("%s: code %d\n%s", name, code, b.out.String())
		}
		wantSent(t, b.fakes[0].Sent, 64, slices.Concat(nzxtReads, nzxtColor("01", openRGBForm), nzxtColor("02", openRGBForm), nzxtColor("04", openRGBForm))...)
	}
}

func TestTheSecondFormIsTriedOnceAndOnlyAfterNothing(t *testing.T) {
	dark := func(mask, last string) []string {
		all := nzxtColor(mask, last)
		return slices.Concat(all[:3], all[9:])
	}
	for product, second := range map[uint16]string{0x2012: form2012, 0x201f: form2020} {
		b := nzxtBench(t, product, 64)
		count := map[uint16]string{0x2012: " 03", 0x201f: " 06"}[product]
		b.setup = nzxtAnswers(t, 64, count+" 00 00 00 00 00 00 13 00 00 00 00 00 13 00 00 00 00 00")
		b.press("1", "", "n").press("", "", "", "", "4", "half of it").press("n", "", "n", "")
		if code := b.run(); code != 0 {
			t.Fatalf("%04x: code %d\n%s", product, code, b.out.String())
		}
		wantSent(t, b.fakes[0].Sent, 64, slices.Concat(nzxtReads, dark("02", openRGBForm), nzxtColor("02", second), dark("04", second))...)
		wants(t, "report", b.report.String(),
			"  channel 2: "+textNoneTyped+"; second form: Only some of the lights changed: half of it\n",
			"  channel 3: second form: "+textNoneTyped+"\n")
		wants(t, "screen", b.out.String(), "Nothing lit up on channel 2, so the test will try once more.\n")
	}

	b := nzxtBench(t, 0x2012, 64)
	b.setup = nzxtAnswers(t, 64, " 03 13 00 00 00 00 00 13 00 00 00 00 00 00 00 00 00 00 00")
	b.press("1", "", "", "", "", "", "4", "half of it", "n", "", "n", "")
	b.run()
	wantSent(t, b.fakes[0].Sent, 64, slices.Concat(nzxtReads, nzxtColor("01", openRGBForm), dark("02", openRGBForm))...)

	b = nzxtBench(t, 0x2012, 64)
	b.setup = nzxtAnswers(t, 64, " 03 13 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00")
	b.press("1", "", "", "", "", "", "5p", "n", "", "n", "")
	b.run()
	wantSent(t, b.fakes[0].Sent, 64, slices.Concat(nzxtReads, nzxtColor("01", openRGBForm), dark("01", form2012))...)
}

func TestAFormThatWorksIsUsedForTheOtherChannels(t *testing.T) {
	b := nzxtBench(t, 0x201f, 64)
	b.setup = nzxtAnswers(t, 64, " 06 13 00 00 00 00 00 00 00 00 00 00 00 13 00 00 00 00 00 13 00 00 00 00 00")
	b.press("1", "", "n").press(zoneKeys...).press(zoneKeys...).press(zoneKeys...).press("", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	first := nzxtColor("01", openRGBForm)
	wantSent(t, b.fakes[0].Sent, 64, slices.Concat(nzxtReads, first[:3], first[9:], nzxtColor("01", form2020), nzxtColor("04", form2020), nzxtColor("08", form2020))...)
	wants(t, "report", b.report.String(),
		"  channel 1: "+textNoneTyped+"; second form: The right colors: red, green, blue, off\n",
		"  channel 3: second form: The right colors: red, green, blue, off\n",
		"  channel 4: second form: The right colors: red, green, blue, off\n")

	b = nzxtBench(t, 0x2012, 64)
	b.setup = nzxtAnswers(t, 64, " 03 13 00 00 00 00 00 13 00 00 00 00 00 00 00 00 00 00 00")
	b.press("1", "", "n", "n").press(zoneKeys...).press("", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "  channel 1: "+textNoneTyped+"; second form: "+textNoneTyped+"\n", "  channel 2: The right colors")
}

func TestNZXTPacketsThatAreNeverSent(t *testing.T) {
	never := []string{
		"62", "62 01 01 32", "60", "60 02 01 e8 03 01 e8 03", "60 03", "70", "70 01", "70 02 01 b8 01", "72", "72 01 00 00 32",
		"28", "28 03 01", "2a", "2a 04 01 01", "26", "26 04", "26 06", "26 14 01 01", "30 01", "30 02", "32", "36", "38",
		"22", "22 03 01 08", "22 20 01 00 04", "22 10 07", "22 10 03 00 00 ff", "22 11 3f", "22 a0 07 00 " + openRGBForm, "22 a0 3f 00 " + openRGBForm,
		"22 a0 01", "22 a0 00 00 " + openRGBForm, "10 02", "20 04", "74 01",
	}
	for _, product := range []uint16{0x2012, 0x201f} {
		d := deviceOf(t, 0x1e71, product)
		refuses(t, d, device.OutputReport, never...)
		for _, id := range []byte{0x62, 0x60, 0x70, 0x72, 0x28, 0x2a, 0x26, 0x30, 0x32, 0x36, 0x38} {
			if !slices.ContainsFunc(d.Never, func(f Forbidden) bool { return bytes.Equal(f.Prefix, []byte{id}) }) {
				t.Errorf("%s doesn't name %02x as never sent", d.Name, id)
			}
		}
	}
	refuses(t, deviceOf(t, 0x1e71, 0x2012), device.OutputReport,
		"22 10 08", "22 a0 08 00 "+openRGBForm, "22 a0 01 00 "+form2020, "22 a0 10 00 "+form2012)
	refuses(t, deviceOf(t, 0x1e71, 0x201f), device.OutputReport, "22 10 40", "22 a0 01 00 "+form2012)
}

func TestNZXTReportsThatAreNotListedGiveNoColors(t *testing.T) {
	d := deviceOf(t, 0x1e71, 0x201f)
	for name, c := range map[string]device.HIDCollection{
		"no colors":  nzxtCollection(0x201f, 64, []byte{0x10, 0x20}, []byte{0x11, 0x21}),
		"no answers": nzxtCollection(0x201f, 64, []byte{0x10, 0x20, 0x22}, []byte{0x67}),
		"shorter":    nzxtCollection(0x201f, 63, []byte{0x10, 0x20, 0x22}, []byte{0x11, 0x21}),
	} {
		if _, err := newGate(d, c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCAMBlocks(t *testing.T) {
	for file, want := range map[string]string{
		"NZXT CAM.exe": "NZXT CAM", "CAM.exe": "NZXT CAM", "cam_helper.exe": "NZXT CAM", "camera.exe": "", "CAMService.exe": "",
	} {
		for _, product := range []uint16{0x2012, 0x201f} {
			if got := strings.Join(programsIn([]string{file}, deviceOf(t, 0x1e71, product).Programs), ","); got != want {
				t.Errorf("%04x, %s: %q, want %q", product, file, got, want)
			}
		}
	}
}

func TestNZXTSelectionAlsoLimitsTheSecondForm(t *testing.T) {
	b := nzxtBench(t, 0x2012, 64)
	b.setup = func(f *Fake) { f.reads = nil }
	b.press("1", "", "3", "n", "n", "", "n", "")
	if b.run() != 0 {
		t.Fatal(b.out.String())
	}
	first, second := nzxtColor("04", openRGBForm), nzxtColor("04", form2012)
	wantSent(t, b.fakes[0].Sent, 64, slices.Concat(nzxtReads, first[:3], first[9:], second[:3], second[9:])...)
	wants(t, "report", b.report.String(), "channel 1: nothing connected", "channel 2: nothing connected", "channel 3: "+textNoneTyped)
}
