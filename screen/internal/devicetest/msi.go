// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"strconv"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func mysticRead(n int) Read {
	example := make([]byte, n)
	example[0] = 0x52
	copy(example[1:], []byte{1, 0x20, 0x80, 0xff, 0x32, 0xff, 0x40, 0x10})
	return Read{
		Name: "lighting settings", Answer: Packet{Kind: device.FeatureReport, Bytes: []byte{0x52}},
		Example: example, Facts: mysticFacts,
		Check: func(a []byte) error {
			if len(a) != n || a[0] != 0x52 {
				return fmt.Errorf("expected feature report 52 of %d bytes", n)
			}
			return nil
		},
	}
}

func mysticFacts(a []byte) []string {
	var lines []string
	add := func(name string, at, size int) {
		lines = append(lines, mysticZone(name, a[at:at+size]))
	}
	add("JRGB1", 1, 10)
	first, count := 51, 6
	if len(a) == 185 {
		add("JPIPE1", 11, 10)
		add("JPIPE2", 21, 10)
		add("JRAINBOW1", 31, 11)
		add("JRAINBOW2", 42, 11)
		add("JCORSAIR", 53, 11)
		add("outer ring", 64, 10)
		add("onboard", 74, 10)
		first, count = 84, 9
	} else {
		add("JRAINBOW1", 11, 10)
		add("JCORSAIR", 21, 10)
		add("outer ring", 31, 10)
		add("onboard", 41, 10)
		if len(a) == 162 {
			count = 10
		}
	}
	for i := range count {
		name := fmt.Sprintf("onboard %d", i+1)
		if len(a) == 162 && i == 9 {
			name += " / JRAINBOW2"
		}
		add(name, first+10*i, 10)
	}
	if len(a) != 112 {
		add("JRGB2", len(a)-11, 10)
	}
	return append(lines, fmt.Sprintf("save flag: %02x", a[len(a)-1]))
}

func mysticZone(name string, b []byte) string {
	effect := strconv.Itoa(int(b[0]))
	switch b[0] {
	case 0:
		effect = "off"
	case 1:
		effect = "one color"
	case 2:
		effect = "breathing"
	}
	if len(b) == 11 {
		name += fmt.Sprintf(" (count %d)", b[10])
	}
	return fmt.Sprintf("%s: %s, #%X, #%X, speed %d, brightness %d, bytes % x",
		name, effect, b[1:4], b[5:8], b[4]&3, b[4]>>2&31, b)
}
