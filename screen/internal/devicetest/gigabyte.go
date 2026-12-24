// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
)

const (
	x570Board            = "X570 AORUS MASTER"
	gigabyteX570  uint16 = gigabyte.Product
	gigabyte5711  uint16 = 0x5711
	it5711Zones          = 11
	x570Bright    byte   = 0x5a
	it5711Bright  byte   = 0xff
	gigabyteStart        = 50 * time.Millisecond
)

var (
	gigabyteFusion = Program{Name: "RGB Fusion", Prefixes: []string{"rgbfusion", "selled"}}
	gigabyteCenter = Program{Name: "Gigabyte Control Center", Exact: []string{"gcc", "gigabytecontrolcenter"}}
)

func gigabyteDevices(board string) []Device {
	devs := []Device{it5711()}
	if strings.TrimSpace(board) == x570Board {
		devs = append([]Device{x570()}, devs...)
	}
	return devs
}

func x570() Device {
	d := gigabyteDevice(textX570, gigabyteX570)
	d.WayBack = textX570Back
	fusion := Program{Name: gigabyteFusion.Name, Exact: []string{"rgbfusion"}, Hint: textFusion}
	d.Programs = []Program{fusion, gigabyteFusion, gigabyteCenter, {Name: "Commander", Exact: []string{"commander"}, Prefixes: []string{"commander-windows"}}}
	info := gigabyteInfo()
	info.Needed, info.Check = true, gigabyte.CheckInfo
	info.Facts = func(a []byte) []string { return gigabyteFacts(a, 2) }
	info.Example = gigabyteExample("IT8297BX-GBX570", 0)
	d.Reads = []Read{info}
	d.Zones = []Zone{
		gigabyteZone("D_LED1/D_LED2", 5, x570Bright),
		gigabyteZone("I/O Cover", 6, x570Bright),
		gigabyteZone("PCI-E Accent", 3, x570Bright),
		gigabyteZone("LED_C1/LED_C2", 4, x570Bright),
	}
	return d
}

func it5711() Device {
	d := gigabyteDevice(textGigabyte, gigabyte5711)
	info := gigabyteInfo()
	info.Check = func(a []byte) error {
		_, err := gigabyte.ReadDetails(a)
		return err
	}
	info.Facts = func(a []byte) []string { return gigabyteFacts(a, 6) }
	info.Example = gigabyteExample("IT5711", 0x02)
	orders := Read{
		Name:   textMoreOrders,
		Ask:    gigabytePacket(0x61),
		Answer: gigabytePacket(),
		Mask:   info.Mask,
		Check: func(a []byte) error {
			_, err := gigabyte.ReadMoreOrders(a)
			return err
		},
		Facts: func(a []byte) []string {
			o, _ := gigabyte.ReadMoreOrders(a)
			return []string{fmt.Sprintf(textMoreStrips, strings.Join(o[:], ", "))}
		},
		Example: make([]byte, gigabyte.PacketLen),
	}
	d.Reads = []Read{info, orders}
	all := func(color string, red byte) Show {
		return gigabyteShow(color, 0x20, 0xff, 0x07, it5711Bright, gigabyte.Color{R: red})
	}
	d.Zones = []Zone{{Name: textEveryZone, NoQuestion: true, Shows: []Show{all(Red, 0xff), all(Off, 0)}}}
	for n := range it5711Zones {
		z := gigabyteZone(fmt.Sprintf(textZoneNumber, n+1), n, it5711Bright)
		z.Where = true
		d.Zones = append(d.Zones, z)
	}
	return d
}

func gigabyteDevice(name string, product uint16) Device {
	return Device{
		Name: name, Vendor: gigabyte.Vendor, Product: product,
		Match: func(c device.HIDCollection) bool {
			return c.UsagePage == gigabyte.UsagePage && c.Usage == gigabyte.Usage
		},
		Programs: []Program{gigabyteFusion, gigabyteCenter},
		Start:    []Packet{{Kind: device.FeatureReport, Bytes: []byte{gigabyte.ReportID, 0x32}, Wait: gigabyteStart}},
		WayBack:  textGigabyteBack,
		Never:    gigabyteNever(),
		Example: device.HIDCollection{
			Vendor: gigabyte.Vendor, Product: product, Interface: -1, Number: -1,
			UsagePage: gigabyte.UsagePage, Usage: gigabyte.Usage, FeatureLen: gigabyte.PacketLen,
			Caps: []device.HIDCap{{Kind: device.FeatureReport, ReportID: gigabyte.ReportID, Button: true}},
		},
	}
}

func gigabytePacket(b ...byte) Packet {
	return Packet{Kind: device.FeatureReport, Bytes: append([]byte{gigabyte.ReportID}, b...)}
}

func gigabyteInfo() Read {
	return Read{
		Name:   textInformation,
		Ask:    gigabytePacket(0x60),
		Answer: gigabytePacket(),
		Mask:   []Span{{From: 56, To: 60}},
	}
}

func gigabyteExample(name string, support byte) []byte {
	a := make([]byte, gigabyte.PacketLen)
	a[1], a[3], a[4], a[11] = 1, 1, 1, support
	copy(a[12:], name)
	copy(a[44:], []byte{2, 0, 1, 0, 2, 0, 1, 0, 2, 0, 1, 0})
	return a
}

func gigabyteFacts(a []byte, strips int) []string {
	d, err := gigabyte.ReadDetails(a)
	if err != nil {
		return nil
	}
	counts := make([]string, strips)
	for i := range counts {
		counts[i] = textUnknownCount
		if n := d.StripLEDs[i]; n > 0 {
			counts[i] = fmt.Sprint(n)
		}
	}
	offered := textNo
	if d.DynamicLighting {
		offered = textYes
	}
	return []string{
		fmt.Sprintf(textController, d.Name, d.Version),
		fmt.Sprintf(textStrips, strings.Join(counts, ", ")),
		fmt.Sprintf(textOrders, strings.Join(d.StripOrder[:], ", "), d.BoardOrder),
		fmt.Sprintf(textSupport, offered),
	}
}

func gigabyteZone(name string, n int, bright byte) Zone {
	command, low, high := byte(0x20+n), byte(1<<n), byte(0)
	if n >= 8 {
		command, low, high = byte(0x90+n-8), 0, 1<<(n-8)
	}
	show := func(color string, c gigabyte.Color) Show {
		return gigabyteShow(color, command, low, high, bright, c)
	}
	return Zone{Name: name, Shows: []Show{
		show(Red, gigabyte.Color{R: 0xff}),
		show(Green, gigabyte.Color{G: 0xff}),
		show(Blue, gigabyte.Color{B: 0xff}),
		show(Off, gigabyte.Color{}),
	}}
}

func gigabyteShow(color string, command, low, high, bright byte, c gigabyte.Color) Show {
	return Show{Color: color, Packets: []Packet{
		gigabytePacket(command, low, high, 0, 0, 0, 0, 0, 0, 0, 1, bright, 0, c.B, c.G, c.R),
		gigabytePacket(0x28, low, high),
	}}
}

func gigabyteNever() []Forbidden {
	var out []Forbidden
	never := func(why string, prefix ...byte) {
		out = append(out, Forbidden{Kind: device.FeatureReport, Prefix: append([]byte{gigabyte.ReportID}, prefix...), Why: why})
	}
	never("saves the lighting", 0x5e)
	never("keeps the lighting after power off", 0x47)
	never("changes the stored color order", 0x33)
	never("changes the number of LEDs", 0x34)
	never("switches Windows' lighting", 0x48)
	never("music mode", 0x31)
	for c := byte(0x38); c <= 0x3f; c++ {
		never("searches the strips", c)
	}
	for c := byte(0x20); c <= 0x27; c++ {
		never("resets a zone", c, 0, 0)
	}
	for c := byte(0x90); c <= 0x92; c++ {
		never("resets a zone", c, 0, 0)
	}
	never("applies no zone", 0x28, 0, 0)
	return out
}
