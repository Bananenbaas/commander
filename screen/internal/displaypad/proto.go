// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"bytes"
	"errors"
	"time"
)

const (
	Vendor  = 0x3282
	Product = 0x0009
)

const (
	CommandLen = 64
	DataLen    = 1024
)

const (
	Keys = 12
	Side = 102
)

const (
	PanelW = 800
	PanelH = 240
)

const (
	keyImageLen  = 31 * DataLen
	keyImageSkip = 306
)

const panelLen = 563 * DataLen

const AnswerTimeout = 2 * time.Second

var ErrTimeout = errors.New("displaypad: timed out")

var ErrNotFound = errors.New("displaypad: not connected")

type Transport interface {
	WriteCommand(r []byte) error
	WriteData(r []byte) error
	Read(timeout time.Duration) ([]byte, error)
	Close() error
}

func command(b ...byte) []byte {
	r := make([]byte, CommandLen)
	copy(r, b)
	return r
}

func startCommand() []byte { return command(0x11, 0x80, 0x00, 0x00, 0x01) }

func brightnessCommand(pct int) []byte {
	return command(0x12, 0x03, 0x00, 0x00, byte(pct))
}

func keyCommand(key int) []byte {
	return command(0x21, 0x00, 0x00, 0x00, byte(key), 0x3d, 0x00, 0x00, 0x65, 0x65)
}

func panelCommand() []byte {
	return command(0x21, 0x00, 0x00, 0x01, 0x65, 0x04, 0x00, 0x00, 0x00, 0x00, 0x1f, 0x03, 0xef)
}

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

func echoes(sent, answer []byte) bool {
	n := len(bytes.TrimRight(sent, "\x00"))
	return len(answer) >= n && bytes.Equal(answer[:n], sent[:n])
}

func taken(answer []byte) bool {
	return len(answer) >= 4 && answer[0] == 0x21 && answer[1] == 0x00 && answer[2] == 0xff && answer[3] == 0xff
}

const (
	keyReport = 0x01
	lowByte   = 42
	highByte  = 47
)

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
