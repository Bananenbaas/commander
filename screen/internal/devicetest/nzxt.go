// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"bytes"
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	nzxtVendor      uint16 = 0x1e71
	nzxtPacket             = 64
	nzxtLEDs               = 20
	nzxtCountAt            = 14
	nzxtIDsAt              = 15
	nzxtAccessories        = 6
	nzxtChannelsMax        = 6
	nzxtDuo                = 0x15
	nzxtKindMost           = 0x2f
	nzxtCountMost          = 8
)

var (
	nzxtSerial = []Span{{From: 2, To: 14}}

	nzxtPrograms = []Program{{Name: "NZXT CAM", Exact: []string{"nzxtcam", "cam", "cam_helper"}}}
)

type nzxtForm struct {
	at7, at10 byte
}

var nzxtOpenRGB = nzxtForm{at7: 0x28, at10: 0x80}

func nzxtDevices() []Device {
	return []Device{
		nzxtDevice(textNZXTColors, 0x2012, 3, nzxtForm{at7: 0x08, at10: 0x80}),
		nzxtDevice(textNZXTFans, 0x201f, 6, nzxtForm{at7: 0x00, at10: 0x64}),
	}
}

func nzxtDevice(name string, product uint16, channels int, second nzxtForm) Device {
	d := Device{
		Name: name, Vendor: nzxtVendor, Product: product,
		Programs: nzxtPrograms,
		Reads:    []Read{nzxtFirmware(), nzxtConnected(channels)},
		Known:    func(a Answers) bool { return len(a[textConnected]) > 0 },
		WayBack:  textNZXTBack,
		Watch:    krakenWatch,
		Never:    nzxtNever(),
		Example:  nzxtExample(product, []byte{0x10, 0x20, 0x22}, []byte{0x11, 0x21}),
	}
	for c := range channels {
		d.Zones = append(d.Zones, Zone{
			Name:      fmt.Sprintf(textChannel, c+1),
			Connector: fmt.Sprintf(textChannel, c+1),
			Shows:     nzxtShows(1<<c, nzxtOpenRGB),
			Second:    nzxtShows(1<<c, second),
			Fit:       func(shows []Show, a Answers) Fitted { return nzxtFit(c, shows, a) },
		})
	}
	return d
}

func nzxtExample(product uint16, out, in []byte) device.HIDCollection {
	c := device.HIDCollection{
		Vendor: nzxtVendor, Product: product, Interface: -1, Number: -1,
		UsagePage: 0xff00, Usage: 1, InputLen: nzxtPacket, OutputLen: nzxtPacket,
	}
	for _, id := range out {
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.OutputReport, ReportID: id, UsagePage: 0xff00, UsageMin: 1, UsageMax: 1, BitSize: 8, Count: nzxtPacket - 1})
	}
	for _, id := range in {
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.InputReport, ReportID: id, UsagePage: 0xff00, UsageMin: 1, UsageMax: 1, BitSize: 8, Count: nzxtPacket - 1})
	}
	return c
}

func outputPacket(b ...byte) Packet { return Packet{Kind: device.OutputReport, Bytes: b} }

func inputPacket(b ...byte) Packet { return Packet{Kind: device.InputReport, Bytes: b} }

func nzxtFirmware() Read {
	example := make([]byte, 20)
	example[0], example[1], example[17] = 0x11, 0x01, 1
	return Read{
		Name:    textFirmware,
		Ask:     outputPacket(0x10, 0x01),
		Answer:  inputPacket(0x11, 0x01),
		Mask:    nzxtSerial,
		Need:    20,
		Known:   answer.Spans(Span{From: 17, To: 20}),
		Facts:   func(a []byte) []string { return []string{fmt.Sprintf(textVersion, a[17], a[18], a[19])} },
		Example: example,
	}
}

func nzxtConnected(channels int) Read {
	end := nzxtIDsAt + channels*nzxtAccessories
	example := make([]byte, nzxtIDsAt+nzxtChannelsMax*nzxtAccessories)
	example[0], example[1], example[nzxtCountAt] = 0x21, 0x03, byte(channels)
	for c := range channels {
		example[nzxtIDsAt+c*nzxtAccessories] = 0x13
	}
	return Read{
		Name:   textConnected,
		Ask:    outputPacket(0x20, 0x03),
		Answer: inputPacket(0x21, 0x03),
		Mask:   nzxtSerial,
		Need:   end,
		Known:  answer.Spans(Span{From: nzxtCountAt, To: nzxtIDsAt}, Span{From: nzxtIDsAt, To: end}),
		Check: func(a []byte) error {
			if n := int(a[nzxtCountAt]); n < channels || n > nzxtCountMost {
				return fmt.Errorf("it names %d channels and not %d", n, channels)
			}
			if slices.ContainsFunc(a[nzxtIDsAt:end], func(id byte) bool { return id > nzxtKindMost }) {
				return errors.New("it names something the test doesn't know")
			}
			return nil
		},
		Facts: func(a []byte) []string {
			parts := make([]string, channels)
			for c := range parts {
				ids := textNoAccessory
				if found := nzxtOn(a, c); len(found) > 0 {
					ids = fmt.Sprintf("% x", found)
					if bytes.IndexByte(found, nzxtDuo) >= 0 {
						ids += textAccessoryDuo
					}
				}
				parts[c] = fmt.Sprintf(textConnectedPart, c+1, ids)
			}
			return []string{fmt.Sprintf(textConnectedTo, strings.Join(parts, "; "))}
		},
		Example: example,
	}
}

func nzxtOn(a []byte, channel int) []byte {
	from := nzxtIDsAt + channel*nzxtAccessories
	return bytes.ReplaceAll(a[from:from+nzxtAccessories], []byte{0}, nil)
}

func nzxtFit(channel int, shows []Show, a Answers) Fitted {
	if list, ok := a[textConnected]; ok && len(nzxtOn(list, channel)) == 0 {
		return Fitted{Skip: textNothingThere}
	}
	return Fitted{Shows: shows}
}

func nzxtShows(mask byte, form nzxtForm) []Show {
	show := func(color string, r, g, b byte) Show {
		leds := bytes.Repeat([]byte{g, r, b}, nzxtLEDs)
		return Show{Color: color, Packets: []Packet{
			outputPacket(append([]byte{0x22, 0x10, mask, 0}, leds...)...),
			outputPacket(append([]byte{0x22, 0x11, mask, 0}, leds...)...),
			outputPacket(0x22, 0xa0, mask, 0, 1, 0, 0, form.at7, 0, 0, form.at10, 0, 0x32, 0, 0, 1),
		}}
	}
	return []Show{show(Red, 0xff, 0, 0), show(Green, 0, 0xff, 0), show(Blue, 0, 0, 0xff), show(Off, 0, 0, 0)}
}

func nzxtNever() []Forbidden {
	var out []Forbidden
	never := func(why string, prefix ...byte) {
		out = append(out, Forbidden{Kind: device.OutputReport, Prefix: prefix, Why: why})
	}
	never("sets the speed of fans", 0x62)
	never("starts the fan reports", 0x60)
	never("starts a cooler's reports", 0x70)
	never("sets the speed of a pump", 0x72)
	never("starts an effect", 0x28)
	never("starts an effect", 0x2a)
	never("sets the colors of newer devices", 0x26)
	for _, id := range []byte{0x30, 0x32, 0x36, 0x38} {
		never("changes a cooler's screen", id)
	}
	for c := range 0x100 {
		switch c {
		case 0x10, 0x11, 0xa0:
			for mask := range 0x100 {
				if bits.OnesCount8(byte(mask)) != 1 {
					never("reaches more than one channel, or none", 0x22, byte(c), byte(mask))
				}
			}
		default:
			never("isn't a color", 0x22, byte(c))
		}
	}
	return out
}
