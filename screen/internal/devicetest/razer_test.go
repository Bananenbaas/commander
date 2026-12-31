// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const razerColor = "00 00 1f 00 00 00 26 0f 03 00 00 00 00 0a "

func razerLine(start string, crc string) string {
	n := len(strings.ReplaceAll(start, " ", "")) / 2
	return start + strings.Repeat(" 00", 89-n) + " " + crc + " 00"
}

func razerReads() []string {
	return []string{
		razerLine("00 00 1f 00 00 00 02 00 81", "83"),
		razerLine("00 00 1f 00 00 00 02 00 84", "86"),
		razerLine("00 00 1f 00 00 00 01 00 85", "84"),
		razerLine("00 00 1f 00 00 00 07 04 85", "86"),
		razerLine("00 00 ff 00 00 00 26 04 86 01", "a5"),
		razerLine("00 00 1f 00 00 00 03 0f 84 01", "89"),
		razerLine("00 00 1f 00 00 00 03 0f 84 01 01", "88"),
		razerLine("00 00 1f 00 00 00 03 0f 84 01 04", "8d"),
	}
}

func razerZone(before string, leds int) []string {
	show := razerLine("00 00 1f 00 00 00 0c 0f 02 00 00 08", "09")
	var out []string
	for _, c := range []string{"ff 00 00 ", "00 ff 00 ", "00 00 ff "} {
		out = append(out, razerLine(strings.TrimSpace(razerColor+before+strings.Repeat(c, leds)), "df"), show)
	}
	return append(out, razerLine(strings.TrimSpace(razerColor), "20"), show)
}

func razerZones() [][]string {
	return [][]string{razerZone("", 1), razerZone("00 00 00 ", 1), razerZone("00 00 00 00 00 00 ", 9)}
}

func razerCollections() []device.HIDCollection {
	c := device.HIDCollection{
		Path: "the mouse's colors", Vendor: 0x1532, Product: 0x0099, Release: 0x0200, Interface: 3, Number: -1, UsagePage: 0x0c, Usage: 1, InputLen: 16, FeatureLen: 91,
		Caps: []device.HIDCap{{Kind: device.InputReport}, {Kind: device.FeatureReport, BitSize: 8, Count: 90}},
	}
	other := c
	other.Path, other.Interface, other.UsagePage, other.Usage = "the mouse itself", 0, 1, 2
	return []device.HIDCollection{other, c}
}

func razerBench(t *testing.T) *bench {
	b := newBench(t, deviceOf(t, 0x1532, 0x0099))
	b.cs = razerCollections()
	return b
}

func TestTheBasilisk(t *testing.T) {
	b := razerBench(t)
	waited := time.Duration(0)
	b.sys.Sleep = func(d time.Duration) { waited += d }
	b.press("1", "").press(zoneKeys...).press(zoneKeys...).press(zoneKeys...).press("n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if b.opened != 1 || b.fakes[0].c.Path != "the mouse's colors" {
		t.Errorf("opened %d times, %q", b.opened, b.fakes[0].c.Path)
	}
	wantSent(t, b.fakes[0].Sent, 91, slices.Concat(razerReads(), slices.Concat(razerZones()...))...)
	if n := len(b.fakes[0].Sent); b.fakes[0].Reads != n || waited < time.Duration(n)*time.Millisecond {
		t.Errorf("%d answers to %d reports, waited %v", b.fakes[0].Reads, n, waited)
	}
	wants(t, "report", b.report.String(),
		" Step 1 of 12: the logo turns red.\n", " Step 5 of 12: the scroll wheel turns red.\n", " Step 12 of 12: the light strip turns off.\n",
		"The device says: done\n", "Stored brightness of LED 04: 255 of 255\n")
}

func TestTheBasiliskWithoutReportNumbers(t *testing.T) {
	b := razerBench(t)
	b.cs[1].InputLen = 0
	b.cs[1].Caps = nil
	reads := b.reads(razerAnswers)
	b.press("1", "").press(zoneKeys...).press(zoneKeys...).press(zoneKeys...).press("n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if len(*reads) != 1 {
		t.Fatalf("got %d read sessions, want one", len(*reads))
	}
	wantSent(t, (*reads)[0].sent, 91, razerReads()...)
	if len(b.fakes) != 1 {
		t.Fatalf("got %d color sessions, want one\n%s", len(b.fakes), b.report.String())
	}
	wantSent(t, b.fakes[0].Sent, 91, slices.Concat(razerReads(), slices.Concat(razerZones()...))...)
}

func TestTheBasilisksAnswersAreInTheReport(t *testing.T) {
	b := razerBench(t)
	b.setup = func(f *Fake) {
		f.reads[0].Example = summed(t, "00 02 1f 00 00 00 02 00 81 01 04")
		f.reads[1].Example = summed(t, "00 02 1f 00 00 00 02 00 84 03 00")
		f.reads[3].Example = summed(t, "00 02 1f 00 00 00 07 04 85 00 06 40 03 20")
		f.reads[5].Example = summed(t, "00 05 1f 00 00 00 03 0f 84 01 00")
		f.reads[6].Example = summed(t, "00 02 1f 00 00 00 03 0f 84 01 01 00")
		f.reads[7].Example = summed(t, "00 02 1f 00 00 00 02 00 81")
		for i := range f.reads[8:] {
			f.reads[8+i].Example = summed(t, "00 05 1f 00 00 00 26 0f 03")
		}
	}
	b.press("1", "", "n", "n", "n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	wants(t, "report", b.report.String(),
		"Version 1.4\n", "Device mode 03 00\n", "DPI 1600 by 800\n",
		"Not the expected answer: feature report of 91 bytes left out, because the device says: not supported\n",
		"read feature report 00 02 1f 00 00 00 02 00 81 01 04",
		"Not the expected answer: feature report of 91 bytes left out, because it belongs to another command\n",
		"Stored brightness of LED 01: 0 of 255\n",
		"  the logo: "+textNoneTyped+"\n",
		"  the scroll wheel: "+textNoneTyped+" (stored brightness of LED 01: 0 of 255)\n",
		"  the light strip: "+textNoneTyped+"\n")
}

func TestTheBasiliskGoesOnWithoutAnswers(t *testing.T) {
	b := razerBench(t)
	b.setup = func(f *Fake) { f.OnGet = func([]byte) error { return fmt.Errorf("no answer") } }
	b.press("1", "").press(zoneKeys...).press("n", "n", "n", "n", "")
	if code := b.run(); code != 0 || b.opened != 1 {
		t.Fatalf("code %d, opened %d times\n%s", code, b.opened, b.out.String())
	}
	z := razerZones()
	wantSent(t, b.fakes[0].Sent, 91, slices.Concat(razerReads(), z[0], z[1][:2], z[1][6:], z[2][:2], z[2][6:])...)
	wants(t, "report", b.report.String(), "(failed: no answer)", "  the logo: The right colors")
}

func TestRazerPacketsThatAreNeverSent(t *testing.T) {
	d := deviceOf(t, 0x1532, 0x0099)
	refuses(t, d, device.FeatureReport,
		razerLine("00 00 1f 00 00 00 02 00 82", "80"),
		razerLine("00 00 1f 00 00 00 16 00 82", "94"),
		razerLine("00 00 1f 00 00 00 02 00 04 03 00", "05"),
		razerLine("00 00 1f 00 00 00 01 00 05 01", "05"),
		razerLine("00 00 1f 00 00 00 07 04 05 01 03 20 03 20", "07"),
		razerLine("00 00 1f 00 00 00 26 04 06 01", "25"),
		razerLine("00 00 1f 00 00 00 03 0f 04 01 01 ff", "f7"),
		razerLine("00 00 1f 00 00 00 03 0f 04 00 01 ff", "f6"),
		razerLine("00 00 1f 00 00 00 0c 0f 02 01 00 08", "08"),
		razerLine("00 00 1f 00 00 00 0c 0f 02 00 00 01", "00"),
		razerLine("00 00 1f 00 00 00 0c 0f 02 00 00 03", "02"),
		razerLine("00 00 1f 00 00 00 0c 0f 02 00 00 00", "01"),
		razerLine(razerColor+"ff", "de"),
		razerLine("00 00 1f 00 00 00 47 0f 03 00 00 00 00 0a ff", "be"),
		razerLine("00 00 1f 00 00 00 26 0f 03 00 00 01 00 0a ff", "de"),
		razerLine("00 00 1f 00 00 00 03 03 00 01 04 01", "04"),
		"00", "00 00 1f 00 00 00 0c 0f 02")
	for _, named := range [][]byte{{0x00, 0x82}, {0x00, 0x04}, {0x00, 0x05}, {0x04, 0x05}, {0x04, 0x06}, {0x0f, 0x04}, {0x0f, 0x02, 0x01}} {
		if !slices.ContainsFunc(d.Never, func(f Forbidden) bool { return f.At == 7 && slices.Equal(f.Prefix, named) }) {
			t.Errorf("% x isn't named as never sent", named)
		}
	}
	for _, p := range d.packets() {
		if set := p.Bytes[8]&0x80 == 0; set && p.Bytes[9] != 0 {
			t.Errorf("% x would be saved", p.Bytes)
		}
	}
}

func TestOnlyTheBasilisksThirdInterfaceIsUsed(t *testing.T) {
	d := deviceOf(t, 0x1532, 0x0099)
	cs := razerCollections()
	if d.takes(cs[0]) || !d.takes(cs[1]) {
		t.Error("the wrong collection")
	}
	if _, err := newGate(d, cs[1]); err != nil {
		t.Error(err)
	}
	cs[1].FeatureLen = 90
	if _, err := newGate(d, cs[1]); err == nil {
		t.Error("90 bytes accepted")
	}
}

func TestSynapseBlocks(t *testing.T) {
	for file, want := range map[string]string{
		"Razer Synapse 3.exe": "Razer Synapse", "Razer Synapse.exe": "Razer Synapse", "RzSynapse.exe": "Razer Synapse", "RazerAppEngine.exe": "Razer Synapse",
		"Razer Synapse Service.exe": "", "Razer Synapse Service Process.exe": "", "RazerCentralService.exe": "",
	} {
		if got := strings.Join(programsIn([]string{file}, deviceOf(t, 0x1532, 0x0099).Programs), ","); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
	b := razerBench(t)
	b.running = []string{"Razer Synapse Service.exe"}
	b.press("1", "", "n", "stop", "n", "")
	b.run()
	wants(t, "report", b.report.String(), "Also running: Razer Synapse Service\n", "  the logo: "+textNoneTyped)
}
