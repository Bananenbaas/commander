// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"maps"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

func Examples() []Device {
	var out []Device
	for _, r := range readers() {
		out = append(out, r.examples()...)
	}
	return out
}

func exampleOf(c device.HIDCollection, name string) Device {
	c.Name = name
	return Device{Vendor: c.Vendor, Product: c.Product, Name: name, Collections: []device.HIDCollection{c}}
}

func exampleCaps(kind device.ReportKind, ids ...byte) []device.HIDCap {
	var out []device.HIDCap
	for _, id := range ids {
		out = append(out, device.HIDCap{Kind: kind, ReportID: id})
	}
	return out
}

func logitechExamples() []Device {
	return []Device{exampleOf(device.HIDCollection{Vendor: hidpp.ReceiverVendor, Product: hidpp.ReceiverProduct, Interface: 2, Number: 1}, ReceiverName)}
}

func razerExamples() []Device {
	seen := map[razerRead]bool{}
	var out []Device
	for _, id := range slices.Sorted(maps.Keys(razerProducts)) {
		p := razerProducts[id]
		if !slices.ContainsFunc(p.Reads, func(r razerRead) bool { return !seen[r] }) {
			continue
		}
		for _, r := range p.Reads {
			seen[r] = true
		}
		out = append(out, exampleOf(device.HIDCollection{Vendor: razerVendor, Product: id, Interface: p.Interface, Number: -1, FeatureLen: razerBufLen}, knownName(razerVendor, id)))
	}
	return out
}

func streamDeckExamples() []Device {
	var out []Device
	for _, id := range slices.Sorted(maps.Keys(streamDeckProducts)) {
		c := device.HIDCollection{Vendor: elgatoVendor, Product: id, Interface: -1, Number: -1, FeatureLen: streamDeckLen}
		c.Caps = exampleCaps(device.FeatureReport, streamDeckAllowlist...)
		out = append(out, exampleOf(c, streamDeckProducts[id]))
	}
	return out
}

func krakenExamples() []Device {
	var out []Device
	for _, id := range slices.Sorted(maps.Keys(krakenProducts)) {
		c := device.HIDCollection{Vendor: nzxtVendor, Product: id, Interface: 1, Number: -1, InputLen: krakenLen, OutputLen: krakenLen}
		for _, cmd := range krakenAllowlist {
			c.Caps = append(c.Caps, exampleCaps(device.OutputReport, cmd[0])...)
			c.Caps = append(c.Caps, exampleCaps(device.InputReport, cmd.answer()[0])...)
		}
		out = append(out, exampleOf(c, krakenProducts[id]))
	}
	return out
}
