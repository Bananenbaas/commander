// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

const (
	keyBinding   = "80 02 05 1d"
	mediaBinding = "80 03 01 8a"
	macroBinding = "00 07 5a 5b"
)

func madeUpProfile(name string, at int) []byte {
	s := bytes.Repeat([]byte{0xff}, 255)
	copy(s, []byte{1, 2, 1, 0x90, 0x01, 0x20, 0x03, 0x40, 0x06})
	copy(s[32:], []byte{0x80, 0x01, 0x00, 0x01, 0x80, 0x02, 0x05, 0x1d, 0x80, 0x03, 0x01, 0x8a, 0x00, 0x07, 0x5a, 0x5b, 0x90, 0x05, 0x00, 0x00})
	copy(s[96:], []byte{0x80, 0x02, 0x05, 0x1d})
	copy(s[208:], []byte{0x0a, 0x11, 0x22, 0x33})
	for i, u := range utf16.Encode([]rune(name)) {
		s[at+2*i], s[at+2*i+1] = byte(u), byte(u>>8)
	}
	crc := g703.CRC(s[:253])
	s[253], s[254] = byte(crc>>8), byte(crc)
	return s
}

func readProfile(t *testing.T, format byte, profile []byte) string {
	t.Helper()
	m := hidpp.NewFakeMouse()
	m.Description[1] = format
	directory := bytes.Repeat([]byte{0xff}, 255)
	copy(directory, []byte{0x00, 0x01, 0x01, 0x00})
	m.Sectors[0x0000], m.Sectors[0x0001] = directory, profile
	var raw bytes.Buffer
	sum, names := readHIDPP(&raw, m.Transport(), 0, fixedClock)
	if len(names) != 1 {
		t.Fatalf("format %d: %d devices answered", format, len(names))
	}
	return raw.String() + strings.Join(sum, "\n") + "\n"
}

func TestTheNameOfAProfileStaysOut(t *testing.T) {
	const name = "Zoe's work"
	for format := range byte(12) {
		at := 160
		if format < 2 || format > 4 {
			at = 100
		}
		text := readProfile(t, format, madeUpProfile(name, at))
		for i, u := range name {
			if strings.Contains(text, fmt.Sprintf("%02x 00 %02x 00", u, name[min(i+1, len(name)-1)])) {
				t.Errorf("format %d: a part of the name is in the report", format)
			}
		}
		if !strings.Contains(text, "  sector 0001: read whole, its CRC matches\n") || !strings.Contains(text, "  directory: 0001 enabled\n") {
			t.Errorf("format %d: the profile wasn't read whole:\n%s", format, text)
		}
	}
}

func TestTheKeysOfAProfileStayOut(t *testing.T) {
	text := readProfile(t, 3, madeUpProfile("", 160))
	for _, secret := range []string{keyBinding, "05 1d", mediaBinding, "01 8a", macroBinding, "5a 5b"} {
		if strings.Contains(text, secret) {
			t.Errorf("%q is in the report", secret)
		}
	}
	for _, want := range []string{
		"params 00 01 00 00 answer 01 02 01 90 01 20 03 40 06 ff",
		"params 00 01 00 20 answer 80 01 00 01 80 02 xx xx 80 03 xx xx 00 07 xx xx (",
		"params 00 01 00 30 answer 90 05 00 00 ff ff ff ff",
		"params 00 01 00 60 answer 80 02 xx xx ff ff ff ff",
		"params 00 01 00 a0 answer xx xx xx xx xx xx xx xx xx xx xx xx xx xx xx xx (",
		"params 00 01 00 c0 answer xx xx xx xx xx xx xx xx xx xx xx xx xx xx xx xx (",
		"params 00 01 00 d0 answer 0a 11 22 33 ff",
		"ff xx xx (",
		"params 00 00 00 00 answer 00 01 01 00 ff",
		textNamesLeftOut + "\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the report lacks %q", want)
		}
	}
	if strings.Contains(text, textMemoryLeftOut) {
		t.Error("the report says the whole memory is left out")
	}
}

func TestAMemoryTheTestDoesNotKnowStaysOut(t *testing.T) {
	for name, change := range map[string]func(*hidpp.FakeMouse){
		"another format": func(m *hidpp.FakeMouse) { m.Description[1] = 5 },
		"another memory": func(m *hidpp.FakeMouse) { m.Description[0] = 2 },
		"another length": func(m *hidpp.FakeMouse) { m.Description[8] = 0xf0 },
	} {
		m := hidpp.NewFakeMouse()
		change(m)
		directory := bytes.Repeat([]byte{0xff}, 255)
		copy(directory, []byte{0x00, 0x01, 0x01, 0x00})
		m.Sectors[0x0000], m.Sectors[0x0001] = directory, bytes.Repeat([]byte{0xa7}, 255)
		var raw bytes.Buffer
		readHIDPP(&raw, m.Transport(), 0, fixedClock)
		if strings.Contains(raw.String(), "a7") {
			t.Errorf("%s: a byte of the memory is in the report", name)
		}
		if !strings.Contains(raw.String(), textMemoryLeftOut+"\n") || strings.Contains(raw.String(), textNamesLeftOut) {
			t.Errorf("%s: the report doesn't say that the memory is left out", name)
		}
	}
}

func TestAnAnswerToAnotherProgramShowsOnlyItsCommand(t *testing.T) {
	p := razerProducts[0x025c]
	f := &fakeRazer{answer: func(req []byte) []byte {
		a := bytes.Clone(req)
		a[razerStatusAt], a[razerIDAt] = razerSuccess, 0x82
		copy(a[razerArgsAt:], "SER1AL9876")
		a[razerCRCAt] = razerCRC(a)
		return a
	}}
	var raw bytes.Buffer
	readRazer(&raw, f, p, f.sleep, fixedClock)
	checkNoSerial(t, raw.String())
	if want := "answer 02 ff 00 00 00 02 00 82 + 82 bytes left out (0.0 ms), does not match the request\n"; !strings.Contains(raw.String(), want) {
		t.Errorf("the report lacks %q:\n%s", want, raw.String())
	}
}
