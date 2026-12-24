// SPDX-License-Identifier: GPL-2.0-or-later

package streamdeck

import (
	"fmt"
	"strings"
)

// What the test programs send to a Stream Deck XL. Every command is as
// Elgato's HID documentation describes it; used for its facts only:
//
//   - General Reference, https://docs.elgato.com/streamdeck/hid/general:
//     the three report structures (feature reports of 32 bytes and output
//     reports of 1024 bytes, both padded with zeros), the key press input
//     report, Show Logo, Set Backlight Brightness;
//   - Stream Deck XL, https://docs.elgato.com/streamdeck/hid/stream-deck-xl:
//     Update Key Image, the key index layout (0 top left to 31 bottom
//     right, row by row), the key picture (96 x 96 pixels, JPEG, rotated
//     180 degrees before upload).
//
// Second reading, for its facts only and with no code taken:
// python-elgato-streamdeck, src/StreamDeck/Devices/StreamDeckXL.py (MIT
// by its file header), which builds the same three commands with the same
// bytes, flips the key picture on both axes (the same as 180 degrees) and
// reads the keys from byte 4 of the input report.

const (
	// OutputLen is an output report: 1024 bytes, report id included.
	OutputLen = 1024
	// ImageHeaderLen is the header of an Update Key Image report, and
	// imageChunkLen what fits after it.
	ImageHeaderLen = 8
	imageChunkLen  = OutputLen - ImageHeaderLen

	reportInput   byte = 0x01 // input reports
	reportOutput  byte = 0x02 // output reports
	cmdKeyPress   byte = 0x00 // input: key press state change
	cmdKeyImage   byte = 0x07 // output: Update Key Image
	cmdShowLogo   byte = 0x02 // setter: Show Logo
	cmdBrightness byte = 0x08 // setter: Set Backlight Brightness

	// KeyCount is the keys of the XL, KeyRows by KeyColumns, numbered from
	// 0 at the top left to 31 at the bottom right, row by row.
	KeyRows, KeyColumns      = 4, 8
	KeyCount                 = KeyRows * KeyColumns
	KeyTopLeft          byte = 0
	KeyBottomRight      byte = KeyCount - 1

	// KeySize is the width and the height of a key's picture in pixels.
	KeySize = 96

	// KeyReportLen is the key press report as far as it is read: the
	// header of 4 bytes and one byte per key.
	KeyReportLen = 4 + KeyCount

	// The two brightness values of the tests, in per cent.
	BrightnessLow  byte = 30
	BrightnessFull byte = 100
)

// BrightnessReport is Set Backlight Brightness (General Reference): feature
// report 03, command 08, byte 2 the value from 0 to 100, zeros up to 32
// bytes.
func BrightnessReport(percent byte) []byte {
	b := make([]byte, FeatureLen)
	b[0], b[1], b[2] = Setter, cmdBrightness, percent
	return b
}

// LogoReport is Show Logo (General Reference): feature report 03, command
// 02, zeros up to 32 bytes. The documentation advises it before a
// connection is closed, to bring back what the device shows by default; it
// is the reset of the test.
func LogoReport() []byte {
	b := make([]byte, FeatureLen)
	b[0], b[1] = Setter, cmdShowLogo
	return b
}

// KeyImageReports is Update Key Image (Stream Deck XL page) for one
// picture: output reports of 1024 bytes, each with the header
//
//	0: report id 02, 1: command 07, 2: key index,
//	3: 01 on the last chunk, else 00,
//	4 and 5: the bytes of the picture in this chunk, little endian,
//	6 and 7: the chunk's number from 0, little endian,
//
// then the bytes of the picture, and zeros up to 1024 bytes.
func KeyImageReports(key byte, picture []byte) [][]byte {
	var out [][]byte
	for n := 0; len(picture) > 0; n++ {
		size := min(len(picture), imageChunkLen)
		r := make([]byte, OutputLen)
		r[0], r[1], r[2] = reportOutput, cmdKeyImage, key
		if size == len(picture) {
			r[3] = 1
		}
		r[4], r[5] = byte(size), byte(size>>8)
		r[6], r[7] = byte(n), byte(n>>8)
		copy(r[ImageHeaderLen:], picture[:size])
		out = append(out, r)
		picture = picture[size:]
	}
	return out
}

// PressedKeys reads a key press report (General Reference): report id 01,
// command 00, at 2 and 3 the number of keys, from byte 4 one byte per key,
// 00 or 01 when pressed. ok is false for any other report.
func PressedKeys(r []byte) (keys []int, ok bool) {
	if len(r) < 4 || r[0] != reportInput || r[1] != cmdKeyPress {
		return nil, false
	}
	n := min(int(r[2])|int(r[3])<<8, KeyCount, len(r)-4)
	for i, b := range r[4 : 4+n] {
		if b != 0 {
			keys = append(keys, i)
		}
	}
	return keys, true
}

// ParseKey reads "2 5" as row 2, column 5; a comma between the numbers
// counts as a space. ok is false for anything that is not a row from 1 to
// 4 and a column from 1 to 8.
func ParseKey(s string) (row, column int, ok bool) {
	f := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(f) != 2 {
		return 0, 0, false
	}
	for i, p := range []*int{&row, &column} {
		if _, err := fmt.Sscan(f[i], p); err != nil || fmt.Sprint(*p) != f[i] {
			return 0, 0, false
		}
	}
	if row < 1 || row > KeyRows || column < 1 || column > KeyColumns {
		return 0, 0, false
	}
	return row, column, true
}
