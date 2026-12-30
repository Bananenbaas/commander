// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"slices"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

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
		{Vendor: 0x0fd9, Product: 0x006c, Name: "HID-apparaat"},
		{Vendor: 0x3282, Product: 0x0009, Name: "DisplayPad"},
		{Vendor: 0x1234, Product: 0x9999, Name: "HID Device"},
		{Vendor: 0x1e71, Product: 0x201f},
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

func TestANameThatSaysNothingIsReplaced(t *testing.T) {
	devs := Group([]device.HIDCollection{
		{Vendor: 0x048d, Product: 0x8297, Name: "ITE Device(8595)"},
		{Vendor: 0x048d, Product: 0x5702, Name: "ITE Device"},
		{Vendor: 0x2516, Product: 0x0051, Name: "CYRM02p0303h00E0r0100"},
		{Vendor: 0x045e, Product: 0x02ff, Name: "Controller"},
		{Vendor: 0x1234, Product: 0x0001, Name: "Controller"},
		{Vendor: 0x1b1c, Product: 0x1c1f, Name: "Power supply of the maker"},
	})
	want := []string{
		"AMD Wraith Prism cooler light (2516:0051)",
		"Controller (1234:0001)",
		"Gigabyte motherboard lighting (048d:5702)",
		"Gigabyte motherboard lighting (048d:8297)",
		"Power supply of the maker (1b1c:1c1f)",
		"Xbox controller (045e:02ff)",
	}
	if got := names(devs); !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
	for name, vague := range map[string]bool{
		"": true, "HID-compliant vendor-defined device": true, "USB Input Device": true, " controller ": true, "USB Receiver": true, "ITE Device(8595)": true,
		"G3": false, "Xbox controller": false, "Logitech receiver": false, "SteelSeries Apex 5": false,
	} {
		if SaysNothing(name) != vague {
			t.Errorf("%q: %v", name, !vague)
		}
	}
}

func TestWhatIsNoGamingDevice(t *testing.T) {
	const lamps, keys = 0x59, 0x01
	for _, c := range []struct {
		vendor, product uint16
		name            string
		pages           []uint16
		want            bool
	}{
		{0x046d, 0xc232, "Logitech_LGVirHid01", []uint16{keys}, true},
		{0x046d, 0x407f, "USB Receiver", []uint16{lamps}, true},
		{0x046d, 0xc547, "USB Receiver", []uint16{keys, 0xff00}, false},
		{0x046d, 0xc33f, "G815", []uint16{keys, lamps}, false},
		{0x1b1c, 0x1bf0, "Corsair virtual input device", []uint16{keys}, true},
		{0x1b1c, 0x1ba4, "CORSAIR K55 RGB PRO Gaming Keyboard", []uint16{keys}, false},
		{0x26ce, 0x0a08, "USB Audio", []uint16{0xffc0}, true},
		{0x0b05, 0x1b9b, "USB Audio", []uint16{0xffc0}, true},
		{0x1234, 0x0001, "USB Audio", []uint16{0xffc0}, false},
		{0x0b05, 0x1234, "USB Audio Headset", []uint16{0xffc0}, false},
		{0x0b05, 0x19af, "AURA LED Controller", []uint16{0xff72}, false},
		{0x1234, 0x0002, "A lamp", []uint16{lamps}, false},
	} {
		var cs []device.HIDCollection
		for _, p := range c.pages {
			cs = append(cs, device.HIDCollection{Vendor: c.vendor, Product: c.product, Name: c.name, UsagePage: p})
		}
		if got := NoGamingDevice(cs); got != c.want {
			t.Errorf("%s (%04x:%04x): %v", c.name, c.vendor, c.product, got)
		}
	}
}

func TestKnownNamesAreNotGeneric(t *testing.T) {
	for id, n := range knownNames {
		if generic(n) {
			t.Errorf("%04x:%04x: %q is generic", id.vendor, id.product, n)
		}
	}
}
