// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/streamdeck"
)

// allowed is every report the test may write to the Stream Deck, byte for
// byte: three feature reports, and the output reports that carry the two
// pictures of the test to their two keys. Anything else is refused before
// it is sent, and a test pins the list.
type allowed struct {
	features [][]byte
	outputs  [][]byte
}

// newAllowed is the list of the design (docs/design/write-test.md): the
// brightness at 30 and at 100, the logo, the picture with 1 on the top-left
// key and the picture with 32 on the bottom-right key.
func newAllowed(one, thirtyTwo []byte) allowed {
	return allowed{
		features: [][]byte{
			streamdeck.BrightnessReport(streamdeck.BrightnessLow),
			streamdeck.BrightnessReport(streamdeck.BrightnessFull),
			streamdeck.LogoReport(),
		},
		outputs: append(streamdeck.KeyImageReports(streamdeck.KeyTopLeft, one), streamdeck.KeyImageReports(streamdeck.KeyBottomRight, thirtyTwo)...),
	}
}

func (a allowed) feature(report []byte) bool {
	return slices.ContainsFunc(a.features, func(b []byte) bool { return bytes.Equal(b, report) })
}

func (a allowed) output(report []byte) bool {
	return slices.ContainsFunc(a.outputs, func(b []byte) bool { return bytes.Equal(b, report) })
}

// getAllowed reports whether a feature report may be read: the reads of
// the device test (streamdeck.Reads), never the serial number and never
// the setter id.
func getAllowed(id byte) bool {
	return id != streamdeck.Serial && id != streamdeck.Setter && slices.Contains(streamdeck.Reads, id)
}

// deck is the Stream Deck's collection, opened for its feature reports and
// for its output and input reports; on Windows a winDeck.
type deck interface {
	// GetFeature reads one feature report into buf; buf[0] is its id.
	GetFeature(buf []byte) error
	// SetFeature sends one feature report; buf[0] is its id.
	SetFeature(buf []byte) error
	// Write sends one output report; report[0] is its id.
	Write(report []byte) error
	// Flush drops the input reports that are queued; it sends nothing.
	Flush() error
	// Read returns the next input report, or device.ErrTimeout.
	Read(timeout time.Duration) ([]byte, error)
	Close() error
}

// errRefused is a report outside the list: it was not sent.
var errRefused = errors.New("refused, not sent: not on the write test's list")

// session is the only way the test reaches the Stream Deck: every read
// and every write goes through its list first, and gets a line in the
// report (w).
type session struct {
	d       deck
	offered []byte // the feature report ids Windows lists for the collection
	list    allowed
	w       io.Writer
	clock   func() time.Time
}

// get reads one feature report of the device test's reads and writes its
// line. One that is refused or not offered never reaches the device.
func (s *session) get(id byte) ([]byte, error) {
	var err error
	switch {
	case !getAllowed(id):
		err = errRefused
	case !slices.Contains(s.offered, id):
		err = streamdeck.ErrNotOffered
	}
	if err != nil {
		fmt.Fprintf(s.w, "%s %v\n", streamdeck.Line(id), err)
		return nil, err
	}
	return streamdeck.Get(s.w, s.d, id, s.clock)
}

// set sends one feature report of the list and writes its line with every
// byte. A set feature report has no answer: the line says whether Windows
// reported it as taken.
func (s *session) set(report []byte) error {
	line := fmt.Sprintf("set feature report, %d bytes: % x", len(report), report)
	if !s.list.feature(report) {
		fmt.Fprintf(s.w, "%s\n  %v\n", line, errRefused)
		return errRefused
	}
	if err := s.d.SetFeature(report); err != nil {
		fmt.Fprintf(s.w, "%s\n  error: %v\n", line, err)
		return err
	}
	fmt.Fprintf(s.w, "%s\n  taken by the device; a set feature report has no answer\n", line)
	return nil
}

// write sends one output report of the list and writes its line: the
// header only, never the bytes of the picture.
func (s *session) write(report []byte) error {
	line := fmt.Sprintf("output report, %d bytes, header % x", len(report), report[:min(len(report), streamdeck.ImageHeaderLen)])
	if !s.list.output(report) {
		fmt.Fprintf(s.w, "%s: %v\n", line, errRefused)
		return errRefused
	}
	if err := s.d.Write(report); err != nil {
		fmt.Fprintf(s.w, "%s: error: %v\n", line, err)
		return err
	}
	fmt.Fprintf(s.w, "%s: taken by the device\n", line)
	return nil
}

// upload sends the output reports of one key picture, one after the other,
// and stops at the first that fails.
func (s *session) upload(key byte, picture []byte) error {
	for _, r := range streamdeck.KeyImageReports(key, picture) {
		if err := s.write(r); err != nil {
			return err
		}
	}
	return nil
}

// listenMax is how many input reports without a key press are read before
// the listening ends, so that a device that keeps sending cannot hold the
// test.
const listenMax = 64

// listen reads input reports for at most wait and returns the keys of the
// first report that shows a key pressed, numbered from 0; nil when there
// was none. It sends nothing. Every report read gets a line with its
// header and its key bytes.
func (s *session) listen(wait time.Duration) ([]int, error) {
	deadline := s.clock().Add(wait)
	for range listenMax {
		left := deadline.Sub(s.clock())
		if left <= 0 {
			return nil, nil
		}
		r, err := s.d.Read(left)
		if errors.Is(err, device.ErrTimeout) {
			return nil, nil
		}
		if err != nil {
			fmt.Fprintf(s.w, "input report: error: %v\n", err)
			return nil, err
		}
		keys, ok := streamdeck.PressedKeys(r)
		shown := r[:min(len(r), streamdeck.KeyReportLen)]
		switch {
		case !ok:
			fmt.Fprintf(s.w, "input report % x: not a key press report\n", shown)
		case len(keys) == 0:
			fmt.Fprintf(s.w, "input report % x: no key pressed\n", shown)
		default:
			fmt.Fprintf(s.w, "input report % x\n", shown)
			return keys, nil
		}
	}
	return nil, nil
}
