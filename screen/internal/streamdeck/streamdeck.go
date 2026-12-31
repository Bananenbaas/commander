// SPDX-License-Identifier: GPL-2.0-or-later

package streamdeck

import (
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/answer"
	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	Vendor    uint16 = 0x0fd9
	ProductXL uint16 = 0x006c
)

const FeatureLen = 32

// Source: docs.elgato.com/streamdeck/hid/general (Elgato's documentation, facts only)
const (
	Setter      byte = 0x03
	FirmwareLD  byte = 0x04
	Firmware    byte = 0x05
	Serial      byte = 0x06
	FirmwareAP1 byte = 0x07
	UnitInfo    byte = 0x08
	SleepTime   byte = 0x0a
)

var Reads = []byte{
	Firmware,
	FirmwareLD,
	FirmwareAP1,
	UnitInfo,
	SleepTime,
}

var ErrNotOffered = errors.New("not offered by the device, not sent")

func Line(id byte) string {
	return fmt.Sprintf("feature report %02x", id)
}

const (
	versionAt, versionEnd = 6, 14
	layoutEnd             = 7
	sleepEnd              = 6

	keysMost  = 32
	pixelMost = 2000
	sleepMost = 7 * 24 * 60 * 60
)

var versionForm = regexp.MustCompile(`^\d{1,3}(?:\.\d{1,5}){1,3}$`)

func Rule(id byte) answer.Rule {
	switch id {
	case Firmware, FirmwareLD, FirmwareAP1:
		return answer.Rule{
			Need: versionEnd,
			Check: func(b []byte) error {
				if !versionForm.MatchString(Text(b[versionAt:versionEnd])) {
					return errors.New("it has no version number")
				}
				return nil
			},
			Known: answer.Spans(answer.Span{From: 0, To: 2}),
			Texts: []answer.Text{{Span: answer.Span{From: versionAt, To: versionEnd}, Form: versionForm}},
		}
	case UnitInfo:
		return answer.Rule{
			Need: layoutEnd,
			Check: func(b []byte) error {
				rows, columns, width, height := Layout(b)
				if rows > keysMost || columns > keysMost || width > pixelMost || height > pixelMost {
					return errors.New("it has no layout of keys")
				}
				return nil
			},
			Known: answer.Spans(answer.Span{From: 0, To: layoutEnd}),
		}
	case SleepTime:
		return answer.Rule{
			Need: sleepEnd,
			Check: func(b []byte) error {
				if s := sleepSeconds(b); s < -1 || s > sleepMost {
					return errors.New("it has no sleep time")
				}
				return nil
			},
			Known: answer.Spans(answer.Span{From: 0, To: sleepEnd}),
		}
	}
	return answer.Rule{Need: 1}
}

func sleepSeconds(b []byte) int32 {
	return int32(uint32(b[2]) | uint32(b[3])<<8 | uint32(b[4])<<16 | uint32(b[5])<<24)
}

func ReadAll(ask func(id byte) ([]byte, error)) (sum []string, sent int, answered bool) {
	note := func(format string, a ...any) {
		sum = append(sum, "  "+fmt.Sprintf(format, a...))
	}
	for _, id := range Reads {
		ans, err := ask(id)
		var refused *answer.Refused
		switch {
		case errors.Is(err, ErrNotOffered):
			note("%s: not offered by the device, not sent", ReadName(id))
		case errors.As(err, &refused):
			sent++
			answered = true
			note("%s: %s", ReadName(id), refused.Line())
		case err != nil:
			sent++
			note("%s: no answer", ReadName(id))
		default:
			sent++
			answered = true
			note("%s", Meaning(id, ans))
		}
	}
	return sum, sent, answered
}

func ReadName(id byte) string {
	switch id {
	case Firmware:
		return "firmware (05)"
	case FirmwareLD:
		return "firmware LD (04)"
	case FirmwareAP1:
		return "firmware AP1 (07)"
	case UnitInfo:
		return "layout (08)"
	case SleepTime:
		return "sleep after (0a)"
	}
	return Line(id)
}

func Layout(b []byte) (rows, columns, width, height int) {
	u16 := func(o int) int { return int(b[o]) | int(b[o+1])<<8 }
	return int(b[1]), int(b[2]), u16(3), u16(5)
}

func Meaning(id byte, b []byte) string {
	name := ReadName(id)
	switch id {
	case Firmware, FirmwareLD, FirmwareAP1:
		return fmt.Sprintf("%s: %s", name, Text(b[6:14]))
	case UnitInfo:
		rows, columns, width, height := Layout(b)
		return fmt.Sprintf("%s: %d rows, %d columns, keys %d x %d pixels", name, rows, columns, width, height)
	case SleepTime:
		return fmt.Sprintf("%s: %d s", name, sleepSeconds(b))
	}
	return name
}

func Text(b []byte) string {
	if i := slices.Index(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func Collection(cs []device.HIDCollection) (c device.HIDCollection, offered []byte, ok bool) {
	for _, c := range cs {
		if c.FeatureLen != FeatureLen {
			continue
		}
		ids := c.ReportIDs(device.FeatureReport)
		if slices.ContainsFunc(Reads, func(id byte) bool { return slices.Contains(ids, id) }) {
			return c, ids, true
		}
	}
	return device.HIDCollection{}, nil, false
}
