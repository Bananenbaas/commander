// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	lianLiReport   byte = 0xe0
	lianLiChannels      = 4
	lianLiLEDs          = 64
	lianLiStatic   byte = 0x01
	lianLiSlowest  byte = 0x02
	lianLiWait          = 5 * time.Millisecond
	lianLiVersion       = "v1.8"
)

var (
	lianLiPrograms = []Program{{Name: "L-Connect", Prefixes: []string{"l-connect", "lconnect"}, Hint: textLConnect}}

	lianLiWatch = &Watch{
		Programs: lianLiPrograms,
		Again:    textLConnectAgain,
		IfUsed:   textLConnectIfUsed,
		NotYet:   textLConnectNotYet,
		Later:    textLConnectLater,
	}
)

func lianLiDevices() []Device {
	d := Device{
		Name: textUNIFAN, Vendor: 0x0cf2, Product: 0xa100,
		Match: func(c device.HIDCollection) bool {
			return c.Interface == 1 && c.UsagePage == 0xff72 && c.Usage == 0xa1
		},
		Named: func(name string) bool {
			return strings.TrimSpace(name[strings.LastIndexByte(name, '-')+1:]) == lianLiVersion
		},
		OtherName: textOtherHub,
		Programs:  lianLiPrograms,
		WayBack:   textLianLiBack,
		Watch:     lianLiWatch,
		Never:     lianLiNever(),
		Example: device.HIDCollection{
			Vendor: 0x0cf2, Product: 0xa100, Name: "LianLi-UNI FAN-SL-" + lianLiVersion, Interface: 1, Number: -1, UsagePage: 0xff72, Usage: 0xa1, OutputLen: 353,
			Caps: []device.HIDCap{{Kind: device.OutputReport, ReportID: lianLiReport, UsagePage: 0xff72, UsageMin: 0xa1, UsageMax: 0xa1, BitSize: 8, Count: 352}},
		},
	}
	for c := range byte(lianLiChannels) {
		show := func(color string, r, g, b byte) Show {
			leds := bytes.Repeat([]byte{r, b, g}, lianLiLEDs)
			return Show{Color: color, Packets: []Packet{
				lianLiPacket(append([]byte{0x30 + c}, leds...)...),
				lianLiPacket(0x10+c, lianLiStatic, lianLiSlowest, 0, 0),
			}}
		}
		d.Zones = append(d.Zones, Zone{
			Name:      fmt.Sprintf(textChannel, c+1),
			Connector: fmt.Sprintf(textChannel, c+1),
			Shows:     []Show{show(Red, 0xff, 0, 0), show(Green, 0, 0xff, 0), show(Blue, 0, 0, 0xff), show(Off, 0, 0, 0)},
		})
	}
	return []Device{d}
}

func lianLiPacket(b ...byte) Packet {
	return Packet{Kind: device.OutputReport, Bytes: append([]byte{lianLiReport}, b...), Wait: lianLiWait}
}

func lianLiNever() []Forbidden {
	var out []Forbidden
	never := func(why string, prefix ...byte) {
		out = append(out, Forbidden{Kind: device.OutputReport, Prefix: append([]byte{lianLiReport}, prefix...), Why: why})
	}
	for c := byte(0x20); c <= 0x23; c++ {
		never("sets the speed of fans", c)
	}
	never("changes a setting", 0x10, 0x30)
	never("lets the motherboard set the speed of fans", 0x10, 0x31)
	never("sets the number of fans", 0x10, 0x32)
	never("joins the channels", 0x10, 0x33)
	never("splits the channels", 0x10, 0x34)
	never("lets the motherboard set the speed of fans", 0x10, 0x42)
	never("lets the motherboard set the speed of fans", 0x10, 0x62)
	for c := range byte(lianLiChannels) {
		for mode := range 0x100 {
			if byte(mode) != lianLiStatic {
				never("isn't one still color", 0x10+c, byte(mode))
			}
		}
	}
	return out
}
