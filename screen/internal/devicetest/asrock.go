// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	asrockLen          = 65
	asrockZoneMax      = 8
	asrockZoneAt       = 4
	asrockListAt       = 5
	asrockEndAt        = 10
	asrockEnd     byte = 0xff
	asrockNoZone  byte = 0x1e
	asrockStatic  byte = 0x01
	asrockRainbow byte = 0x0e
)

func asrockDevices() []Device {
	d := Device{
		Name: textASRock, Vendor: 0x26ce, Product: 0x01a2,
		Programs: asrockPrograms,
		Reads:    []Read{asrockCounts(), asrockOrder(), asrockExist()},
		Headers:  true,
		WayBack:  textASRockBack,
		AskBack:  &AskBack{Ask: textOldBack, Brief: textAfterTest, IfNot: textASRockNotBack},
		Never:    asrockNever(),
		Example: device.HIDCollection{
			Vendor: 0x26ce, Product: 0x01a2, Interface: -1, Number: -1, UsagePage: 0xff00, Usage: 1, InputLen: asrockLen, OutputLen: asrockLen,
			Caps: []device.HIDCap{
				{Kind: device.OutputReport, UsagePage: 0xff00, UsageMin: 1, UsageMax: 1, BitSize: 8, Count: asrockLen - 1},
				{Kind: device.InputReport, UsagePage: 0xff00, UsageMin: 1, UsageMax: 1, BitSize: 8, Count: asrockLen - 1},
			},
		},
	}
	for z, name := range []string{
		fmt.Sprintf(textRGBHeader, 1), fmt.Sprintf(textRGBHeader, 2), fmt.Sprintf(textARGBHeader, 1), fmt.Sprintf(textARGBHeader, 2),
		textChipset, textIOCover, textPCB, textAudio,
	} {
		now := asrockNow(byte(z), name)
		d.Reads = append(d.Reads, now)
		d.Zones = append(d.Zones, Zone{
			Name: name,
			Shows: []Show{
				asrockShow(Red, byte(z), 0, 0xff, 0),
				asrockShow(Green, byte(z), 0xff, 0, 0),
				asrockShow(Blue, byte(z), 0, 0, 0xff),
				asrockShow(Off, byte(z), 0, 0, 0),
			},
			Fit:       func(shows []Show, a Answers) Fitted { return asrockFit(z, shows, a) },
			Before:    now.Name,
			Connector: asrockConnector(name),
			BuiltIn:   name == textAudio,
		})
	}
	return []Device{d}
}

func asrockConnector(name string) string {
	switch name {
	case textChipset, textIOCover, textPCB:
		return ""
	case textAudio:
		return fmt.Sprintf(textARGBHeader, 3)
	}
	return name
}

func asrockRead(name string, known int, example []byte, ask ...byte) Read {
	about := ask[len(ask)-1]
	a := make([]byte, asrockListAt+asrockZoneMax)
	a[asrockZoneAt] = about
	copy(a[asrockListAt:], example)
	fields := []Span{{From: 0, To: 1}, {From: asrockZoneAt, To: asrockListAt}}
	for at := range known {
		fields = append(fields, Span{From: asrockListAt + at, To: asrockListAt + at + 1})
	}
	return Read{
		Name: name, Ask: outputPacket(append([]byte{0}, ask...)...), Answer: inputPacket(0), Example: a,
		Is:    func(b []byte) bool { return len(b) > asrockZoneAt && b[asrockZoneAt] == about },
		Need:  asrockListAt + known,
		Known: answer.Spans(fields...),
	}
}

func asrockCounts() Read {
	r := asrockRead(textLEDsPerPart, asrockZoneMax, []byte{1, 1, 80, 80, 1, 10, 1, 80}, 0x14, 0, 0x02)
	r.Facts = func(a []byte) []string {
		counts := make([]string, asrockZoneMax)
		for z := range counts {
			counts[z] = fmt.Sprint(a[asrockListAt+z])
		}
		return []string{fmt.Sprintf(textLEDsPer, strings.Join(counts, ", "))}
	}
	return r
}

func asrockOrder() Read {
	r := asrockRead(textPartOrder, 1, nil, 0x14, 0, 0x03)
	r.Facts = func(a []byte) []string { return []string{fmt.Sprintf(textRedFirst, asrockBits(a))} }
	return r
}

func asrockExist() Read {
	r := asrockRead(textPartsThere, 1, []byte{0xff}, 0x14, 0, 0x01)
	r.Facts = func(a []byte) []string { return []string{fmt.Sprintf(textPartsAre, asrockBits(a))} }
	return r
}

func asrockHas(a []byte, zone int) bool { return a[asrockListAt]>>zone&1 == 1 }

func asrockBits(a []byte) string {
	var set []string
	for z := range asrockZoneMax {
		if asrockHas(a, z) {
			set = append(set, fmt.Sprint(z+1))
		}
	}
	if set == nil {
		return textNoAccessory
	}
	return strings.Join(set, ", ")
}

func asrockNow(zone byte, name string) Read {
	r := asrockRead(fmt.Sprintf(textPartSetting, name), 5, []byte{0x02, 0x11, 0x22, 0x33, 0xe0}, 0x11, 0, zone)
	r.Facts = func(a []byte) []string {
		return []string{fmt.Sprintf(textPartIs, a[5], a[6], a[7], a[8], a[9])}
	}
	known := r.Known
	r.Known = func(a []byte) []Span {
		if a[asrockEndAt] == asrockEnd {
			return append(known(a), Span{From: asrockEndAt, To: asrockEndAt + 1})
		}
		return known(a)
	}
	r.Back = func(a []byte) (Packet, bool) {
		if a[asrockZoneAt] != zone || a[5] > asrockRainbow {
			return Packet{}, false
		}
		return asrockWrite(slices.Concat(a[asrockZoneAt:asrockEndAt], []byte{asrockEnd})...), true
	}
	return r
}

func asrockWrite(b ...byte) Packet {
	p := outputPacket(append([]byte{0, 0x10, 0}, b...)...)
	p.Reply = &Read{Answer: inputPacket(0), Known: answer.Spans(Span{From: 0, To: 1})}
	return p
}

func asrockShow(color string, zone, first, second, third byte) Show {
	return Show{Color: color, Packets: []Packet{asrockWrite(zone, asrockStatic, first, second, third, 0, asrockEnd)}}
}

func asrockFit(zone int, shows []Show, a Answers) Fitted {
	if counts, ok := a[textLEDsPerPart]; ok && counts[asrockListAt+zone] == asrockNoZone {
		return Fitted{Skip: textNoPart}
	}
	if exist, ok := a[textPartsThere]; ok && !asrockHas(exist, zone) {
		return Fitted{Skip: textNoPart}
	}
	order, ok := a[textPartOrder]
	if !ok {
		return Fitted{Shows: shows, Note: textOrderUnknown}
	}
	if !asrockHas(order, zone) {
		return Fitted{Shows: shows}
	}
	swapped := slices.Clone(shows)
	swapped[0].Packets, swapped[1].Packets = shows[1].Packets, shows[0].Packets
	return Fitted{Shows: swapped}
}

func asrockNever() []Forbidden {
	var out []Forbidden
	never := func(why string, at int, prefix ...byte) {
		out = append(out, Forbidden{Kind: device.OutputReport, At: at, Prefix: prefix, Why: why})
	}
	never("saves the lighting", 0, 0, 0x12)
	never("changes the number of LEDs or the color order", 0, 0, 0x15)
	never("starts the controller", 0, 0, 0xa4)
	never("reaches every part", 0, 0, 0x10, 0, 0xff)
	never("reaches every part", 16, 1)
	for mode := int(asrockRainbow) + 1; mode < 0x100; mode++ {
		never("isn't a color or an effect of the controller", asrockZoneAt, byte(mode))
	}
	return out
}
