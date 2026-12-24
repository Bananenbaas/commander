// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import "strings"

const ReceiverName = "Logitech receiver"

// knownID is a device's vendor and product id.
type knownID struct{ vendor, product uint16 }

// knownNames names the devices whose ids we know, for when Windows has only
// a generic word for every collection of the device ("HID Device",
// "HID-apparaat"). A name from Windows always wins. Each line says where
// the id comes from.
var knownNames = map[knownID]string{
	{0x10f5, 0x5038}: "Turtle Beach KB7",               // measured on our own device
	{0x3282, 0x0009}: "Mountain DisplayPad",            // measured on our own device
	{0x046d, 0xc539}: ReceiverName,                     // measured on our own device
	{0x046d, 0xc090}: "Logitech G703",                  // measured on our own device, on its cable
	{0x0fd9, 0x006c}: "Elgato Stream Deck XL",          // device test issue #24 and Elgato's public HID docs
	{0x1e71, 0x300c}: "NZXT Kraken Elite",              // device test issues
	{0x1e71, 0x3012}: "NZXT Kraken Elite V2",           // device test issues
	{0x1e71, 0x2012}: "NZXT RGB Controller",            // device test issues
	{0x1e71, 0x201f}: "NZXT RGB & Fan Controller",      // device test issues
	{0x0cf2, 0xa100}: "Lian Li UNI FAN SL controller",  // device test issues
	{0x1b1c, 0x1c1f}: "Corsair HX1500i",                // device test issues
	{0x048d, 0x5711}: "Gigabyte RGB Fusion controller", // device test issues
	{0x26ce, 0x01a2}: "ASRock LED controller",          // device test issues; 26ce is ASRock per OpenRGB
}

// knownName is the name of a device that Windows names only with a generic
// word: from knownNames, else for a Razer product from razerProducts
// ("Razer BLACKWIDOW V3 PRO", OpenRazer's name with spaces), else "".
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
