// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/answer"
)

const (
	auraLen     = 65
	auraNameAt  = 2
	auraNameEnd = 18

	auraHeadersAt    = 6
	auraLEDsAt       = 0x1f
	auraRGBHeadersAt = 0x21
)

var auraName = regexp.MustCompile(`^AU[A-Z0-9]{0,4}(?:-[A-Z0-9]{1,8}){0,3}$`)

func auraReads(product uint16) []Read {
	firmware := make([]byte, auraLen)
	firmware[0], firmware[1] = 0xec, 2
	copy(firmware[auraNameAt:], "AURA-EXAMPLE-001")
	table := make([]byte, auraLen)
	table[0], table[1], table[auraHeadersAt], table[auraLEDsAt], table[auraRGBHeadersAt] = 0xec, 0x30, 3, 12, 2
	whole := func(b []byte) bool { return len(b) == auraLen }
	counted := slices.Contains([]uint16{0x18f3, 0x1939, 0x1aa6, 0x1bed, 0x19af}, product)
	known := []Span{{From: 0, To: 2}, {From: auraHeadersAt, To: auraHeadersAt + 1}}
	if counted {
		known = append(known, Span{From: auraLEDsAt, To: auraLEDsAt + 1}, Span{From: auraRGBHeadersAt, To: auraRGBHeadersAt + 1})
	}
	return []Read{
		{
			Name: "firmware", Ask: outputPacket(0xec, 0x82), Answer: inputPacket(0xec, 0x02),
			Example: firmware, Is: whole, Need: auraLen,
			Known: answer.Spans(Span{From: 0, To: 2}),
			Texts: []answer.Text{{Span: Span{From: auraNameAt, To: auraNameEnd}, Form: auraName}},
			Facts: func(a []byte) []string {
				name, _, _ := bytes.Cut(a[auraNameAt:auraNameEnd], []byte{0})
				if len(name) == 0 {
					return []string{textNoFirmwareName}
				}
				return []string{"firmware: " + string(name)}
			},
		},
		{
			Name: "lighting table", Ask: outputPacket(0xec, 0xb0), Answer: inputPacket(0xec, 0x30),
			Example: table, Is: whole, Need: auraLen,
			Known: answer.Spans(known...),
			Facts: func(a []byte) []string {
				lines := []string{fmt.Sprintf("addressable headers: %d", a[auraHeadersAt]) + textOwnLights}
				if counted {
					lines = append(lines, fmt.Sprintf("LEDs including RGB headers: %d", a[auraLEDsAt]), fmt.Sprintf("RGB headers: %d", a[auraRGBHeadersAt]))
				}
				return lines
			},
		},
	}
}
