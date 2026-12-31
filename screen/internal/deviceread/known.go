// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	ReceiverName  = "Logitech receiver"
	receiverName  = "usb receiver"
	corsairVendor = 0x1b1c
)

type knownID struct{ vendor, product uint16 }

var knownNames = map[knownID]string{
	{0x10f5, 0x5038}: "Turtle Beach KB7",
	{0x3282, 0x0009}: "Mountain DisplayPad",
	{0x046d, 0xc539}: ReceiverName,
	{0x046d, 0xc090}: "Logitech G703",
	{0x0fd9, 0x006c}: "Elgato Stream Deck XL", // Source: docs.elgato.com/streamdeck/hid
	{0x1e71, 0x300c}: "NZXT Kraken Elite",
	{0x1e71, 0x3012}: "NZXT Kraken Elite V2",
	{0x1e71, 0x2012}: "NZXT RGB Controller",
	{0x1e71, 0x201f}: "NZXT RGB & Fan Controller",
	{0x0cf2, 0xa100}: "Lian Li UNI FAN SL controller",
	{0x1b1c, 0x1c1f}: "Corsair HX1500i",
	{0x048d, 0x5711}: "Gigabyte RGB Fusion controller",
	{0x048d, 0x5702}: "Gigabyte motherboard lighting",
	{0x048d, 0x8297}: "Gigabyte motherboard lighting",
	{0x2516, 0x0051}: "AMD Wraith Prism cooler light",
	{0x045e, 0x02ff}: "Xbox controller",
	{0x26ce, 0x01a2}: "ASRock LED controller", // Source: the vendor id, OpenRGB (GPL-2.0-or-later)
}

var saysNothing = []string{"controller", "led controller", "usb input device", "usb device", "usb keyboard", "usb mouse", "gaming keyboard", "gaming mouse"}

func SaysNothing(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return generic(name) || name == receiverName || slices.Contains(saysNothing, name) || strings.HasPrefix(name, "ite device") || strings.HasPrefix(name, "cyrm0")
}

var boardMakers = []uint16{0x0b05, 0x26ce, 0x1462, 0x0db0, 0x0414}

const lampPage = 0x59

func NoGamingDevice(cs []device.HIDCollection) bool {
	if len(cs) == 0 {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(Group(cs)[0].Name))
	all := func(page uint16) bool {
		return !slices.ContainsFunc(cs, func(c device.HIDCollection) bool { return c.UsagePage != page })
	}
	switch vendor := cs[0].Vendor; {
	case vendor == logitechVendor:
		return strings.HasPrefix(name, "logitech_lgvir") || all(lampPage)
	case vendor == corsairVendor:
		return strings.HasPrefix(name, "corsair virtual")
	}
	return slices.Contains(boardMakers, cs[0].Vendor) && name == "usb audio"
}

func knownName(vendor, product uint16) string {
	if n, ok := knownNames[knownID{vendor, product}]; ok {
		return n
	}
	if vendor == razerVendor {
		if p, ok := razerProducts[product]; ok {
			return "Razer " + strings.ReplaceAll(p.Name, "_", " ")
		}
	}
	return ""
}
