// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// A device that Windows names only with a generic word gets the name of
// knownNames (seen: the KB7 listed as "HID Device").
func TestKnownNameForGenericDevice(t *testing.T) {
	devs := Group([]device.HIDCollection{
		{Vendor: 0x10f5, Product: 0x5038, Name: "HID Device", Interface: 0, Number: -1},
		{Vendor: 0x10f5, Product: 0x5038, Name: "HID-apparaat", Interface: 1, Number: -1},
	})
	if got, want := names(devs), []string{"Turtle Beach KB7 (10f5:5038)"}; !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
}

func TestKnownNameRules(t *testing.T) {
	devs := Group([]device.HIDCollection{
		// A localized generic name counts as generic.
		{Vendor: 0x0fd9, Product: 0x006c, Name: "HID-apparaat"},
		// A name from Windows wins over the table.
		{Vendor: 0x3282, Product: 0x0009, Name: "DisplayPad"},
		// An unknown device keeps its generic name.
		{Vendor: 0x1234, Product: 0x9999, Name: "HID Device"},
		// No name at all counts as generic.
		{Vendor: 0x1e71, Product: 0x201f},
		// A Razer product the table of OpenRazer knows.
		{Vendor: razerVendor, Product: 0x0015, Name: "HID-compatible mouse"},
	})
	want := []string{
		"DisplayPad (3282:0009)",
		"Elgato Stream Deck XL (0fd9:006c)",
		"HID Device (1234:9999)",
		"NZXT RGB & Fan Controller (1e71:201f)",
		"Razer NAGA (1532:0015)",
	}
	if got := names(devs); !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
}

// Every name of the table is a real name, not a generic word.
func TestKnownNamesAreNotGeneric(t *testing.T) {
	for id, n := range knownNames {
		if generic(n) {
			t.Errorf("%04x:%04x: %q is generic", id.vendor, id.product, n)
		}
	}
}
