// SPDX-License-Identifier: GPL-2.0-or-later

// Package displaypad drives the Mountain DisplayPad: twelve keys, each with
// a screen of 102 x 102 pixels. It sends only what docs/DISPLAYPAD.md lists:
// the start command, the brightness, a key image and the whole panel, one
// at a time, each after the answer to the one before. Allowed is the check
// every command goes through before it is written.
package displaypad

import (
	"bytes"
	"errors"
	"time"
)

// The DisplayPad's USB ids.
const (
	Vendor  = 0x3282
	Product = 0x0009
)

// Report sizes as on the wire, without the report ID.
const (
	CommandLen = 64   // a report of the command collection, both ways
	DataLen    = 1024 // a report of the data collection
)

// Keys is the number of keys; Side the width and height of a key's image.
const (
	Keys = 12
	Side = 102
)

// The whole panel, all twelve screens as one picture.
const (
	PanelW = 800
	PanelH = 240
)

// keyImageLen is the data of one key image: 31 reports of 1024 bytes, 306
// zero bytes, the 102 x 102 pixels as blue, green, red, then zeros.
const (
	keyImageLen  = 31 * DataLen
	keyImageSkip = 306
)

// panelLen is the data of the whole panel: 563 reports of 1024 bytes, the
// 800 x 240 pixels from the first byte, then zeros.
const panelLen = 563 * DataLen

// AnswerTimeout is how long an answer of the DisplayPad is waited for.
const AnswerTimeout = 2 * time.Second

// ErrTimeout is returned by Transport.Read when nothing arrived in time.
var ErrTimeout = errors.New("displaypad: timed out")

// ErrNotFound is returned by an Open when no DisplayPad is connected.
var ErrNotFound = errors.New("displaypad: not connected")

// Transport moves the DisplayPad's reports, as on the wire, without the
// report ID. A write must never wait for a read.
type Transport interface {
	// WriteCommand sends a CommandLen report on the command collection.
	WriteCommand(r []byte) error
	// WriteData sends a DataLen report on the data collection.
	WriteData(r []byte) error
	// Read returns the next input report of the command collection,
	// waiting at most timeout; ErrTimeout when none came.
	Read(timeout time.Duration) ([]byte, error)
	Close() error
}

func command(b ...byte) []byte {
	r := make([]byte, CommandLen)
	copy(r, b)
	return r
}

// startCommand starts the DisplayPad; it answers with the same bytes.
func startCommand() []byte { return command(0x11, 0x80, 0x00, 0x00, 0x01) }

// brightnessCommand sets the brightness of the screens, 0 to 100 percent;
// the DisplayPad answers with the same bytes.
func brightnessCommand(pct int) []byte {
	return command(0x12, 0x03, 0x00, 0x00, byte(pct))
}

// keyCommand announces the image of key 0 to 11; the DisplayPad answers
// with the same bytes.
func keyCommand(key int) []byte {
	return command(0x21, 0x00, 0x00, 0x00, byte(key), 0x3d, 0x00, 0x00, 0x65, 0x65)
}

// panelCommand announces the whole panel; the DisplayPad answers with the
// same bytes.
func panelCommand() []byte {
	return command(0x21, 0x00, 0x00, 0x01, 0x65, 0x04, 0x00, 0x00, 0x00, 0x00, 0x1f, 0x03, 0xef)
}

// Allowed reports whether a command report is one docs/DISPLAYPAD.md lists:
// the start command, a brightness of 0 to 100, the announce of a key image
// of key 0 to 11 or that of the whole panel, each with zeros after it.
// Nothing else is ever written to the command collection.
func Allowed(r []byte) bool {
	if len(r) != CommandLen {
		return false
	}
	if bytes.Equal(r, startCommand()) || bytes.Equal(r, panelCommand()) {
		return true
	}
	if r[4] <= 100 && bytes.Equal(r, brightnessCommand(int(r[4]))) {
		return true
	}
	return r[4] < Keys && bytes.Equal(r, keyCommand(int(r[4])))
}

// echoes reports whether answer is the echo of the command sent: the same
// bytes for as far as the command has any that are not zero.
func echoes(sent, answer []byte) bool {
	n := len(bytes.TrimRight(sent, "\x00"))
	return len(answer) >= n && bytes.Equal(answer[:n], sent[:n])
}

// taken reports whether answer says the image just sent was taken:
// 21 00 ff ff.
func taken(answer []byte) bool {
	return len(answer) >= 4 && answer[0] == 0x21 && answer[1] == 0x00 && answer[2] == 0xff && answer[3] == 0xff
}

// Key bits: keys 0 to 6 in byte 42 (0x02 to 0x80), keys 7 to 11 in byte 47
// (0x01 to 0x10) of a key report, which starts with 0x01.
const (
	keyReport = 0x01
	lowByte   = 42
	highByte  = 47
)

// Pressed reads a key report: which of the twelve keys are down. ok is
// false for any other report.
func Pressed(r []byte) (down [Keys]bool, ok bool) {
	if len(r) <= highByte || r[0] != keyReport {
		return down, false
	}
	for k := 0; k < Keys; k++ {
		if k < 7 {
			down[k] = r[lowByte]&(0x02<<k) != 0
		} else {
			down[k] = r[highByte]&(0x01<<(k-7)) != 0
		}
	}
	return down, true
}
