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
	m.Sectors[0x0000], m.Sectors[0x0001] = directoryOf(0x00, 0x01, 0x01, 0x00), profile
	var raw bytes.Buffer
	sum, names := readHIDPP(&raw, m.Transport(), Access{Clock: fixedClock})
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
		read := strings.Contains(text, "  sector 0001: read whole, its CRC matches\n") && strings.Contains(text, "  directory: 0001 enabled\n")
		if known := format >= 2 && format <= 4; read != known || strings.Contains(text, textMemoryLeftOut) == known {
			t.Errorf("format %d: read %v:\n%s", format, read, text)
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
		"params 00 01 00 00 answer 16 bytes of the profile memory (",
		"sector 0001 bytes 0 to 15: 01 02 01 90 01 20 03 40 06 ff ff ff ff ff ff ff\n",
		"sector 0001 bytes 32 to 47: 80 01 00 01 80 02 xx xx 80 03 xx xx 00 xx xx xx\n",
		"sector 0001 bytes 48 to 63: 90 05 00 00 ff ff ff ff ff ff ff ff ff ff ff ff\n",
		"sector 0001 bytes 96 to 111: 80 02 xx xx ff ff ff ff ff ff ff ff ff ff ff ff\n",
		"sector 0001 bytes 160 to 175: xx xx xx xx xx xx xx xx xx xx xx xx xx xx xx xx\n",
		"sector 0001 bytes 192 to 207: xx xx xx xx xx xx xx xx xx xx xx xx xx xx xx xx\n",
		"sector 0001 bytes 208 to 223: 0a 11 22 33 ff ff ff ff ff ff ff ff ff ff ff ff\n",
		" ff + xx xx\n",
		"sector 0000 bytes 0 to 15: 00 01 01 00 + 12 x ff\n",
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

func TestAnAnswerToAnotherProgramShowsNothing(t *testing.T) {
	p := razerProducts[0x025c]
	f := &fakeRazer{answer: func(req []byte) []byte {
		a := bytes.Clone(req)
		a[razerStatusAt], a[razerIDAt] = razerSuccess, 0x82
		copy(a[razerArgsAt:], "SER1AL9876")
		a[razerCRCAt] = razerCRC(a)
		return a
	}}
	var raw bytes.Buffer
	readRazer(&raw, f, p, Access{Sleep: f.sleep, Clock: fixedClock})
	checkNoSerial(t, raw.String())
	if want := "answer of 91 bytes left out, because it belongs to another command (0.0 ms)\n"; !strings.Contains(raw.String(), want) {
		t.Errorf("the report lacks %q:\n%s", want, raw.String())
	}
}

func TestColorsThatLookLikeTextKeepTheProfile(t *testing.T) {
	b := make([]byte, profileSize)
	b[0], b[ledsAt] = 1, 0x0a
	copy(b[3:], []byte{0x38, 0x31, 0x46, 0x37})
	copy(b[ledsAt+1:], []byte{0x6a, 0x4d, 0x79, 0x4e, 0x20})
	sum := g703.CRC(b[:profileCRCAt])
	b[profileCRCAt], b[profileCRCAt+1] = byte(sum>>8), byte(sum)
	a, err := (&session{}).sectorRule(1).Take(b, len(b))
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Part(ledsAt, ledsAt+ledLen); got != "0a + 4 bytes left out + 20 00 00 00 00 00" {
		t.Errorf("%s", got)
	}
	if got := a.Part(0, 13); got != "01 00 00 + 4 bytes left out + 00 00 00 00 00 00" {
		t.Errorf("%s", got)
	}
}
