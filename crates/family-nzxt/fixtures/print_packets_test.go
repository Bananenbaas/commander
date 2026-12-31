// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestPrintNZXTPackets(t *testing.T) {
	name := os.Getenv("NZXT_PACKETS")
	if name == "" {
		t.Skip("set NZXT_PACKETS to the file to write")
	}
	var out strings.Builder
	out.WriteString("# SPDX-License-Identifier: GPL-2.0-or-later\n")
	out.WriteString("# Printed by print_packets_test.go from screen/internal/devicetest/nzxt.go; docs/code/rust/family-nzxt.md says how\n")
	out.WriteString("# device|what|name|color|bytes, without the zeros that fill it up to 64\n")
	line := func(d Device, what, name, color string, p Packet) {
		fmt.Fprintf(&out, "%04x:%04x|%s|%s|%s|%x\n", d.Vendor, d.Product, what, name, color, p.Bytes)
	}
	for _, d := range nzxtDevices() {
		for _, r := range d.Reads {
			line(d, "read", r.Name, "", r.Ask)
		}
		for _, z := range d.Zones {
			for _, s := range z.Shows {
				for _, p := range s.Packets {
					line(d, "color", z.Name, s.Color, p)
				}
			}
			for _, s := range z.Second {
				line(d, "second", z.Name, s.Color, s.Packets[2])
			}
		}
	}
	if err := os.WriteFile(name, []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
