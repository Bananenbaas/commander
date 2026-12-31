// SPDX-License-Identifier: GPL-2.0-or-later

package deviceread

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
)

const elgatoVendor = streamdeck.Vendor

var streamDeckProducts = map[uint16]string{
	streamdeck.ProductXL: "Stream Deck XL",
}

const streamDeckLen = streamdeck.FeatureLen

const (
	streamDeckSetter byte = streamdeck.Setter
	streamDeckSerial byte = streamdeck.Serial
)

var streamDeckAllowlist = streamdeck.Reads

var errNotOffered = streamdeck.ErrNotOffered

type streamDeckSession struct {
	t       FeatureTransport
	offered []byte
	w       io.Writer
	clock   func() time.Time
	stop    func() bool
}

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

func (s *streamDeckSession) ask(id byte) ([]byte, error) {
	if err := s.check(id); err != nil {
		fmt.Fprintf(s.w, "%s %v\n", streamdeck.Line(id), err)
		return nil, err
	}
	if s.stop() {
		return nil, errStopped
	}
	start := s.clock()
	a, err := streamdeck.Rule(id).Feature(s.t.GetFeatureCount, id, streamDeckLen)
	fmt.Fprintf(s.w, "%s %s (%.1f ms)\n", streamdeck.Line(id), outcome(a, err), since(s.clock, start))
	return a.Bytes(), err
}

func readStreamDeck(raw io.Writer, t FeatureTransport, offered []byte, a Access) (sum []string, sent int, answered bool) {
	s := &streamDeckSession{t: t, offered: offered, w: raw, clock: a.Clock, stop: a.stop}
	sum, sent, answered = streamdeck.ReadAll(s.ask)
	s.ask(streamDeckSerial)
	sum = append(sum, "  serial number: not read")
	return sum, sent, answered
}

func streamDeckPart(w io.Writer, dev Device, a Access) Result {
	fmt.Fprint(w, "\nStream Deck requests (the protocol as Elgato's HID documentation describes it), with the answer and the time each took\n")
	c, offered, ok := streamdeck.Collection(dev.Collections)
	if !ok {
		fmt.Fprintf(w, "no collection with a %d-byte feature report that lists one of the reads: nothing sent\n", streamDeckLen)
		return Result{Summary: []string{"  serial number: not read"}}
	}
	t, err := a.OpenFeature(c)
	if err != nil {
		fmt.Fprintf(w, "the collection could not be opened: %v\n", err)
		return Result{Summary: []string{"  serial number: not read", "the Stream Deck could not be opened"}, Silence: SilentPlain, Unopened: true}
	}
	sum, sent, answered := readStreamDeck(w, t, offered, a)
	t.Close()
	if sent > 0 && !answered {
		return Result{Summary: append(sum, "the Stream Deck did not answer"), Asked: true, Silence: SilentPlain}
	}
	return Result{Summary: sum, Asked: sent > 0}
}

func streamDeckMeaning(id byte, b []byte) string {
	return streamdeck.Meaning(id, b)
}

func reportIDs(c device.HIDCollection, kind device.ReportKind) []byte {
	return c.ReportIDs(kind)
}
