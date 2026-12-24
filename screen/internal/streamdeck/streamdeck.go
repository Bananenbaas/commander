// SPDX-License-Identifier: GPL-2.0-or-later

// Package streamdeck holds what the test programs share about an Elgato
// Stream Deck XL: the feature reports that only read, their layout, the
// collection they go to, and the write test's commands and pictures. The
// device test (cmd/devicetest), the write test (cmd/writetest) and the
// lighting test (internal/lighttest) each keep their own list of what they
// may send and their own check in front of every request; nothing here
// decides that.
//
// The protocol is as Elgato's HID documentation describes it
// (docs.elgato.com/streamdeck/hid, the General Reference and the Stream
// Deck XL page; vendor documentation, used for its facts only). The
// libraries python-elgato-streamdeck, node-elgato-stream-deck (MIT) and
// muesli/streamdeck (MIT) read the main firmware version the same way.
//
// A read is a get feature report (HidD_GetFeature) of 32 bytes: the buffer
// holds the report id at byte 0 and zeros, and the answer comes back in it.
// A get feature report carries no command, so it cannot select an action.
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

// Vendor is Elgato's USB vendor id, and ProductXL the Stream Deck XL.
const (
	Vendor    uint16 = 0x0fd9
	ProductXL uint16 = 0x006c
)

// FeatureLen is a feature report: 32 bytes, report id included.
const FeatureLen = 32

// The feature reports the documentation names.
const (
	Setter      byte = 0x03 // every command that changes something
	FirmwareLD  byte = 0x04
	Firmware    byte = 0x05 // AP2, the main firmware
	Serial      byte = 0x06 // the unit serial number: never read
	FirmwareAP1 byte = 0x07
	UnitInfo    byte = 0x08
	SleepTime   byte = 0x0a
)

// Reads is every feature report the test programs get from a Stream Deck,
// in the order they are read (docs/design/device-test.md, Stream Deck and
// Kraken reads).
var Reads = []byte{
	Firmware,
	FirmwareLD,
	FirmwareAP1,
	UnitInfo,
	SleepTime,
}

// FeatureReader gets feature reports of a collection and nothing else; on
// Windows a *device.Feature. buf[0] is the report id.
type FeatureReader interface {
	GetFeature(buf []byte) error
}

// ErrNotOffered is a read whose report id Windows does not list for the
// collection: it was not sent.
var ErrNotOffered = errors.New("not offered by the device, not sent")

// Line is how a read starts its line in a report: "feature report 05".
func Line(id byte) string {
	return fmt.Sprintf("feature report %02x", id)
}

// Get gets one feature report and writes its line to w: the raw answer or
// the error, and the time it took. The caller has checked that the report
// may be read.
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

// ReadAll asks for the reads of Reads in order, through the caller's ask
// (its check, then Get), and returns the summary lines, how many reads
// were sent, whether the device answered one of them, and the answers by
// report id.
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

// ReadName names a read for the summary.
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

// Layout reads the answer to UnitInfo as Elgato's General Reference lays
// it out: 1: key rows, 2: key columns, 3 and 4: key width, 5 and 6: key
// height, little endian.
func Layout(b []byte) (rows, columns, width, height int) {
	u16 := func(o int) int { return int(b[o]) | int(b[o+1])<<8 }
	return int(b[1]), int(b[2]), u16(3), u16(5)
}

// Meaning is the summary line of an answer, read as Elgato's General
// Reference lays it out. Numbers of more than one byte are little endian.
func Meaning(id byte, b []byte) string {
	name := ReadName(id)
	switch id {
	case Firmware, FirmwareLD, FirmwareAP1:
		// 1: data length, 2 to 5: checksum, 6 to 13: the version, 8 ASCII
		// bytes.
		return fmt.Sprintf("%s: %s", name, Text(b[6:14]))
	case UnitInfo:
		rows, columns, width, height := Layout(b)
		return fmt.Sprintf("%s: %d rows, %d columns, keys %d x %d pixels", name, rows, columns, width, height)
	case SleepTime:
		// 2 to 5: the idle seconds, a signed 32-bit number.
		sec := int32(uint32(b[2]) | uint32(b[3])<<8 | uint32(b[4])<<16 | uint32(b[5])<<24)
		return fmt.Sprintf("%s: %d s", name, sec)
	}
	return fmt.Sprintf("%s: % x", name, b)
}

// Text is a version text: the bytes up to the first zero, with anything
// that is not a printable ASCII character shown as "?".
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

// Collection is the collection a Stream Deck's reads go to: the first with
// a feature report of 32 bytes that lists one of the reads. It returns the
// feature report ids Windows lists for it.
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
