// SPDX-License-Identifier: GPL-2.0-or-later

package streamdeck

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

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

type FeatureReader interface {
	GetFeature(buf []byte) error
}

var ErrNotOffered = errors.New("not offered by the device, not sent")

func Line(id byte) string {
	return fmt.Sprintf("feature report %02x", id)
}

func Get(w io.Writer, t FeatureReader, id byte, clock func() time.Time) ([]byte, error) {
	buf := make([]byte, FeatureLen)
	buf[0] = id
	start := clock()
	err := t.GetFeature(buf)
	ms := float64(clock().Sub(start).Microseconds()) / 1000
	if err != nil {
		fmt.Fprintf(w, "%s error %v (%.1f ms)\n", Line(id), err, ms)
		return nil, err
	}
	fmt.Fprintf(w, "%s answer % x (%.1f ms)\n", Line(id), buf, ms)
	return buf, nil
}

func ReadAll(ask func(id byte) ([]byte, error)) (sum []string, sent int, answered bool, answers map[byte][]byte) {
	answers = map[byte][]byte{}
	note := func(format string, a ...any) {
		sum = append(sum, "  "+fmt.Sprintf(format, a...))
	}
	for _, id := range Reads {
		ans, err := ask(id)
		switch {
		case errors.Is(err, ErrNotOffered):
			note("%s: not offered by the device, not sent", ReadName(id))
		case err != nil:
			sent++
			note("%s: no answer", ReadName(id))
		default:
			sent++
			answered = true
			answers[id] = ans
			note("%s", Meaning(id, ans))
		}
	}
	return sum, sent, answered, answers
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
		sec := int32(uint32(b[2]) | uint32(b[3])<<8 | uint32(b[4])<<16 | uint32(b[5])<<24)
		return fmt.Sprintf("%s: %d s", name, sec)
	}
	return fmt.Sprintf("%s: % x", name, b)
}

func Text(b []byte) string {
	if i := slices.Index(b, 0); i >= 0 {
		b = b[:i]
	}
	text := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return '?'
		}
		return r
	}, string(b))
	text = strings.TrimSpace(text)
	if text == "" {
		return "no text in the answer"
	}
	return text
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
