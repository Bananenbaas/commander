// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestPrintRazerPackets(t *testing.T) {
	name := os.Getenv("RAZER_PACKETS")
	if name == "" {
		t.Skip("set RAZER_PACKETS to the file to write")
	}
	yes := map[bool]string{true: "yes", false: "no"}
	var out strings.Builder
	out.WriteString("# SPDX-License-Identifier: GPL-2.0-or-later\n")
	out.WriteString("# Printed by print_packets_test.go from screen/internal/devicetest/razer.go; docs/code/rust/family-razer.md says how\n")
	out.WriteString("# device|what|name|color|wait in ms|the answer is read|bytes\n")
	line := func(d Device, what, name, color string, p Packet, answer bool) {
		fmt.Fprintf(&out, "%04x:%04x|%s|%s|%s|%d|%s|%x\n", d.Vendor, d.Product, what, name, color, p.Wait.Milliseconds(), yes[answer], p.Bytes)
	}
	print := func(d Device, what string, zones []Zone) {
		for _, z := range zones {
			for _, s := range z.Shows {
				for _, p := range s.Packets {
					line(d, what, z.Name, s.Color, p, p.Reply != nil)
				}
			}
		}
	}
	for _, d := range razerDevices() {
		for _, r := range d.Reads {
			line(d, "read", r.Name, "", r.Ask, true)
		}
		print(d, "color", d.Zones)
	}
	print(keyboardParts(hasStrips), "strip", keyboardParts(hasStrips).Zones[1:])
	if err := os.WriteFile(name, []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
