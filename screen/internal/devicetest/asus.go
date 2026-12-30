// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"fmt"
)

func auraReads(product uint16) []Read {
	firmware := make([]byte, 65)
	firmware[0], firmware[1] = 0xec, 2
	copy(firmware[2:], "AURA-EXAMPLE-001")
	table := make([]byte, 65)
	table[0], table[1], table[6], table[0x1f], table[0x21] = 0xec, 0x30, 3, 12, 2
	return []Read{
		{
			Name: "firmware", Ask: outputPacket(0xec, 0x82), Answer: inputPacket(0xec, 0x02),
			Example: firmware, Mask: []Span{{From: 18, To: 65}},
			Facts: func(a []byte) []string {
				name, _, _ := bytes.Cut(a[2:18], []byte{0})
				return []string{"firmware: " + clean(string(name))}
			},
		},
		{
			Name: "lighting table", Ask: outputPacket(0xec, 0xb0), Answer: inputPacket(0xec, 0x30),
			Example: table, Mask: []Span{{From: 2, To: 4}, {From: 64, To: 65}},
			Facts: func(a []byte) []string {
				lines := []string{fmt.Sprintf("addressable headers: %d", a[6])}
				switch product {
				case 0x18f3, 0x1939, 0x1aa6, 0x1bed, 0x19af:
					leds, headers := a[0x1f], a[0x21]
					if headers > leds {
						headers = 0
					}
					lines = append(lines, fmt.Sprintf("LEDs including RGB headers: %d", leds), fmt.Sprintf("RGB headers: %d", headers))
				}
				return lines
			},
		},
	}
}
