// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
)

// The Stream Deck part of the device test. What is read here is the
// protocol as Elgato's HID documentation describes it
// (docs.elgato.com/streamdeck/hid, the General Reference and the Stream
// Deck XL page; vendor documentation, used for its facts only). The
// report ids, the layout of the answers and the read itself are in
// internal/streamdeck, which the write test shares; the list of what this
// test may read and the check in front of every read are here.
//
// A read is a get feature report (HidD_GetFeature) of 32 bytes: the buffer
// holds the report id at byte 0 and zeros, and the answer comes back in it.
// A get feature report carries no command, so it cannot select an action.
// Everything that changes the device is report id 03 as a set feature
// report, or output report 02 (images): neither is ever sent, and the
// session has no way to send one.

// elgatoVendor is Elgato's USB vendor id.
const elgatoVendor = streamdeck.Vendor

// streamDeckProducts are the Stream Decks that are read: the XL.
var streamDeckProducts = map[uint16]string{
	streamdeck.ProductXL: "Stream Deck XL",
}

// streamDeckLen is a feature report: 32 bytes, report id included.
const streamDeckLen = streamdeck.FeatureLen

// The feature reports that are refused by name.
const (
	streamDeckSetter byte = streamdeck.Setter // every command that changes something: never used
	streamDeckSerial byte = streamdeck.Serial // the unit serial number: never read
)

// streamDeckAllowlist is every feature report the test may get from a
// Stream Deck, in the order they are read (docs/design/device-test.md,
// Stream Deck and Kraken reads). check refuses anything else before it is
// sent, and a test pins the list.
var streamDeckAllowlist = streamdeck.Reads

// featureReader gets feature reports of a collection and nothing else; on
// Windows a *device.Feature. buf[0] is the report id.
type featureReader = streamdeck.FeatureReader

// errNotOffered is a read of the list whose report id Windows does not
// list for the collection: it was not sent.
var errNotOffered = streamdeck.ErrNotOffered

// streamDeckSession reads one Stream Deck through the allowlist and the
// feature report ids Windows lists for its collection, and writes one line
// per read to w.
type streamDeckSession struct {
	t       featureReader
	offered []byte // the feature report ids Windows lists for the collection
	w       io.Writer
	clock   func() time.Time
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
	if err := s.check(id); err != nil {
		fmt.Fprintf(s.w, "%s %v\n", streamdeck.Line(id), err)
		return nil, err
	}
	return streamdeck.Get(s.w, s.t, id, s.clock)
}

// readStreamDeck gets the reads of the allowlist in order and returns the
// summary lines, how many reads were sent, and whether the device answered
// one of them.
func readStreamDeck(raw io.Writer, t featureReader, offered []byte, clock func() time.Time) (sum []string, sent int, answered bool) {
	s := &streamDeckSession{t: t, offered: offered, w: raw, clock: clock}
	sum, sent, answered, _ = streamdeck.ReadAll(s.ask)
	// The serial number goes through ask as well, so the refusal by name is
	// what keeps it from the device, and the report shows it.
	s.ask(streamDeckSerial)
	sum = append(sum, "  serial number: not read")
	return sum, sent, answered
}

// streamDeckPart writes the Stream Deck section of a device's part of the
// report and returns its summary lines, its notes, and the text to show
// when reads were sent and none was answered.
func streamDeckPart(b *strings.Builder, dev testDevice, sys system) (sum, notes []string, noAnswer string) {
	b.WriteString("\nStream Deck requests (the protocol as Elgato's HID documentation describes it), with the raw answer and the time each took\n")
	c, offered, ok := streamdeck.Collection(dev.Collections)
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

// streamDeckMeaning is the summary line of an answer, read as Elgato's
// General Reference lays it out.
func streamDeckMeaning(id byte, b []byte) string {
	return streamdeck.Meaning(id, b)
}

// reportIDs is the report ids Windows lists for a collection's reports of
// one kind, each once.
func reportIDs(c device.HIDCollection, kind device.ReportKind) []byte {
	return c.ReportIDs(kind)
}
