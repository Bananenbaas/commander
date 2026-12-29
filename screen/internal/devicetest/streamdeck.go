// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
)

const (
	deckOutput  byte = 0x02
	deckPicture byte = 0x07
	deckLogo    byte = 0x02
	deckBright  byte = 0x08

	deckDimmed   = 1
	deckBrighter = 2
	deckLogoBack = 5
)

func streamDeckDevices() []Device {
	one, thirtyTwo, err := streamdeck.KeyPictures()
	if err != nil {
		return nil
	}
	set := func(report []byte) Packet { return Packet{Kind: device.FeatureReport, Bytes: report} }
	dim, full := set(streamdeck.BrightnessReport(streamdeck.BrightnessLow)), set(streamdeck.BrightnessReport(streamdeck.BrightnessFull))
	logo := set(streamdeck.LogoReport())
	upright := deckAsk(textDeckUpright, textDeckUpright+"\n"+textYesNoOther, textDeckTurned)
	d := Device{
		Name: textDeck, Vendor: streamdeck.Vendor, Product: streamdeck.ProductXL,
		Match: func(c device.HIDCollection) bool {
			_, _, ok := streamdeck.Collection([]device.HIDCollection{c})
			return ok && c.OutputLen == streamdeck.OutputLen && c.InputLen >= streamdeck.KeyReportLen
		},
		Programs: []Program{{Name: textDeckSoftware, Exact: deckPrograms()}},
		Ready:    deckReady,
		Does:     textDeckDoes,
		Intro:    textDeckIntro,
		Zones: []Zone{
			deckStep(textDeckListens, nil),
			deckStep(textDeckDim, []Packet{dim}, deckAsk(textDeckDarker, textDeckDarker+"\n"+textYesNoOther, "")),
			deckStep(textDeckFull, []Packet{full}, deckAsk(textDeckBright, textDeckBright+"\n"+textYesNoOther, "")),
			deckUpload(textDeckOne, streamdeck.KeyTopLeft, one, deckWhich(), upright),
			deckUpload(textDeckLast, streamdeck.KeyBottomRight, thirtyTwo, deckWhich(), upright),
			deckStep(textDeckReset, []Packet{logo}, deckAsk(textDeckLogoBack, textDeckLogoBack+"\n"+textYesNoOther, "")),
		},
		Back: func(shown []bool) []Packet {
			var out []Packet
			if shown[deckDimmed] && !shown[deckBrighter] {
				out = append(out, full)
			}
			if !shown[deckLogoBack] {
				out = append(out, logo)
			}
			return out
		},
		PutBack: textDeckLogo,
		WayBack: textDeckBack,
		Never:   deckNever(),
		Example: deckExample(),
	}
	d.Zones[0].Guide.Listen = deckListen(textDeckPress, textDeckBefore)
	d.Zones[3].Guide.Listen = deckListen(textDeckAgain, textDeckListenAgain)
	for _, id := range streamdeck.Reads {
		d.Reads = append(d.Reads, Read{
			Name:    streamdeck.ReadName(id),
			Answer:  Packet{Kind: device.FeatureReport, Bytes: []byte{id}},
			Offered: true,
			Facts:   func(a []byte) []string { return []string{streamdeck.Meaning(id, a)} },
			Example: deckAnswerOf(id),
		})
	}
	return []Device{d}
}

func deckPrograms() []string {
	var out []string
	for _, name := range procs.StreamDeck {
		out = append(out, strings.ToLower(strings.TrimSuffix(name, ".exe")))
	}
	return out
}

func deckReady(a Answers) error {
	if len(a) == 0 {
		return errors.New("it answered none of the reads")
	}
	info, ok := a[streamdeck.ReadName(streamdeck.UnitInfo)]
	if !ok {
		return nil
	}
	rows, columns, width, height := streamdeck.Layout(info)
	if rows != streamdeck.KeyRows || columns != streamdeck.KeyColumns || width != streamdeck.KeySize || height != streamdeck.KeySize {
		return fmt.Errorf("it has %d rows, %d columns and keys of %d x %d pixels", rows, columns, width, height)
	}
	return nil
}

func deckStep(name string, packets []Packet, asks ...Question) Zone {
	return Zone{Name: name, Shows: []Show{{Packets: packets}}, Guide: &Guide{Asks: asks}}
}

func deckUpload(name string, key byte, picture []byte, asks ...Question) Zone {
	var packets []Packet
	for _, r := range streamdeck.KeyImageReports(key, picture) {
		packets = append(packets, Packet{Kind: device.OutputReport, Bytes: r, Shown: streamdeck.ImageHeaderLen})
	}
	z := deckStep(name, packets, asks...)
	z.Guide.Note = fmt.Sprintf(textDeckPicture, streamdeck.KeySize, streamdeck.KeySize, len(picture), key)
	return z
}

func deckListen(prompt, stage string) *Listen {
	example := make([]byte, streamdeck.KeyReportLen)
	example[0], example[2], example[4] = 0x01, streamdeck.KeyCount, 0x01
	pressed := func(report []byte) []int {
		keys, _ := streamdeck.PressedKeys(report)
		return keys
	}
	return &Listen{
		Answer:  Packet{Kind: device.InputReport, Bytes: []byte{0x01, 0x00}},
		Wait:    20 * time.Second,
		Shown:   streamdeck.KeyReportLen,
		Prompt:  prompt,
		Stage:   stage,
		Nothing: textDeckNoPress,
		Release: textDeckRelease,
		Valid: func(report []byte) bool {
			return len(report) >= streamdeck.KeyReportLen && report[2] == streamdeck.KeyCount && report[3] == 0
		},
		Extra: func(report []byte) bool { return !zero(report[streamdeck.KeyReportLen:]) },
		Heard: func(report []byte) bool { return len(pressed(report)) > 0 },
		Result: func(report []byte) Told {
			keys := pressed(report)
			places := make([]string, len(keys))
			for i, k := range keys {
				places[i] = fmt.Sprintf(textDeckKeyAt, k+1, k/streamdeck.KeyColumns+1, k%streamdeck.KeyColumns+1)
			}
			first := fmt.Sprintf(textDeckKey, keys[0]+1)
			return Told{Screen: fmt.Sprintf(textDeckSeen, first), Report: fmt.Sprintf(textDeckSeenAt, strings.Join(places, ", ")), Result: first}
		},
		Example: example,
	}
}

func deckAsk(question, prompt, name string) Question {
	return Question{
		Text: question, Prompt: prompt, Name: name, Dry: "y",
		Read: func(typed string) Answer {
			switch typed = strings.ToLower(typed); typed {
			case "y", "n":
				return Answer{Result: typed}
			case "o":
				return Answer{Result: textSomethingElse, Words: true}
			}
			return Answer{}
		},
	}
}

func deckWhich() Question {
	return Question{
		Text: textDeckWhich, Prompt: textDeckWhich + " " + textDeckWhichHow, Dry: "1 1",
		Read: func(typed string) Answer {
			if strings.EqualFold(typed, textDeckNone) {
				return Answer{Result: textDeckNone, Last: true}
			}
			row, column, ok := streamdeck.ParseKey(typed)
			if !ok {
				return Answer{}
			}
			return Answer{Result: fmt.Sprintf(textDeckPlace, row, column)}
		},
	}
}

func deckNever() []Forbidden {
	var out []Forbidden
	never := func(kind device.ReportKind, why string, prefix ...byte) {
		out = append(out, Forbidden{Kind: kind, Prefix: prefix, Why: why})
	}
	never(device.FeatureReport, "is the serial number", streamdeck.Serial)
	never(device.FeatureReport, "is a setting the device keeps", streamdeck.Setter, 0x0d)
	never(device.FeatureReport, "fills the whole screen", streamdeck.Setter, 0x05)
	never(device.FeatureReport, "fills a key", streamdeck.Setter, 0x06)
	never(device.FeatureReport, "shows a background", streamdeck.Setter, 0x13)
	never(device.OutputReport, "is a picture for the whole screen", deckOutput, 0x08)
	never(device.OutputReport, "is a background", deckOutput, 0x0d)
	for v := range 0x100 {
		b := byte(v)
		if b != deckLogo && b != deckBright {
			never(device.FeatureReport, "isn't a command of this test", streamdeck.Setter, b)
		}
		if !slices.Contains([]byte{streamdeck.BrightnessLow, streamdeck.BrightnessFull}, b) {
			never(device.FeatureReport, "is another brightness", streamdeck.Setter, deckBright, b)
		}
		if b != deckPicture {
			never(device.OutputReport, "isn't a key picture", deckOutput, b)
		}
		if b != streamdeck.KeyTopLeft && b != streamdeck.KeyBottomRight {
			never(device.OutputReport, "goes to another key", deckOutput, deckPicture, b)
		}
	}
	return out
}

func deckAnswerOf(id byte) []byte {
	b := make([]byte, streamdeck.FeatureLen)
	b[0] = id
	switch id {
	case streamdeck.Firmware, streamdeck.FirmwareLD, streamdeck.FirmwareAP1:
		copy(b[6:], "1.00.000")
	case streamdeck.UnitInfo:
		b[1], b[2], b[3], b[5] = streamdeck.KeyRows, streamdeck.KeyColumns, streamdeck.KeySize, streamdeck.KeySize
	}
	return b
}

func deckExample() device.HIDCollection {
	c := device.HIDCollection{
		Vendor: streamdeck.Vendor, Product: streamdeck.ProductXL, Interface: -1, Number: -1, UsagePage: 0x0c, Usage: 0x01,
		InputLen: 512, OutputLen: streamdeck.OutputLen, FeatureLen: streamdeck.FeatureLen,
		Caps: []device.HIDCap{
			{Kind: device.OutputReport, ReportID: deckOutput, UsagePage: 0xff00, UsageMin: 1, UsageMax: 1, BitSize: 8, Count: streamdeck.OutputLen - 1},
			{Kind: device.InputReport, ReportID: 0x01, Button: true, UsagePage: 0x09, UsageMin: 1, UsageMax: streamdeck.KeyCount},
		},
	}
	for _, id := range slices.Concat([]byte{streamdeck.Setter}, streamdeck.Reads) {
		c.Caps = append(c.Caps, device.HIDCap{Kind: device.FeatureReport, ReportID: id, UsagePage: 0xff00, UsageMin: 1, UsageMax: 1, BitSize: 8, Count: streamdeck.FeatureLen - 1})
	}
	return c
}
