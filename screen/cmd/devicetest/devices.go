// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// testDevice is one device of the list: the HID collections with the same
// vendor id, product id and product name. Two devices of the same kind
// count as one.
type testDevice struct {
	Vendor, Product uint16
	Name            string
	Collections     []device.HIDCollection
}

// ids is "046d:c090".
func (d testDevice) ids() string {
	return fmt.Sprintf("%04x:%04x", d.Vendor, d.Product)
}

// title is how the texts name the device: its product name, or its ids
// when Windows has no name for it.
func (d testDevice) title() string {
	if d.Name == "" {
		return d.ids()
	}
	return d.Name
}

// label is the device in the list: "G703 LIGHTSPEED (046d:c090)".
func (d testDevice) label() string {
	if d.Name == "" {
		return d.ids()
	}
	return fmt.Sprintf("%s (%s)", d.Name, d.ids())
}

// groupDevices groups the collections by device (vendor and product id),
// sorted by name and then by ids. Windows may name each collection of one
// device differently, with its own generic words ("HID-muis", "HID-compatible
// mouse"); the device takes the first name that is not such a word, else the
// name of knownName, else the first name.
func groupDevices(cs []device.HIDCollection) []testDevice {
	type key struct{ v, p uint16 }
	at := map[key]int{}
	var out []testDevice
	for _, c := range cs {
		k := key{c.Vendor, c.Product}
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, testDevice{Vendor: c.Vendor, Product: c.Product, Name: c.Name})
		}
		if generic(out[i].Name) && !generic(c.Name) {
			out[i].Name = c.Name
		}
		out[i].Collections = append(out[i].Collections, c)
	}
	for i, d := range out {
		if generic(d.Name) {
			if n := knownName(d.Vendor, d.Product); n != "" {
				out[i].Name = n
			}
		}
	}
	slices.SortStableFunc(out, func(a, b testDevice) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.Vendor, b.Vendor),
			cmp.Compare(a.Product, b.Product),
		)
	})
	return out
}

// generic reports whether a collection's name is one of Windows' own words
// for a HID collection rather than the product's name: empty, or starting
// with "HID" in any language Windows uses for it.
func generic(name string) bool {
	return name == "" || strings.HasPrefix(strings.ToUpper(name), "HID")
}

// listLines numbers the devices from 1: "3. G703 LIGHTSPEED (046d:c090)".
func listLines(ds []testDevice) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = fmt.Sprintf("%d. %s", i+1, d.label())
	}
	return out
}
