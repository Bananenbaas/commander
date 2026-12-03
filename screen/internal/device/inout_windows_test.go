// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

// These tests run the collection of an InOut on a named pipe: the test
// plays the device.

func newTestInOut(t *testing.T) (*InOut, *keyboardEnd) {
	t.Helper()
	dev, end := pipe(t)
	x, err := newInOut(dev, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	return x, end
}

func TestInOutWriteThenRead(t *testing.T) {
	x, end := newTestInOut(t)
	want := report(64, 0x74, 0x01)
	if err := x.Write(want); err != nil {
		t.Fatal(err)
	}
	if got := kbRead(t, end, 128); !bytes.Equal(got, want) {
		t.Fatalf("device got % x, want % x", got, want)
	}
	answer := report(64, 0x75, 0x01, 0x00, 0x2a)
	kbWrite(t, end, answer)
	got, err := x.Read(time.Second)
	if err != nil || !bytes.Equal(got, answer) {
		t.Fatalf("Read = % x, %v", got, err)
	}
}

func TestInOutReadTimeout(t *testing.T) {
	x, end := newTestInOut(t)
	for range 2 {
		if _, err := x.Read(30 * time.Millisecond); !errors.Is(err, ErrTimeout) {
			t.Fatalf("Read on silence: %v, want ErrTimeout", err)
		}
	}
	// A report that arrives after a timeout is still read.
	answer := report(64, 0x11, 0x01)
	kbWrite(t, end, answer)
	got, err := x.Read(time.Second)
	if err != nil || !bytes.Equal(got, answer) {
		t.Fatalf("Read = % x, %v", got, err)
	}
}

func TestInOutRefusesAnotherLength(t *testing.T) {
	x, _ := newTestInOut(t)
	if err := x.Write(report(65, 0x74, 0x01)); err == nil {
		t.Error("wrote a report of 65 bytes on a collection of 64")
	}
	if _, err := OpenInOut(`\\?\nothing`, 0, 64); err == nil {
		t.Error("opened a collection without input reports")
	}
}

func TestInOutClosed(t *testing.T) {
	x, _ := newTestInOut(t)
	if err := x.Close(); err != nil {
		t.Fatal(err)
	}
	if err := x.Write(report(64, 0x74, 0x01)); !errors.Is(err, ErrClosed) {
		t.Errorf("Write after Close: %v", err)
	}
	if _, err := x.Read(time.Millisecond); !errors.Is(err, ErrClosed) {
		t.Errorf("Read after Close: %v", err)
	}
	if err := x.Flush(); !errors.Is(err, ErrClosed) {
		t.Errorf("Flush after Close: %v", err)
	}
	if err := x.Close(); !errors.Is(err, ErrClosed) {
		t.Errorf("second Close: %v", err)
	}
}
