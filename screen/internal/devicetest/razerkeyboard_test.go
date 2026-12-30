// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	keyboardRow  = "00 00 1f 00 00 00 4a 0f 03 00 00 %02x 00 16"
	keyboardShow = "00 00 1f 00 00 00 0c 0f 02 00 00 08"
)

type hashed struct {
	packet, hash string
}

func keyboardBlack(row int) hashed {
	hashes := []string{
		"1e4ca0ebb19f02fd", "105e3dad5d184bb5", "e8b58f58542f1671", "a05a681b5bcfc3dd",
		"ba82ea87dcc2fb2c", "74adef56a3ccfff9", "09f6620986e4fb9f", "a746b03a28607808",
	}
	return hashed{razerLine(fmt.Sprintf(keyboardRow, row), []string{"50", "51", "52", "53", "54", "55", "56", "57"}[row]), hashes[row]}
}

func keyboardKeys(row int, color string) hashed {
	hashes := map[string][]string{
		" ff 00 00": {"89439be4ec649df6", "2aeb6f4e4e021e2b", "a7b24600c99ac5a2", "e4a1b3de49689fa9", "964eaa8b8e376988", "955efc96e62fed88"},
		" 00 ff 00": {"b73d8dbbbb24a435", "19f3cea9ebe90a3c", "0e2f7721645f8caf", "6ebe930c0d25d1df", "cc165c7d0ee9ce03", "2c16edc38c8cc87e"},
		" 00 00 ff": {"875dc0d95b4d7b73", "6b05e18efbe03c03", "7541aecf2f10cc9f", "e163b20b74951118", "196c7a7307a00517", "e500f42a89c4eb65"},
	}
	return hashed{
		razerLine(fmt.Sprintf(keyboardRow, row)+strings.Repeat(color, 23), []string{"af", "ae", "ad", "ac", "ab", "aa"}[row]),
		hashes[color][row],
	}
}

func keyboardStrip(right bool, color string) hashed {
	before, hashes := 0, map[string]string{" ff 00 00": "0602d63242375f26", " 00 ff 00": "e9e08f214cbee720", " 00 00 ff": "cff71b0a681fd5dc"}
	if right {
		before, hashes = 9, map[string]string{" ff 00 00": "b383289463198ddc", " 00 ff 00": "6032afa69380a160", " 00 00 ff": "60c6a5f33b6c4741"}
	}
	start := fmt.Sprintf(keyboardRow, 6) + strings.Repeat(" 00 00 00", before) + strings.Repeat(color, 9)
	return hashed{razerLine(start, "a9"), hashes[color]}
}

func keyboardStep(part int, color string) []hashed {
	var out []hashed
	for row := range 8 {
		switch {
		case color != "" && part == 0 && row < 6:
			out = append(out, keyboardKeys(row, color))
		case color != "" && part > 0 && row == 6:
			out = append(out, keyboardStrip(part == 2, color))
		default:
			out = append(out, keyboardBlack(row))
		}
	}
	return append(out, hashed{razerLine(keyboardShow, "09"), "aeeb283a41437099"})
}

func keyboardSteps() [][]string {
	var out [][]string
	for part := range 3 {
		for _, color := range []string{" ff 00 00", " 00 ff 00", " 00 00 ff", ""} {
			var step []string
			for _, h := range keyboardStep(part, color) {
				step = append(step, h.packet)
			}
			out = append(out, step)
		}
	}
	return out
}

func keyboardReads() []hashed {
	return []hashed{
		{razerLine("00 00 ff 00 00 00 02 00 81", "83"), "1a681ade86368cb2"},
		{razerLine("00 00 ff 00 00 00 02 00 84", "86"), "f64fcca3a312edc2"},
		{razerLine("00 00 ff 00 00 00 02 00 86", "84"), "65e946198eaac5b5"},
		{razerLine("00 00 1f 00 00 00 01 00 c0", "c1"), "cb80d917887c7dfa"},
		{razerLine("00 00 1f 00 00 00 03 0f 84 01 05", "8c"), "e69944108a7ac420"},
	}
}

func keyboardReadPackets() []string {
	var out []string
	for _, h := range keyboardReads() {
		out = append(out, h.packet)
	}
	return out
}

func keyboardAnswers(t *testing.T) [][]byte {
	var out [][]byte
	for _, s := range []string{
		razerLine("00 02 ff 00 00 00 02 00 81 01 03", "81"),
		razerLine("00 02 ff 00 00 00 01 00 84 03", "86"),
		razerLine("00 02 ff 00 00 00 02 00 86 01 80", "05"),
		razerLine("00 02 1f 00 00 00 02 00 c0 00 02", "c0"),
		razerLine("00 02 1f 00 00 00 03 0f 84 01 05 ff", "73"),
	} {
		out = append(out, filled(t, 91, s))
	}
	return out
}

func keyboardCollections() []device.HIDCollection {
	c := func(path string, iface int, page, usage uint16, in, out, feature int) device.HIDCollection {
		return device.HIDCollection{
			Path: path, Vendor: 0x1532, Product: 0x0287, Release: 0x0101, Name: "RzVirt_01", Interface: iface, Number: -1,
			UsagePage: page, Usage: usage, InputLen: in, OutputLen: out, FeatureLen: feature,
		}
	}
	keys := c("the keys", 0, 1, 6, 9, 2, 0)
	keys.Caps = []device.HIDCap{{Kind: device.InputReport, Button: true}, {Kind: device.OutputReport, Button: true}}
	lamps := c("the lamp array", 4, 0x59, 1, 0, 0, 51)
	lamps.Caps = []device.HIDCap{{Kind: device.FeatureReport, ReportID: 1, UsagePage: 0x59, BitSize: 16, Count: 1}}
	return []device.HIDCollection{keys, c("the colors", 3, 1, 0, 0, 0, 91), lamps}
}

func keyboardBench(t *testing.T) *bench {
	b := newBench(t, deviceOf(t, 0x1532, 0x0287))
	b.cs = keyboardCollections()
	b.lighting = WindowsLighting{This: TurnedOff}
	b.setup = func(f *Fake) {
		for i, a := range keyboardAnswers(t) {
			f.reads[i].Example = a
		}
	}
	return b
}

func TestTheTypedKeyboardPacketsHaveTheirHashes(t *testing.T) {
	all := keyboardReads()
	for part := range 3 {
		for _, color := range []string{" ff 00 00", " 00 ff 00", " 00 00 ff", ""} {
			all = append(all, keyboardStep(part, color)...)
		}
	}
	for _, h := range all {
		b := filled(t, 91, h.packet)
		if got := fmt.Sprintf("%x", sha256.Sum256(b))[:16]; got != h.hash {
			t.Errorf("%s: %s, want %s", h.packet, got, h.hash)
		}
	}
}

func TestTheBlackWidow(t *testing.T) {
	b := keyboardBench(t)
	b.press("1", "").press(zoneKeys...).press("n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	if b.opened != 1 || b.fakes[0].c.Path != "the colors" {
		t.Errorf("opened %d times, %q", b.opened, b.fakes[0].c.Path)
	}
	wantSent(t, b.fakes[0].Sent, 91, slices.Concat(keyboardReadPackets(), slices.Concat(keyboardSteps()[:4]...))...)
	if n := b.fakes[0].Reads; n != 5 {
		t.Errorf("%d answers read, want those of the 5 reads only", n)
	}
	wants(t, "screen", b.out.String(), "1. Razer BlackWidow V4 (1532:0287): colors", "Unplug the keyboard and plug it in again. Did your old lighting come back?", textRazerStart)
	wants(t, "report", b.report.String(),
		" Step 1 of 4: the key lighting turns red.\n", " Step 4 of 4: the key lighting turns off.\n",
		"Version 1.3\n", "Device mode 03 00\n", "Keyboard layout 01\n", "Polling rate 4000 Hz\n", "Stored brightness of LED 05: 255 of 255\n",
		"interface 3, usage page 0001 usage 0000, input 0, output 0, feature 91 bytes\n")
}

func TestKeyboardStrips(t *testing.T) {
	b := keyboardBench(t)
	b.press("1", "").press(zoneKeys...).press("n", "n", "")
	b.run()
	if strings.Contains(b.out.String(), "light strip") {
		t.Error("asked about strips on the BlackWidow V4")
	}
	for _, line := range slices.Concat(keyboardSteps()[4:7], keyboardSteps()[8:11]) {
		refuses(t, b.sys.Devices[0], device.FeatureReport, line[6])
	}
	for answer, count := range map[string]int{"y": 3, "n": 1, "stop": 1} {
		b = keyboardBench(t)
		b.sys.Devices[0] = keyboardParts(askStrips)
		b.press("1", "").press(zoneKeys...).press(answer)
		for range count - 1 {
			b.press(zoneKeys...)
		}
		b.press("n", "n", "")
		b.run()
		wants(t, "screen", b.out.String(), "Does your keyboard have light strips on the sides?")
		wantSent(t, b.fakes[0].Sent, 91, slices.Concat(keyboardReadPackets(), slices.Concat(keyboardSteps()[:4*count]...))...)
	}
}

func TestTheBlackWidowsTwoFirmwares(t *testing.T) {
	d := deviceOf(t, 0x1532, 0x0287)
	cs := keyboardCollections()
	newer := cs[1]
	newer.UsagePage, newer.Usage = 0x0c, 1
	newer.Caps = []device.HIDCap{{Kind: device.FeatureReport, UsagePage: 0xff00, UsageMin: 2, UsageMax: 2, BitSize: 8, Count: 90}}
	for _, c := range []device.HIDCollection{cs[1], newer} {
		if !d.takes(c) {
			t.Errorf("%04x %04x isn't taken", c.UsagePage, c.Usage)
		}
		if _, err := newGate(d, c); err != nil {
			t.Errorf("%04x %04x: %v", c.UsagePage, c.Usage, err)
		}
	}
	for name, change := range map[string]func(*device.HIDCollection){
		"shorter":           func(c *device.HIDCollection) { c.FeatureLen = 90 },
		"longer":            func(c *device.HIDCollection) { c.FeatureLen = 92 },
		"another interface": func(c *device.HIDCollection) { c.Interface = 4 },
		"another usage":     func(c *device.HIDCollection) { c.Usage = 6 },
	} {
		c := cs[1]
		change(&c)
		if d.takes(c) {
			t.Errorf("%s is taken", name)
		}
	}
	if d.takes(cs[0]) || d.takes(cs[2]) {
		t.Error("the keys or the lamp array are taken")
	}
	numbered := cs[1]
	numbered.Caps = []device.HIDCap{{Kind: device.FeatureReport, ReportID: 5}}
	if _, err := newGate(d, numbered); !errors.Is(err, ErrNotListed) {
		t.Errorf("a collection that lists another report: %v", err)
	}
	mouse := razerCollections()[1]
	mouse.Caps = []device.HIDCap{{Kind: device.FeatureReport, ReportID: 5}}
	if _, err := newGate(deviceOf(t, 0x1532, 0x0099), mouse); !errors.Is(err, ErrNotListed) {
		t.Errorf("the mouse with a different report number: %v", err)
	}
}

func TestTheBlackWidowWaitsForDynamicLighting(t *testing.T) {
	b := keyboardBench(t)
	b.lighting = WindowsLighting{All: TurnedOn}
	b.press("1", "", "stop", "n", "")
	b.run()
	if b.opened != 0 || !slices.Contains(b.asked, "the lamp array") {
		t.Errorf("opened %d times, asked about %q", b.opened, b.asked)
	}
	wants(t, "screen", b.out.String(), "Dynamic Lighting in Windows is on for the Razer BlackWidow V4.")
}

func TestBlackWidowPacketsThatAreNeverSent(t *testing.T) {
	d := deviceOf(t, 0x1532, 0x0287)
	refuses(t, d, device.FeatureReport,
		razerLine("00 00 1f 00 00 00 0c 0f 02 01 00 08", "08"),
		razerLine("00 00 1f 00 00 00 0c 0f 02 01 05 01", "04"),
		razerLine("00 00 1f 00 00 00 0c 0f 02 00 00 01", "00"),
		razerLine("00 00 1f 00 00 00 03 0f 04 01 05 ff", "f1"),
		razerLine("00 00 1f 00 00 00 03 0f 04 00 05 ff", "f0"),
		razerLine("00 00 ff 00 00 00 02 00 04 03 00", "05"),
		razerLine("00 00 1f 00 00 00 02 00 04 00 00", "06"),
		razerLine("00 00 1f 00 00 00 02 00 40 00 02", "40"),
		razerLine("00 00 1f 00 00 00 01 00 05 01", "05"),
		razerLine("00 00 1f 00 00 00 03 03 00 01 08 01", "08"),
		razerLine("00 00 1f 00 00 00 03 03 02 01 07 00", "04"),
		razerLine("00 00 1f 00 00 00 02 03 0a 05 01", "0f"),
		razerLine("00 00 1f 00 00 00 46 03 0b ff 00 00 16", "a7"),
		razerLine("00 00 ff 00 00 00 16 00 82", "94"),
		razerLine(fmt.Sprintf(keyboardRow, 8), "58"),
		razerLine("00 00 1f 00 00 00 47 0f 03 00 00 00 00 16", "5d"),
		razerLine("00 00 1f 00 00 00 4a 0f 03 01 00 00 00 16", "51"),
		razerLine("00 00 1f 00 00 00 4a 0f 03 00 00 00 01 16", "51"),
		razerLine("00 00 1f 00 00 00 4a 0f 03 00 00 00 00 15", "53"),
		"00", "01", keyboardShow)
	for _, named := range [][]byte{
		{0x00, 0x82}, {0x00, 0x04}, {0x00, 0x05}, {0x00, 0x40}, {0x03, 0x00}, {0x03, 0x02}, {0x03, 0x0a}, {0x03, 0x0b},
		{0x0f, 0x04}, {0x0f, 0x02, 0x01}, {0x0f, 0x03, 0x01},
	} {
		if !slices.ContainsFunc(d.Never, func(f Forbidden) bool { return f.At == 7 && slices.Equal(f.Prefix, named) }) {
			t.Errorf("% x isn't named as never sent", named)
		}
	}
	for _, p := range d.packets() {
		set := p.Bytes[8]&0x80 == 0
		if set && (p.Bytes[9] != 0 || p.Reply != nil) {
			t.Errorf("% x would be saved, or its answer is read", p.Bytes)
		}
	}
}

func TestADarkKeyboardNamesItsStoredBrightness(t *testing.T) {
	b := keyboardBench(t)
	setup := b.setup
	b.setup = func(f *Fake) {
		setup(f)
		f.reads[4].Example = summed(t, "00 02 1f 00 00 00 03 0f 84 01 05 00")
	}
	b.press("1", "", "n", "n", "n", "")
	if code := b.run(); code != 0 {
		t.Fatalf("code %d\n%s", code, b.out.String())
	}
	s := keyboardSteps()
	wantSent(t, b.fakes[0].Sent, 91, slices.Concat(keyboardReadPackets(), s[0], s[3])...)
	wants(t, "report", b.report.String(), "  the key lighting: "+textNoneTyped+" (stored brightness of LED 05: 0 of 255)\n")
}
