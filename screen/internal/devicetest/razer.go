// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	razerVendor uint16 = 0x1532
	razerLen           = 91
	razerLEDs          = 11
	razerWait          = 10 * time.Millisecond

	razerStatusAt   = 1
	razerClassAt    = 7
	razerArgsAt     = 9
	razerChecksumAt = 89

	razerBusy byte = 0x01
	razerDone byte = 0x02

	keyboardRows      = 8
	keyboardKeyRows   = 6
	keyboardStripRow  = 6
	keyboardColumns   = 23
	keyboardStripLEDs = 9
)

var razerRates = map[byte]int{0x01: 8000, 0x02: 4000, 0x04: 2000, 0x08: 1000, 0x10: 500, 0x20: 250, 0x40: 125}

var razerPrograms = []Program{{Name: textSynapse, Exact: []string{"razersynapse", "razersynapse3", "rzsynapse", "razerappengine"}}}

var razerServices = []Program{
	{Name: "Razer Synapse Service", Exact: []string{"razersynapseservice", "razersynapseserviceprocess"}},
	{Name: "Razer Central Service", Exact: []string{"razercentralservice"}},
}

type stripStatus int

const (
	askStrips stripStatus = iota
	noStrips
	hasStrips
)

const blackWidowProduct = 0x0287

var razerStrips = map[uint16]stripStatus{
	0x0099:            hasStrips,
	blackWidowProduct: noStrips,
}

func razerDevices() []Device {
	return []Device{razerBasilisk(), razerBlackWidow()}
}

func razerBasilisk() Device {
	const strip, wheel, logo byte = 0x00, 0x01, 0x04
	d := Device{
		Name: textBasilisk, Vendor: razerVendor, Product: 0x0099,
		Match: func(c device.HIDCollection) bool {
			return c.Interface == 3 && c.UsagePage == 0x0c && c.Usage == 0x01
		},
		Unnumbered: true,
		Programs:   razerPrograms,
		Background: razerServices,
		Reads: []Read{
			razerVersion(0x1f),
			razerMode(0x1f),
			razerRead(textPollingRate, razerReport(0x1f, 0x01, 0x00, 0x85), []byte{1}, nil),
			razerRead(textDPI, razerReport(0x1f, 0x07, 0x04, 0x85), []byte{0, 0x06, 0x40, 0x06, 0x40}, func(a []byte) string {
				return fmt.Sprintf(textDPIIs, int(a[1])<<8|int(a[2]), int(a[3])<<8|int(a[4]))
			}),
			razerRead(textDPISteps, razerReport(0xff, 0x26, 0x04, 0x86, 0x01), []byte{1}, nil),
			razerBrightness(strip),
			razerBrightness(wheel),
			razerBrightness(logo),
		},
		Zones: []Zone{
			razerZonePart(textLogo, 0, 1, logo),
			razerZonePart(textScrollWheel, 1, 1, wheel),
			stripZone(razerZonePart(textLightStrip, 2, 9, strip)),
		},
		WayBack: fmt.Sprintf(textRazerBack, textMouse),
		Never:   razerNever(),
		Example: razerExample(0x0099),
	}
	setStrips(&d, razerStrips[d.Product])
	return d
}

func razerBlackWidow() Device {
	return keyboardParts(razerStrips[blackWidowProduct])
}

func keyboardParts(strips stripStatus) Device {
	const backlight byte = 0x05
	d := Device{
		Name: textBlackWidow, Vendor: razerVendor, Product: blackWidowProduct,
		Match: func(c device.HIDCollection) bool {
			older, newer := c.UsagePage == 0x01 && c.Usage == 0x00, c.UsagePage == 0x0c && c.Usage == 0x01
			return c.Interface == 3 && c.FeatureLen == razerLen && (older || newer)
		},
		Unnumbered: true,
		Programs:   razerPrograms,
		Background: razerServices,
		Reads: []Read{
			razerVersion(0xff),
			razerMode(0xff),
			razerRead(textLayout, razerReport(0xff, 0x02, 0x00, 0x86), []byte{1}, func(a []byte) string {
				return fmt.Sprintf(textLayoutIs, a[0])
			}),
			razerRead(textPollingRate, razerReport(0x1f, 0x01, 0x00, 0xc0), []byte{0, 0x08}, func(a []byte) string {
				if rate, ok := razerRates[a[1]]; ok {
					return fmt.Sprintf(textPollingIs, rate)
				}
				return fmt.Sprintf(textPollingCode, a[1])
			}),
			razerBrightness(backlight),
		},
		Zones: []Zone{
			razerRowsPart(textKeys, 0, keyboardKeyRows-1, 0, keyboardColumns, backlight),
			stripZone(razerRowsPart(textLeftStrip, keyboardStripRow, keyboardStripRow, 0, keyboardStripLEDs, backlight)),
			stripZone(razerRowsPart(textRightStrip, keyboardStripRow, keyboardStripRow, keyboardStripLEDs, keyboardStripLEDs, backlight)),
		},
		WayBack: fmt.Sprintf(textRazerBack, textKeyboard),
		Never:   slices.Concat(razerKeyboardNever(), razerNever()),
		Example: razerExample(blackWidowProduct),
	}
	setStrips(&d, strips)
	return d
}

func stripZone(z Zone) Zone {
	z.Strip = true
	return z
}

func setStrips(d *Device, status stripStatus) {
	if status == noStrips {
		d.Zones = slices.DeleteFunc(d.Zones, func(z Zone) bool { return z.Strip })
	} else if status == askStrips {
		d.AskStrips = true
	}
}

func razerExample(product uint16) device.HIDCollection {
	return device.HIDCollection{
		Vendor: razerVendor, Product: product, Interface: 3, Number: -1, UsagePage: 0x0c, Usage: 0x01, FeatureLen: razerLen,
		Caps: []device.HIDCap{{Kind: device.FeatureReport, UsagePage: 0xff00, UsageMin: 2, UsageMax: 2, BitSize: 8, Count: razerLen - 1}},
	}
}

func razerVersion(transaction byte) Read {
	return razerRead(textFirmware, razerReport(transaction, 0x02, 0x00, 0x81), []byte{1, 0}, func(a []byte) string {
		return fmt.Sprintf(textRazerVersion, a[0], a[1])
	})
}

func razerMode(transaction byte) Read {
	return razerRead(textDeviceMode, razerReport(transaction, 0x02, 0x00, 0x84), []byte{0, 0}, func(a []byte) string {
		return fmt.Sprintf(textDeviceModeIs, a[0], a[1])
	})
}
func razerReport(transaction, size, class, command byte, args ...byte) Packet {
	b := make([]byte, razerLen)
	b[2], b[6], b[razerClassAt], b[razerClassAt+1] = transaction, size, class, command
	copy(b[razerArgsAt:razerChecksumAt], args)
	for _, v := range b[3:razerChecksumAt] {
		b[razerChecksumAt] ^= v
	}
	return Packet{Kind: device.FeatureReport, Bytes: b, Wait: razerWait}
}

func razerAnswer(p Packet) Read {
	example := append([]byte{}, p.Bytes...)
	example[razerStatusAt] = razerDone
	return Read{
		Answer: Packet{Kind: device.FeatureReport, Bytes: []byte{0}},
		Check: func(a []byte) error {
			switch {
			case a[razerClassAt] != p.Bytes[razerClassAt] || a[razerClassAt+1] != p.Bytes[razerClassAt+1]:
				return errors.New("it belongs to another command")
			case a[razerStatusAt] != razerDone && a[razerStatusAt] != razerBusy:
				return fmt.Errorf("the device says: %s", razerStatus(a[razerStatusAt]))
			}
			return nil
		},
		Example: example,
	}
}

func razerStatus(s byte) string {
	switch s {
	case 0x00:
		return "nothing yet"
	case razerBusy:
		return "busy"
	case razerDone:
		return "done"
	case 0x03:
		return "failed"
	case 0x04:
		return "timed out"
	case 0x05:
		return "not supported"
	}
	return fmt.Sprintf("status %02x", s)
}

func razerRead(name string, ask Packet, example []byte, fact func(args []byte) string) Read {
	r := razerAnswer(ask)
	r.Name, r.Ask = name, ask
	copy(r.Example[razerArgsAt:], example)
	if fact != nil {
		r.Facts = func(a []byte) []string { return []string{fact(a[razerArgsAt:])} }
	}
	return r
}

func razerBrightness(led byte) Read {
	return razerRead(fmt.Sprintf(textBrightness, led), razerReport(0x1f, 0x03, 0x0f, 0x84, 0x01, led), []byte{0x01, led, 0xff}, func(a []byte) string {
		return fmt.Sprintf(textBrightnessIs, led, a[2])
	})
}

func razerSet(size, command byte, args ...byte) Packet {
	p := razerReport(0x1f, size, 0x0f, command, args...)
	reply := razerAnswer(p)
	reply.Facts = func(a []byte) []string { return []string{fmt.Sprintf(textRazerSays, razerStatus(a[razerStatusAt]))} }
	p.Reply = &reply
	return p
}

func razerZonePart(name string, first, count int, stored byte) Zone {
	show := func(color string, r, g, b byte) Show {
		args := make([]byte, 5+razerLEDs*3)
		args[4] = razerLEDs - 1
		for led := first; led < first+count; led++ {
			copy(args[5+led*3:], []byte{r, g, b})
		}
		return Show{Color: color, Packets: []Packet{razerSet(byte(len(args)), 0x03, args...), razerSet(0x0c, 0x02, 0, 0, 0x08)}}
	}
	return Zone{
		Name:    name,
		Shows:   []Show{show(Red, 0xff, 0, 0), show(Green, 0, 0xff, 0), show(Blue, 0, 0, 0xff), show(Off, 0, 0, 0)},
		Explain: razerExplain(stored),
	}
}

func razerRowsPart(name string, from, to, first, count int, stored byte) Zone {
	show := func(color string, r, g, b byte) Show {
		s := Show{Color: color}
		for row := range keyboardRows {
			args := make([]byte, 5+keyboardColumns*3)
			args[2], args[4] = byte(row), keyboardColumns-1
			for led := first; led < first+count && row >= from && row <= to; led++ {
				copy(args[5+led*3:], []byte{r, g, b})
			}
			s.Packets = append(s.Packets, razerReport(0x1f, byte(len(args)), 0x0f, 0x03, args...))
		}
		s.Packets = append(s.Packets, razerReport(0x1f, 0x0c, 0x0f, 0x02, 0, 0, 0x08))
		return s
	}
	return Zone{
		Name:    name,
		Shows:   []Show{show(Red, 0xff, 0, 0), show(Green, 0, 0xff, 0), show(Blue, 0, 0, 0xff), show(Off, 0, 0, 0)},
		Explain: razerExplain(stored),
	}
}

func razerExplain(led byte) func(a Answers) string {
	return func(a Answers) string {
		answer, ok := a[fmt.Sprintf(textBrightness, led)]
		if !ok {
			return ""
		}
		return fmt.Sprintf(textBrightnessAt, led, answer[razerArgsAt+2])
	}
}

func razerKeyboardNever() []Forbidden {
	var out []Forbidden
	never := func(why string, command ...byte) {
		out = append(out, Forbidden{Kind: device.FeatureReport, At: razerClassAt, Prefix: command, Why: why})
	}
	never("changes the polling rate", 0x00, 0x40)
	never("changes game mode or the macro light", 0x03, 0x00)
	never("changes the macro light", 0x03, 0x02)
	never("isn't for this keyboard", 0x03, 0x0a)
	never("isn't for this keyboard", 0x03, 0x0b)
	for row := keyboardRows; row < 0x100; row++ {
		never("is a row the keyboard doesn't have", 0x0f, 0x03, 0x00, 0x00, byte(row))
	}
	return out
}
func razerNever() []Forbidden {
	var out []Forbidden
	never := func(why string, command ...byte) {
		out = append(out, Forbidden{Kind: device.FeatureReport, At: razerClassAt, Prefix: command, Why: why})
	}
	never("reads the serial number", 0x00, 0x82)
	never("changes the device mode", 0x00, 0x04)
	never("changes the polling rate", 0x00, 0x05)
	never("changes the DPI", 0x04, 0x05)
	never("changes the DPI steps", 0x04, 0x06)
	never("changes the brightness", 0x0f, 0x04)
	never("saves the effect on the mouse", 0x0f, 0x02, 0x01)
	never("isn't the packet for colors", 0x0f, 0x03, 0x01)
	for effect := range 0x100 {
		if effect != 0x08 {
			never("starts an effect of the mouse", 0x0f, 0x02, 0x00, 0x00, byte(effect))
		}
	}
	for class := range 0x100 {
		for command := range 0x80 {
			if class != 0x0f || command != 0x02 && command != 0x03 {
				never("changes a setting", byte(class), byte(command))
			}
		}
	}
	return out
}
