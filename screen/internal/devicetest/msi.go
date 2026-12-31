// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"strconv"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const mysticEffectMost = 0x2f

type mysticPart struct {
	name     string
	at, size int
}

func mysticRead(n int) Read {
	example := make([]byte, n)
	example[0] = 0x52
	copy(example[1:], []byte{1, 0x20, 0x80, 0xff, 0x32, 0xff, 0x40, 0x10})
	return Read{
		Name: "lighting settings", Answer: Packet{Kind: device.FeatureReport, Bytes: []byte{0x52}},
		Example: example, Need: n, Facts: mysticFacts,
		Known: func(a []byte) []Span {
			out := []Span{{From: 0, To: 1}, {From: n - 1, To: n}}
			for _, p := range mysticParts(n) {
				out = append(out, Span{From: p.at, To: p.at + 1})
				if a[p.at] > mysticEffectMost {
					continue
				}
				for _, s := range []Span{{From: 1, To: 4}, {From: 4, To: 5}, {From: 5, To: 8}, {From: 8, To: 9}, {From: 10, To: p.size}} {
					out = append(out, Span{From: p.at + s.From, To: p.at + s.To})
				}
			}
			return out
		},
	}
}

func mysticParts(n int) []mysticPart {
	var parts []mysticPart
	add := func(name string, at, size int) { parts = append(parts, mysticPart{name, at, size}) }
	add("JRGB1", 1, 10)
	first, count := 51, 6
	if n == 185 {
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
		if n == 162 {
			count = 10
		}
	}
	for i := range count {
		name := fmt.Sprintf("onboard %d", i+1)
		if n == 162 && i == 9 {
			name += " / JRAINBOW2"
		}
		add(name, first+10*i, 10)
	}
	if n != 112 {
		add("JRGB2", n-11, 10)
	}
	return parts
}

func mysticFacts(a []byte) []string {
	var lines []string
	for _, p := range mysticParts(len(a)) {
		lines = append(lines, mysticZone(p.name, a[p.at:p.at+p.size]))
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
	if b[0] > mysticEffectMost {
		return fmt.Sprintf(textOddEffect, name, b[0])
	}
	if len(b) == 11 {
		name += fmt.Sprintf(" (count %d)", b[10])
	}
	return fmt.Sprintf("%s: %s, #%X, #%X, speed %d, brightness %d, flags %02x %02x",
		name, effect, b[1:4], b[5:8], b[4]&3, b[4]>>2&31, b[4], b[8])
}
