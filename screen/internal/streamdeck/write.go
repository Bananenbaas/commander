// SPDX-License-Identifier: GPL-2.0-or-later

package streamdeck

import (
	"fmt"
	"strings"
)

// Source: docs.elgato.com/streamdeck/hid/general (Elgato's documentation, facts only)
// Source: docs.elgato.com/streamdeck/hid/stream-deck-xl (Elgato's documentation, facts only)

const (
	OutputLen      = 1024
	ImageHeaderLen = 8
	imageChunkLen  = OutputLen - ImageHeaderLen

	reportInput   byte = 0x01
	reportOutput  byte = 0x02
	cmdKeyPress   byte = 0x00
	cmdKeyImage   byte = 0x07
	cmdShowLogo   byte = 0x02
	cmdBrightness byte = 0x08

	KeyRows, KeyColumns      = 4, 8
	KeyCount                 = KeyRows * KeyColumns
	KeyTopLeft          byte = 0
	KeyBottomRight      byte = KeyCount - 1

	KeySize = 96

	KeyReportLen = 4 + KeyCount

	BrightnessLow  byte = 30
	BrightnessFull byte = 100
)

func BrightnessReport(percent byte) []byte {
	b := make([]byte, FeatureLen)
	b[0], b[1], b[2] = Setter, cmdBrightness, percent
	return b
}

func LogoReport() []byte {
	b := make([]byte, FeatureLen)
	b[0], b[1] = Setter, cmdShowLogo
	return b
}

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
