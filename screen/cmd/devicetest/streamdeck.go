// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

// The Stream Deck part of the device test. What is read here is the
// protocol as Elgato's HID documentation describes it
// (docs.elgato.com/streamdeck/hid, the General Reference and the Stream
// Deck XL page; vendor documentation, used for its facts only). The
// libraries python-elgato-streamdeck, node-elgato-stream-deck (MIT) and
// muesli/streamdeck (MIT) read the main firmware version the same way.
//
// A read is a get feature report (HidD_GetFeature) of 32 bytes: the buffer
// holds the report id at byte 0 and zeros, and the answer comes back in it.
// A get feature report carries no command, so it cannot select an action.
// Everything that changes the device is report id 03 as a set feature
// report, or output report 02 (images): neither is ever sent, and the
// session has no way to send one.

// elgatoVendor is Elgato's USB vendor id.
const elgatoVendor = 0x0fd9

// streamDeckProducts are the Stream Decks that are read: the XL.
var streamDeckProducts = map[uint16]string{
	0x006c: "Stream Deck XL",
}

// streamDeckLen is a feature report: 32 bytes, report id included.
const streamDeckLen = 32

// The feature reports the documentation names.
const (
	streamDeckSetter    byte = 0x03 // every command that changes something: never used
	streamDeckFirmLD    byte = 0x04
	streamDeckFirmware  byte = 0x05 // AP2, the main firmware
	streamDeckSerial    byte = 0x06 // the unit serial number: never read
	streamDeckFirmAP1   byte = 0x07
	streamDeckUnitInfo  byte = 0x08
	streamDeckSleepTime byte = 0x0a
)

// streamDeckAllowlist is every feature report the test may get from a
// Stream Deck, in the order they are read (docs/design/device-test.md,
// Stream Deck and Kraken reads). check refuses anything else before it is
// sent, and a test pins the list.
var streamDeckAllowlist = []byte{
	streamDeckFirmware,
	streamDeckFirmLD,
	streamDeckFirmAP1,
	streamDeckUnitInfo,
	streamDeckSleepTime,
}

// featureReader gets feature reports of a collection and nothing else; on
// Windows a *device.Feature. buf[0] is the report id.
type featureReader interface {
	GetFeature(buf []byte) error
}

// errNotOffered is a read of the list whose report id Windows does not
// list for the collection: it was not sent.
var errNotOffered = errors.New("not offered by the device, not sent")

// streamDeckSession reads one Stream Deck through the allowlist and the
// feature report ids Windows lists for its collection, and writes one line
// per read to w.
type streamDeckSession struct {
	t       featureReader
	offered []byte // the feature report ids Windows lists for the collection
	w       io.Writer
	clock   func() time.Time
	sum     []string
}

// check reports whether a feature report may be read: errRefused for the
// serial number and the setter id, by name, and for anything outside the
// allowlist; errNotOffered for one the collection does not list.
func (s *streamDeckSession) check(id byte) error {
	switch {
	case id == streamDeckSerial:
		return errRefused
	case id == streamDeckSetter:
		return errRefused
	case !slices.Contains(streamDeckAllowlist, id):
		return errRefused
	case !slices.Contains(s.offered, id):
		return errNotOffered
	}
	return nil
}

// ask gets one feature report after check and writes its line. A read that
// is refused or not offered is written as such and never reaches the
// device.
func (s *streamDeckSession) ask(id byte) ([]byte, error) {
	line := fmt.Sprintf("feature report %02x", id)
	if err := s.check(id); err != nil {
		fmt.Fprintf(s.w, "%s %v\n", line, err)
		return nil, err
	}
	buf := make([]byte, streamDeckLen)
	buf[0] = id
	start := s.clock()
	err := s.t.GetFeature(buf)
	ms := float64(s.clock().Sub(start).Microseconds()) / 1000
	if err != nil {
		fmt.Fprintf(s.w, "%s error %v (%.1f ms)\n", line, err, ms)
		return nil, err
	}
	fmt.Fprintf(s.w, "%s answer % x (%.1f ms)\n", line, buf, ms)
	return buf, nil
}

func (s *streamDeckSession) note(format string, a ...any) {
	s.sum = append(s.sum, "  "+fmt.Sprintf(format, a...))
}

// readStreamDeck gets the reads of the allowlist in order and returns the
// summary lines, how many reads were sent, and whether the device answered
// one of them.
func readStreamDeck(raw io.Writer, t featureReader, offered []byte, clock func() time.Time) (sum []string, sent int, answered bool) {
	s := &streamDeckSession{t: t, offered: offered, w: raw, clock: clock}
	for _, id := range streamDeckAllowlist {
		ans, err := s.ask(id)
		switch {
		case errors.Is(err, errNotOffered):
			s.note("%s: not offered by the device, not sent", streamDeckReadName(id))
		case err != nil:
			sent++
			s.note("%s: no answer", streamDeckReadName(id))
		default:
			sent++
			answered = true
			s.note("%s", streamDeckMeaning(id, ans))
		}
	}
	// The serial number goes through ask as well, so the refusal by name is
	// what keeps it from the device, and the report shows it.
	s.ask(streamDeckSerial)
	s.note("serial number: not read")
	return s.sum, sent, answered
}

// streamDeckPart writes the Stream Deck section of a device's part of the
// report and returns its summary lines, its notes, and the text to show
// when reads were sent and none was answered.
func streamDeckPart(b *strings.Builder, dev testDevice, sys system) (sum, notes []string, noAnswer string) {
	b.WriteString("\nStream Deck requests (the protocol as Elgato's HID documentation describes it), with the raw answer and the time each took\n")
	c, offered, ok := streamDeckCollection(dev)
	if !ok {
		fmt.Fprintf(b, "no collection with a %d-byte feature report that lists one of the reads: nothing sent\n", streamDeckLen)
		return []string{"  serial number: not read"}, nil, ""
	}
	t, err := sys.openFeature(c)
	if err != nil {
		fmt.Fprintf(b, "the collection could not be opened: %v\n", err)
		return []string{"  serial number: not read"}, []string{"the Stream Deck could not be opened"}, textNoAnswerPlain
	}
	// Only the get half of the collection is handed on: the session cannot
	// set a feature report.
	sum, sent, answered := readStreamDeck(b, featureReader(t), offered, sys.clock)
	t.Close()
	if sent > 0 && !answered {
		return sum, []string{"the Stream Deck did not answer"}, textNoAnswerPlain
	}
	return sum, nil, ""
}

// streamDeckReadName names a read for the summary.
func streamDeckReadName(id byte) string {
	switch id {
	case streamDeckFirmware:
		return "firmware (05)"
	case streamDeckFirmLD:
		return "firmware LD (04)"
	case streamDeckFirmAP1:
		return "firmware AP1 (07)"
	case streamDeckUnitInfo:
		return "layout (08)"
	case streamDeckSleepTime:
		return "sleep after (0a)"
	}
	return fmt.Sprintf("feature report %02x", id)
}

// streamDeckMeaning is the summary line of an answer, read as Elgato's
// General Reference lays it out. Numbers of more than one byte are little
// endian.
func streamDeckMeaning(id byte, b []byte) string {
	name := streamDeckReadName(id)
	u16 := func(o int) int { return int(b[o]) | int(b[o+1])<<8 }
	switch id {
	case streamDeckFirmware, streamDeckFirmLD, streamDeckFirmAP1:
		// 1: data length, 2 to 5: checksum, 6 to 13: the version, 8 ASCII
		// bytes.
		return fmt.Sprintf("%s: %s", name, streamDeckText(b[6:14]))
	case streamDeckUnitInfo:
		// 1: key rows, 2: key columns, 3 and 4: key width, 5 and 6: key
		// height.
		return fmt.Sprintf("%s: %d rows, %d columns, keys %d x %d pixels", name, b[1], b[2], u16(3), u16(5))
	case streamDeckSleepTime:
		// 2 to 5: the idle seconds, a signed 32-bit number.
		sec := int32(uint32(b[2]) | uint32(b[3])<<8 | uint32(b[4])<<16 | uint32(b[5])<<24)
		return fmt.Sprintf("%s: %d s", name, sec)
	}
	return fmt.Sprintf("%s: % x", name, b)
}

// streamDeckText is a version text: the bytes up to the first zero, with
// anything that is not a printable ASCII character shown as "?".
func streamDeckText(b []byte) string {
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

// streamDeckCollection is the collection a Stream Deck's reads go to: the
// first with a feature report of 32 bytes that lists one of the reads. It
// returns the feature report ids Windows lists for it.
func streamDeckCollection(dev testDevice) (c device.HIDCollection, offered []byte, ok bool) {
	for _, c := range dev.Collections {
		if c.FeatureLen != streamDeckLen {
			continue
		}
		ids := reportIDs(c, device.FeatureReport)
		if slices.ContainsFunc(streamDeckAllowlist, func(id byte) bool { return slices.Contains(ids, id) }) {
			return c, ids, true
		}
	}
	return device.HIDCollection{}, nil, false
}

// reportIDs is the report ids Windows lists for a collection's reports of
// one kind, each once.
func reportIDs(c device.HIDCollection, kind device.ReportKind) []byte {
	var ids []byte
	for _, cp := range c.Caps {
		if cp.Kind == kind && !slices.Contains(ids, cp.ReportID) {
			ids = append(ids, cp.ReportID)
		}
	}
	return ids
}
