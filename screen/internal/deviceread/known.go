// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import "strings"

const ReceiverName = "Logitech receiver"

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
	{0x26ce, 0x01a2}: "ASRock LED controller", // Source: the vendor id, OpenRGB (GPL-2.0-or-later)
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
