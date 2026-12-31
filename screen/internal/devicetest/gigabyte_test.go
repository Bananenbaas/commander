// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const boardReport = `
cc 60 + 62 x 00
cc 32 + 62 x 00
cc 25 20 00 00 00 00 00 00 00 00 01 5a 00 00 00 ff + 47 x 00
cc 28 20 + 61 x 00
cc 25 20 00 00 00 00 00 00 00 00 01 5a 00 00 ff + 48 x 00
cc 28 20 + 61 x 00
cc 25 20 00 00 00 00 00 00 00 00 01 5a 00 ff + 49 x 00
cc 28 20 + 61 x 00
cc 25 20 00 00 00 00 00 00 00 00 01 5a + 51 x 00
cc 28 20 + 61 x 00
cc 26 40 00 00 00 00 00 00 00 00 01 5a 00 00 00 ff + 47 x 00
cc 28 40 + 61 x 00
cc 26 40 00 00 00 00 00 00 00 00 01 5a 00 00 ff + 48 x 00
cc 28 40 + 61 x 00
cc 26 40 00 00 00 00 00 00 00 00 01 5a 00 ff + 49 x 00
cc 28 40 + 61 x 00
cc 26 40 00 00 00 00 00 00 00 00 01 5a + 51 x 00
cc 28 40 + 61 x 00
cc 23 08 00 00 00 00 00 00 00 00 01 5a 00 00 00 ff + 47 x 00
cc 28 08 + 61 x 00
cc 23 08 00 00 00 00 00 00 00 00 01 5a 00 00 ff + 48 x 00
cc 28 08 + 61 x 00
cc 23 08 00 00 00 00 00 00 00 00 01 5a 00 ff + 49 x 00
cc 28 08 + 61 x 00
cc 23 08 00 00 00 00 00 00 00 00 01 5a + 51 x 00
cc 28 08 + 61 x 00
cc 24 10 00 00 00 00 00 00 00 00 01 5a 00 00 00 ff + 47 x 00
cc 28 10 + 61 x 00
cc 24 10 00 00 00 00 00 00 00 00 01 5a 00 00 ff + 48 x 00
cc 28 10 + 61 x 00
cc 24 10 00 00 00 00 00 00 00 00 01 5a 00 ff + 49 x 00
cc 28 10 + 61 x 00
cc 24 10 00 00 00 00 00 00 00 00 01 5a + 51 x 00
cc 28 10 + 61 x 00
`

const boardAnswer = "00 01 00 01 01 00 06 00 00 00 00 00 49 54 38 32 39 37 42 58 2d 47 42 58 35 37 30 " +
	"00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 02 00 01 00 02 01 00 00 00 01 02 00 "

func fromReport(t *testing.T, line string) []byte {
	t.Helper()
	start, rest, _ := strings.Cut(line, " + ")
	b, err := hex.DecodeString(strings.ReplaceAll(start, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	zeros := 0
	if rest != "" {
		if _, err := fmt.Sscanf(rest, "%d x 00", &zeros); err != nil {
			t.Fatal(err)
		}
	}
	if b = append(b, make([]byte, zeros)...); len(b) != 64 {
		t.Fatalf("%q is %d bytes", line, len(b))
	}
	return b
}

func wantReports(t *testing.T, got [][]byte, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%d reports sent, want %d", len(got), len(want))
	}
	for i := range min(len(got), len(want)) {
		if w := fromReport(t, want[i]); !bytes.Equal(got[i], w) {
			t.Fatalf("report %d\n got % x\nwant % x", i+1, got[i], w)
		}
	}
}

func theDevice(t *testing.T, product uint16) Device {
	t.Helper()
	for _, d := range AllDevices() {
		if d.Vendor == 0x048d && d.Product == product {
			return d
		}
	}
	t.Fatalf("048d:%04x isn't in the list", product)
	return Device{}
}

func gigabyteCollection(product uint16) device.HIDCollection {
	return device.HIDCollection{
		Path: "the lighting", Vendor: 0x048d, Product: product, Release: 3, Interface: 1, Number: 2, UsagePage: 0xff89, Usage: 0xcc, FeatureLen: 64,
		Caps: []device.HIDCap{{Kind: device.FeatureReport, ReportID: 0xcc, Button: true, UsagePage: 0xff89, UsageMin: 1, UsageMax: 1}},
	}
}

func lampArray(product uint16) device.HIDCollection {
	return device.HIDCollection{
		Path: "the lamps", Vendor: 0x048d, Product: product, Release: 3, Interface: 0, Number: -1, UsagePage: 0x59, Usage: 1, FeatureLen: 51,
		Caps: []device.HIDCap{{Kind: device.FeatureReport, ReportID: 1, UsagePage: 0x59, UsageMin: 3, UsageMax: 3, BitSize: 16, Count: 1}},
	}
}

func gigabyteBench(t *testing.T, product uint16) *bench {
	b := newBench(t, theDevice(t, product))
	other := gigabyteCollection(product)
	other.Path, other.Number, other.Usage, other.FeatureLen = "the other one", 1, 0x10, 17
	other.Caps = []device.HIDCap{{Kind: device.FeatureReport, ReportID: 0x5a, Button: true}}
	b.cs = []device.HIDCollection{other, gigabyteCollection(product)}
	return b
}

func TestTheX570DoesWhatTheBoardTestDid(t *testing.T) {
	b := gigabyteBench(t, 0x8297)
	answer := append(fromReport(t, boardAnswer+"+ 8 x 00")[:56], 0xde, 0xad, 0xbe, 0xef, 0, 0, 0, 0)
	b.setup = func(f *Fake) { f.reads[0].Example = answer }
	waited := time.Duration(0)
	b.sys.Sleep = func(d time.Duration) { waited += d }
	b.press("1", "").press(slices.Concat(zoneKeys, zoneKeys, zoneKeys, zoneKeys)...).press("n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if b.opened != 1 || b.fakes[0].c.Path != "the lighting" {
		t.Errorf("opened %d times, %q", b.opened, b.fakes[0].c.Path)
	}
	wantReports(t, b.fakes[0].Sent, strings.Split(strings.TrimSpace(boardReport), "\n"))
	if waited != 50*time.Millisecond {
		t.Errorf("waited %v, want 50ms once", waited)
	}
	wants(t, "report", b.report.String(),
		"read feature report 00 01 00 01 01 00 06 00 00 00 00 00 49 54 38 32 39 37 42 58 2d 47 42 58 35 37 30 + 17 x 00 + 02 00 01 00 02 01 00 00 00 01 02 00 xx xx xx xx + 4 x 00\n",
		"IT8297BX-GBX570", "1.0.6.0", "GRB, RGB", "BGR",
		" Step 1 of 16: D_LED1/D_LED2 turns red.\n",
		" Step 5 of 16: I/O Cover turns red.\n",
		" Step 9 of 16: PCI-E Accent turns red.\n",
		" Step 13 of 16: LED_C1/LED_C2 turns red.\n",
		" Step 16 of 16: LED_C1/LED_C2 turns off.\n",
		textX570Back)
	if strings.Contains(b.report.String()+b.out.String(), "power supply") {
		t.Error("tells to switch off the power supply, which makes this board forget its colors")
	}
}

func TestThe5711StillNamesThePowerSupply(t *testing.T) {
	if d := theDevice(t, 0x5711); d.WayBack != textGigabyteBack || !strings.Contains(d.WayBack, "turn off the power supply") {
		t.Errorf("%q", d.WayBack)
	}
}

func TestTheX570StopsAtAnotherAnswer(t *testing.T) {
	for name, change := range map[string]func([]byte){
		"other first byte": func(a []byte) { a[0] = 0x5a },
		"other name":       func(a []byte) { copy(a[12:], "IT5711") },
		"other number":     func(a []byte) { a[2] = 1 },
		"empty":            func(a []byte) { clear(a) },
	} {
		b := gigabyteBench(t, 0x8297)
		answer := fromReport(t, boardAnswer+"+ 8 x 00")
		change(answer)
		b.setup = func(f *Fake) { f.reads[0].Example = answer }
		b.press("1", "", "n", "")
		b.run()
		wantReports(t, b.fakes[0].Sent, []string{"cc 60 + 62 x 00"})
		wants(t, name, b.out.String(), "didn't answer as expected", textNothingShown)
	}
}

func TestTheX570PacketsAreOnlyForThatBoard(t *testing.T) {
	has := func(board string, product uint16) bool {
		return slices.ContainsFunc(Devices(board), func(d Device) bool { return d.Product == product })
	}
	for board, want := range map[string]bool{
		"X570 AORUS MASTER": true, "X570 AORUS MASTER ": true, "X570S AORUS MASTER": false, "X570 AORUS MASTER X": false, "X570 AORUS ELITE WIFI": false, "B550 AORUS MASTER": false, "": false,
	} {
		if has(board, 0x8297) != want {
			t.Errorf("%q: 048d:8297 in the list %v, want %v", board, !want, want)
		}
		if !has(board, 0x5711) {
			t.Errorf("%q: 048d:5711 isn't in the list", board)
		}
	}
}

func it5711Packets() []string {
	out := []string{
		"cc 60 + 62 x 00",
		"cc 61 + 62 x 00",
		"cc 32 + 62 x 00",
		"cc 20 ff 07 00 00 00 00 00 00 00 01 ff 00 00 00 ff + 47 x 00",
		"cc 28 ff 07 + 60 x 00",
		"cc 20 ff 07 00 00 00 00 00 00 00 01 ff + 51 x 00",
		"cc 28 ff 07 + 60 x 00",
	}
	for _, z := range [][2]string{
		{"cc 20 01 00", "cc 28 01 00"},
		{"cc 21 02 00", "cc 28 02 00"},
		{"cc 22 04 00", "cc 28 04 00"},
		{"cc 23 08 00", "cc 28 08 00"},
		{"cc 24 10 00", "cc 28 10 00"},
		{"cc 25 20 00", "cc 28 20 00"},
		{"cc 26 40 00", "cc 28 40 00"},
		{"cc 27 80 00", "cc 28 80 00"},
		{"cc 90 00 01", "cc 28 00 01"},
		{"cc 91 00 02", "cc 28 00 02"},
		{"cc 92 00 04", "cc 28 00 04"},
	} {
		apply := z[1] + " + 60 x 00"
		out = append(out,
			z[0]+" 00 00 00 00 00 00 00 01 ff 00 00 00 ff + 47 x 00", apply,
			z[0]+" 00 00 00 00 00 00 00 01 ff 00 00 ff 00 + 47 x 00", apply,
			z[0]+" 00 00 00 00 00 00 00 01 ff 00 ff 00 00 + 47 x 00", apply,
			z[0]+" 00 00 00 00 00 00 00 01 ff 00 00 00 00 + 47 x 00", apply)
	}
	return out
}

func TestThe5711GetsAllZonesFirstAndThenEleven(t *testing.T) {
	b := gigabyteBench(t, 0x5711)
	info := fromReport(t, "00 01 00 01 03 00 0a 00 00 21 02 03 49 54 35 37 31 31 2d 47 49 47 41 42 59 54 45 + 37 x 00")
	copy(info[44:], []byte{2, 0, 1, 0, 2, 1, 0, 0, 0, 1, 2, 0, 0xde, 0xad, 0xbe, 0xef})
	orders := fromReport(t, "00 00 00 00 02 00 01 00 00 00 00 00 01 00 02 00 09 00 00 00 + 44 x 00")
	copy(orders[56:], []byte{0xde, 0xad, 0xbe, 0xef})
	b.setup = func(f *Fake) { f.reads[0].Example, f.reads[1].Example = info, orders }
	b.press("1", "", "", "", "near Jane's memory")
	for range 11 {
		b.press("1", "2", "3", "", "by the fans")
	}
	b.press("n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wantReports(t, b.fakes[0].Sent, it5711Packets())
	wants(t, "report", b.report.String(),
		"IT5711-GIGABYTE", "3.0.10.0",
		"32, 32, 64, 256, 256, 32",
		"GRB, RGB; motherboard BGR", "GRB, off, GBR, unknown",
		"xx xx xx xx",
		" Step 1 of 46: every zone turns red.\n", " Step 2 of 46: every zone turns off.\n",
		" Step 3 of 46: zone 1 turns red.\n", " Step 46 of 46: zone 11 turns off.\n",
		"  every zone: near (name left out)'s memory\n  zone 1: takes its colors as red, green, blue; place: by the fans\n")
	if n := strings.Count(b.out.String(), "What color do you see on "); n != 33 {
		t.Errorf("%d questions, want 33", n)
	}
}

func TestThe5711AsksWhereALightIs(t *testing.T) {
	b := gigabyteBench(t, 0x5711)
	b.press("1", "", "", "", "one light", "5", "n", "5", "invalid", "2", "1", "3", "", "near Jane", "4", "5", "5", "", "?", "stop", "n", "")
	b.run()
	wants(t, "report", b.report.String(),
		"  zone 1: nothing lit up\n", "  zone 2: nothing lit up\n",
		"  zone 4: takes its colors as green, red, blue; place: near (name left out)\n",
		"  zone 5: takes its colors as another color, nothing, nothing; place: ?\n")
	top, _, _ := strings.Cut(b.report.String(), "Chosen:")
	wants(t, "summary", top, "Zones that stayed dark: 1, 2, 3.", "zone 4: green, red, blue (red and green were swapped)", "zone 5: another color, nothing, nothing")
	if n := strings.Count(b.out.String(), textWhere); n != 2 {
		t.Errorf("asked %d times for a place", n)
	}
	p := it5711Packets()
	wantReports(t, b.fakes[0].Sent, slices.Concat(p[:9], p[13:17], p[21:25], p[29:49]))
}

func TestThe5711GoesOnWithoutTheReads(t *testing.T) {
	for name, setup := range map[string]func(*Fake){
		"no answer":    func(f *Fake) { f.OnGet = func([]byte) error { return fmt.Errorf("no answer") } },
		"empty answer": func(f *Fake) { f.reads = nil },
	} {
		b := gigabyteBench(t, 0x5711)
		b.setup = setup
		b.press("1", "", "n", "n", "stop", "n", "")
		b.run()
		p := it5711Packets()
		wantReports(t, b.fakes[0].Sent, slices.Concat(p[:7], p[7:9], p[13:15], p[15:17]))
		wants(t, name, b.report.String(), "  every zone: "+textNoneTyped, "  zone 1: nothing lit up", "  zone 2: "+textNotFinished)
	}
}

func TestTheDryRunOfBothControllers(t *testing.T) {
	var out bytes.Buffer
	if code := Run(context.Background(), DrySystem(AllDevices(), &out)); code != 0 {
		t.Errorf("code %d", code)
	}
	var got []string
	for l := range strings.SplitSeq(out.String(), "\n") {
		if _, packet, ok := strings.Cut(l, "packet: feature report, 64 bytes: "); ok {
			got = append(got, fmt.Sprintf("%x", fromReport(t, packet)))
		}
	}
	var want []string
	board, newer := strings.Split(strings.TrimSpace(boardReport), "\n"), it5711Packets()
	for _, l := range slices.Concat(board[:1], newer[:2], board, newer) {
		want = append(want, fmt.Sprintf("%x", fromReport(t, l)))
	}
	if !slices.Equal(got, want) {
		t.Errorf("%d packets, want %d, or others", len(got), len(want))
	}
}

func TestGigabytePacketsThatAreNeverSent(t *testing.T) {
	never := []string{
		"cc 5e", "cc 5e 01", "cc 47", "cc 47 01", "cc 33", "cc 33 02 00 01", "cc 34", "cc 34 11", "cc 48", "cc 48 01", "cc 31", "cc 31 01",
		"cc 38", "cc 39", "cc 3a", "cc 3b", "cc 3c", "cc 3d", "cc 3e", "cc 3f", "cc 58", "cc 59", "cc 62", "cc 63", "cc 64", "cc 65",
		"cc 20", "cc 21", "cc 22", "cc 23", "cc 24", "cc 25", "cc 26", "cc 27", "cc 90", "cc 91", "cc 92",
		"cc 28", "cc 28 ff", "cc 28 00 08", "cc 28 ff 0f", "cc 32 01", "cc 32 7b", "cc 60 01",
		"cc 20 ff 07 00 00 00 00 00 00 00 04 ff", "cc 25 20 00 00 00 00 00 00 00 00 02 5a 00 ff",
		"5a", "00",
	}
	for _, d := range []Device{theDevice(t, 0x8297), theDevice(t, 0x5711)} {
		o := openGate(t, d, nil)
		for _, s := range never {
			b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
			if err != nil {
				t.Fatal(err)
			}
			if o.g.send(Packet{Kind: device.FeatureReport, Bytes: b}) == nil {
				t.Errorf("%s: %s passed", d.Name, s)
			}
		}
		if len(o.f.Sent) != 0 {
			t.Errorf("%s: sent % x", d.Name, o.f.Sent)
		}
		for _, cmd := range []byte{0x5e, 0x47, 0x33, 0x34, 0x48} {
			if !slices.ContainsFunc(d.Never, func(f Forbidden) bool { return bytes.Equal(f.Prefix, []byte{0xcc, cmd}) }) {
				t.Errorf("%s doesn't name cc %02x as never sent", d.Name, cmd)
			}
		}
	}
	o := openGate(t, theDevice(t, 0x8297), nil)
	for _, s := range []string{"cc61", "cc20ff07", "cc28ff07"} {
		b, _ := hex.DecodeString(s)
		if o.g.send(Packet{Kind: device.FeatureReport, Bytes: b}) == nil {
			t.Errorf("the X570 takes %s", s)
		}
	}
}

func TestGigabyteReportsOfAnotherShapeGiveNoColors(t *testing.T) {
	for _, product := range []uint16{0x8297, 0x5711} {
		d := theDevice(t, product)
		c := gigabyteCollection(product)
		if !d.takes(c) {
			t.Errorf("%04x isn't recognized", product)
		}
		if _, err := newGate(d, c); err != nil {
			t.Errorf("%04x: %v", product, err)
		}
		c.FeatureLen = 63
		if _, err := newGate(d, c); err == nil {
			t.Errorf("%04x: 63 bytes accepted", product)
		}
		c = gigabyteCollection(product)
		c.Usage = 0x10
		if d.takes(c) || d.takes(lampArray(product)) {
			t.Errorf("%04x: another collection accepted", product)
		}
	}
}

func TestGigabyteProgramsBlock(t *testing.T) {
	for file, want := range map[string]string{
		"RGBFusion.exe": "RGB Fusion", "RgbFusion2.exe": "RGB Fusion", "SelLedV2.exe": "RGB Fusion", "SelLEDControl.exe": "RGB Fusion",
		"GCC.exe": "Gigabyte Control Center", "GigabyteControlCenter.exe": "Gigabyte Control Center", "gcc-helper.exe": "", "SignalRgb.exe": "SignalRGB",
	} {
		for _, product := range []uint16{0x8297, 0x5711} {
			got := strings.Join(programsIn([]string{file}, theDevice(t, product).Programs, generalPrograms), ",")
			if got != want {
				t.Errorf("%04x, %s: %q, want %q", product, file, got, want)
			}
		}
	}
}

func TestCommanderBlocksOnlyTheX570(t *testing.T) {
	for file, want := range map[string]string{
		"commander.exe": "Commander", "Commander.exe": "Commander", "commander-windows-amd64.exe": "Commander", "commander-windows-amd64 (1).exe": "Commander",
		"commander-devicetest.exe": "", "commander-Setup-0.3.0.exe": "", "kb7screen.exe": "",
	} {
		if got := strings.Join(programsIn([]string{file}, theDevice(t, 0x8297).Programs, generalPrograms), ","); got != want {
			t.Errorf("X570, %s: %q, want %q", file, got, want)
		}
		if got := programsIn([]string{file}, theDevice(t, 0x5711).Programs, generalPrograms); len(got) > 0 {
			t.Errorf("5711, %s: %q", file, got)
		}
	}
}

func TestTheX570WaitsForCommanderAndRGBFusion(t *testing.T) {
	b := gigabyteBench(t, 0x8297)
	b.running = []string{"commander.exe"}
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "Still running: Commander. Close it, and also quit it from the system tray. Then press Enter.\nTo skip ")
	if n := len(b.sent()); n != 0 {
		t.Errorf("%d packets sent next to Commander", n)
	}

	b = gigabyteBench(t, 0x8297)
	b.running = []string{"RGBFusion.exe", "commander.exe"}
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "Still running: Commander. Close it, and also quit it from the system tray. Then press Enter.\n"+textFusion+"\nTo skip ")

	b = gigabyteBench(t, 0x5711)
	b.running = []string{"RGBFusion.exe"}
	b.press("1", "", "stop", "n", "")
	b.run()
	wants(t, "screen", b.out.String(), "Still running: RGB Fusion. Close it, and also quit it from the system tray. Then press Enter.\nTo skip ")
}

func TestTheX570NamesTaskManagerOnlyForRGBFusionItself(t *testing.T) {
	general := "Still running: RGB Fusion. Close it, and also quit it from the system tray. Then press Enter."
	for _, c := range []struct {
		running []string
		want    string
	}{
		{[]string{"RGBFusion.exe"}, textFusion},
		{[]string{"rgbfusion.EXE"}, textFusion},
		{[]string{"SelLed.exe", "RGBFusion.exe"}, textFusion},
		{[]string{"SelLed.exe"}, general},
		{[]string{"SelLedV2.exe"}, general},
		{[]string{"SelLEDControl.exe"}, general},
		{[]string{"RgbFusion2.exe"}, general},
		{[]string{"SelLed.exe", "commander.exe"}, "Still running: RGB Fusion, Commander. Close them, and also quit them from the system tray. Then press Enter."},
	} {
		b := gigabyteBench(t, 0x8297)
		b.running = c.running
		b.press("1", "", "stop", "n", "")
		b.run()
		wants(t, strings.Join(c.running, " and "), b.out.String(), "\n"+c.want+"\nTo skip ")
		if n := len(b.sent()); n != 0 {
			t.Errorf("%q: %d packets sent", c.running, n)
		}
	}
}
