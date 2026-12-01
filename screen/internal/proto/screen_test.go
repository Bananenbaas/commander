// SPDX-License-Identifier: GPL-2.0-or-later

package proto

import (
	"bytes"
	"testing"
)

// screenRead is capture 59-swarm-screen-timeout-1: the report as read at
// startup, 15 minutes.
const screenRead = "0d 14 0f 08 00 0f 64 00 01 00 00 00 00 00 00 00 00 00 00 00"

// screenSet30 is the same capture's write that set 30 minutes.
const screenSet30 = "0d 14 1e 08 00 0f 64 00 01 00 00 00 00 00 00 00 00 00 00 00"

func TestTable0dCapture(t *testing.T) {
	read := hexBytes(t, screenRead)
	tb, err := ParseTable0d(read)
	if err != nil {
		t.Fatal(err)
	}
	if got := tb.Minutes(); got != 15 {
		t.Errorf("Minutes() = %d, want 15", got)
	}
	if !bytes.Equal(tb.Bytes(), read) {
		t.Errorf("unchanged report: % x", tb.Bytes())
	}
	c, err := tb.WithMinutes(30)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := c.Bytes(), hexBytes(t, screenSet30); !bytes.Equal(got, want) {
		t.Errorf("30 minutes:\n got % x\nwant % x", got, want)
	}
	if tb.Minutes() != 15 {
		t.Error("WithMinutes changed the report it was called on")
	}
}

func TestTable0dWithMinutesRefuses(t *testing.T) {
	tb, err := ParseTable0d(hexBytes(t, screenRead))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []int{-1, 0, 31, 255, 256} {
		if _, err := tb.WithMinutes(m); err == nil {
			t.Errorf("%d minutes accepted", m)
		}
	}
	for _, m := range []int{1, 4, 30} {
		c, err := tb.WithMinutes(m)
		if err != nil || c.Minutes() != m {
			t.Errorf("%d minutes: %v", m, err)
		}
	}
}

func TestParseTable0dRefuses(t *testing.T) {
	good := hexBytes(t, screenRead)
	for name, mod := range map[string]func([]byte) []byte{
		"short":     func(b []byte) []byte { return b[:19] },
		"long":      func(b []byte) []byte { return append(b, 0) },
		"report id": func(b []byte) []byte { b[0] = 0x0e; return b },
		"length":    func(b []byte) []byte { b[1] = 0x13; return b },
	} {
		if _, err := ParseTable0d(mod(bytes.Clone(good))); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
