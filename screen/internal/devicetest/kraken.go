// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	krakenDegreesAt = 15
	krakenTenthsAt  = 16
	krakenSpeedAt   = 17
	krakenDutyAt    = 19

	krakenCeiling = 590
	krakenRise    = 50
	krakenWait    = time.Second
)

var krakenWatch = &Watch{
	Programs: nzxtPrograms,
	Devices: []Device{
		krakenDevice(textKrakenElite, 0x300c, nzxtPacket),
		krakenDevice(textKrakenEliteV2, 0x3012, 512),
	},
	Unread: func(c device.HIDCollection) bool {
		return c.Vendor == nzxtVendor && slices.Contains(krakensNotRead, c.Product)
	},
	Judge:  krakenJudge,
	Silent: textKrakenSilent,
	Alarm:  textKrakenAlarm,
	Again:  textKrakenAgain,
	Urgent: textKrakenUrgent,
	IfUsed: textCAMIfUsed,
	NotYet: textCAMNotYet,
	Later:  textCAMLater,
}

var krakensNotRead = []uint16{0x170e, 0x1715, 0x2007, 0x2014, 0x3008, 0x300e, 0x3014}

func krakenDevice(name string, product uint16, length int) Device {
	d := Device{
		Name: name, Vendor: nzxtVendor, Product: product,
		Reads:   []Read{krakenPump()},
		WayBack: textKrakenAgain,
		Example: nzxtExample(product, []byte{0x74, 0x10, 0x30}, []byte{0x75, 0x11, 0x31}),
	}
	d.Example.Name, d.Example.InputLen, d.Example.OutputLen = name, length, length
	for id := range 0x100 {
		if id != 0x74 {
			d.Never = append(d.Never, Forbidden{Kind: device.OutputReport, Prefix: []byte{byte(id)}, Why: "isn't the pump read"})
		}
	}
	return d
}

func krakenPump() Read {
	example := make([]byte, 26)
	copy(example, []byte{0x75, 0x01})
	copy(example[krakenDegreesAt:], []byte{24, 3, 0x69, 0x03, 20})
	return Read{
		Name:    textPump,
		Ask:     outputPacket(0x74, 0x01),
		Answer:  inputPacket(0x75, 0x01),
		Timeout: krakenWait,
		Mask:    nzxtSerial,
		Need:    26,
		Known:   answer.Spans(Span{From: krakenDegreesAt, To: krakenDutyAt + 1}, Span{From: 23, To: 26}),
		Check: func(a []byte) error {
			if a[krakenDegreesAt] == 0xff && a[krakenTenthsAt] == 0xff {
				return errNoReading
			}
			return nil
		},
		Facts: func(a []byte) []string {
			return []string{fmt.Sprintf(textPumpIs, krakenRPM(a), a[krakenDutyAt], float64(krakenLiquid(a))/10)}
		},
		Example: example,
	}
}

func krakenRPM(a []byte) int { return int(a[krakenSpeedAt]) | int(a[krakenSpeedAt+1])<<8 }

func krakenLiquid(a []byte) int { return int(a[krakenDegreesAt])*10 + int(a[krakenTenthsAt]) }

func krakenJudge(first, now []byte) error {
	liquid, before := krakenLiquid(now), krakenLiquid(first)
	switch {
	case krakenRPM(now) == 0:
		return fmt.Errorf("the pump is at 0 rpm")
	case liquid >= krakenCeiling:
		return fmt.Errorf("the liquid is at %.1f degrees Celsius", float64(liquid)/10)
	case liquid-before >= krakenRise:
		return fmt.Errorf("the liquid went from %.1f to %.1f degrees Celsius", float64(before)/10, float64(liquid)/10)
	}
	return nil
}
