// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

type Device struct {
	Vendor, Product uint16
	Name            string
	Collections     []device.HIDCollection
}

func Group(cs []device.HIDCollection) []Device {
	type key struct{ v, p uint16 }
	at := map[key]int{}
	var out []Device
	for _, c := range cs {
		k := key{c.Vendor, c.Product}
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, Device{Vendor: c.Vendor, Product: c.Product, Name: c.Name})
		}
		if generic(out[i].Name) && !generic(c.Name) {
			out[i].Name = c.Name
		}
		out[i].Collections = append(out[i].Collections, c)
	}
	for i, d := range out {
		if d.Vendor == logitechVendor && strings.EqualFold(strings.TrimSpace(d.Name), receiverName) {
			out[i].Name = ReceiverName
		}
		if SaysNothing(d.Name) {
			if n := knownName(d.Vendor, d.Product); n != "" {
				out[i].Name = n
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Device) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.Vendor, b.Vendor),
			cmp.Compare(a.Product, b.Product),
		)
	})
	return out
}

func generic(name string) bool {
	return name == "" || strings.HasPrefix(strings.ToUpper(name), "HID")
}
