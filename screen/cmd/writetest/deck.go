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

// What the write test sends to a Stream Deck XL. Every command is as
// Elgato's HID documentation describes it; used for its facts only:
//
//   - General Reference, https://docs.elgato.com/streamdeck/hid/general:
//     the three report structures (feature reports of 32 bytes and output
//     reports of 1024 bytes, both padded with zeros), the key press input
//     report, Show Logo, Set Backlight Brightness;
//   - Stream Deck XL, https://docs.elgato.com/streamdeck/hid/stream-deck-xl:
//     Update Key Image, the key index layout (0 top left to 31 bottom
//     right, row by row), the key picture (96 x 96 pixels, JPEG, rotated
//     180 degrees before upload).
//
// Second reading, for its facts only and with no code taken:
// python-elgato-streamdeck, src/StreamDeck/Devices/StreamDeckXL.py (MIT
// by its file header), which builds the same three commands with the same
// bytes, flips the key picture on both axes (the same as 180 degrees) and
// reads the keys from byte 4 of the input report.

const (
	// outputLen is an output report: 1024 bytes, report id included.
	outputLen = 1024
	// imageHeaderLen is the header of an Update Key Image report, and
	// imageChunkLen what fits after it.
	imageHeaderLen = 8
	imageChunkLen  = outputLen - imageHeaderLen

	reportInput   byte = 0x01 // input reports
	reportOutput  byte = 0x02 // output reports
	cmdKeyPress   byte = 0x00 // input: key press state change
	cmdKeyImage   byte = 0x07 // output: Update Key Image
	cmdShowLogo   byte = 0x02 // setter: Show Logo
	cmdBrightness byte = 0x08 // setter: Set Backlight Brightness

	// keyCount is the keys of the XL, keyRows by keyColumns, numbered from
	// 0 at the top left to 31 at the bottom right, row by row.
	keyRows, keyColumns      = 4, 8
	keyCount                 = keyRows * keyColumns
	keyTopLeft          byte = 0
	keyBottomRight      byte = keyCount - 1

	// keySize is the width and the height of a key's picture in pixels.
	keySize = 96

	// keyReportLen is the key press report as far as it is read: the
	// header of 4 bytes and one byte per key.
	keyReportLen = 4 + keyCount

	// The two brightness values of the test, in per cent.
	brightnessLow  byte = 30
	brightnessFull byte = 100
)

// brightnessReport is Set Backlight Brightness (General Reference): feature
// report 03, command 08, byte 2 the value from 0 to 100, zeros up to 32
// bytes.
func brightnessReport(percent byte) []byte {
	b := make([]byte, streamdeck.FeatureLen)
	b[0], b[1], b[2] = streamdeck.Setter, cmdBrightness, percent
	return b
}

// logoReport is Show Logo (General Reference): feature report 03, command
// 02, zeros up to 32 bytes. The documentation advises it before a
// connection is closed, to bring back what the device shows by default; it
// is the reset of the test.
func logoReport() []byte {
	b := make([]byte, streamdeck.FeatureLen)
	b[0], b[1] = streamdeck.Setter, cmdShowLogo
	return b
}

// keyImageReports is Update Key Image (Stream Deck XL page) for one
// picture: output reports of 1024 bytes, each with the header
//
//	0: report id 02, 1: command 07, 2: key index,
//	3: 01 on the last chunk, else 00,
//	4 and 5: the bytes of the picture in this chunk, little endian,
//	6 and 7: the chunk's number from 0, little endian,
//
// then the bytes of the picture, and zeros up to 1024 bytes.
func keyImageReports(key byte, picture []byte) [][]byte {
	var out [][]byte
	for n := 0; len(picture) > 0; n++ {
		size := min(len(picture), imageChunkLen)
		r := make([]byte, outputLen)
		r[0], r[1], r[2] = reportOutput, cmdKeyImage, key
		if size == len(picture) {
			r[3] = 1
		}
		r[4], r[5] = byte(size), byte(size>>8)
		r[6], r[7] = byte(n), byte(n>>8)
		copy(r[imageHeaderLen:], picture[:size])
		out = append(out, r)
		picture = picture[size:]
	}
	return out
}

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
			brightnessReport(brightnessLow),
			brightnessReport(brightnessFull),
			logoReport(),
		},
		outputs: append(keyImageReports(keyTopLeft, one), keyImageReports(keyBottomRight, thirtyTwo)...),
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
	line := fmt.Sprintf("output report, %d bytes, header % x", len(report), report[:min(len(report), imageHeaderLen)])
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
	for _, r := range keyImageReports(key, picture) {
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
		keys, ok := pressedKeys(r)
		shown := r[:min(len(r), keyReportLen)]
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

// pressedKeys reads a key press report (General Reference): report id 01,
// command 00, at 2 and 3 the number of keys, from byte 4 one byte per key,
// 00 or 01 when pressed. ok is false for any other report.
func pressedKeys(r []byte) (keys []int, ok bool) {
	if len(r) < 4 || r[0] != reportInput || r[1] != cmdKeyPress {
		return nil, false
	}
	n := min(int(r[2])|int(r[3])<<8, keyCount, len(r)-4)
	for i, b := range r[4 : 4+n] {
		if b != 0 {
			keys = append(keys, i)
		}
	}
	return keys, true
}
