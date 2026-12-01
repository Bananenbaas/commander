// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// These tests run the receiver's two HID++ collections on named pipes, as
// device_windows_test.go does for the KB7: the test plays the receiver.

func newTestReports(t *testing.T) (*Reports, *keyboardEnd, *keyboardEnd) {
	t.Helper()
	lDev, long := pipe(t)
	sDev, short := pipe(t)
	r, err := newReports(lDev, sDev)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r, long, short
}

func TestReportsWrite(t *testing.T) {
	r, long, _ := newTestReports(t)
	if err := r.Write(report(7, 0x10, 0x01, 0x00, 0x1a)); err == nil {
		t.Fatal("a 7 byte report was accepted")
	}
	want := report(20, 0x11, 0x01, 0x00, 0x1a, 0x00, 0x00, 0xaa)
	if err := r.Write(want); err != nil {
		t.Fatal(err)
	}
	// The first message on the pipe is the long report: the refused one
	// never reached it.
	if got := kbRead(t, long, 64); !bytes.Equal(got, want) {
		t.Fatalf("receiver got % x, want % x", got, want)
	}
}

func TestReportsReadsBothCollections(t *testing.T) {
	r, long, short := newTestReports(t)
	s := report(7, 0x10, 0x01, 0x8f, 0x00, 0x1a, 0x09)
	l := report(20, 0x11, 0x01, 0x00, 0x1a, 0x04, 0x02, 0xaa)
	kbWrite(t, short, s)
	kbWrite(t, long, l)
	seen := map[int]bool{}
	for range 2 {
		got, err := r.Read(time.Second)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case bytes.Equal(got, s):
			seen[7] = true
		case bytes.Equal(got, l):
			seen[20] = true
		default:
			t.Fatalf("unexpected report % x", got)
		}
	}
	if !seen[7] || !seen[20] {
		t.Fatalf("seen %v, want both reports", seen)
	}
}

func TestReportsReadTimeout(t *testing.T) {
	r, long, _ := newTestReports(t)
	start := time.Now()
	if _, err := r.Read(20 * time.Millisecond); !errors.Is(err, ErrTimeout) {
		t.Fatalf("Read on silence: %v, want ErrTimeout", err)
	}
	if d := time.Since(start); d < 15*time.Millisecond {
		t.Fatalf("timed out after %v", d)
	}
	if _, err := r.Read(0); !errors.Is(err, ErrTimeout) {
		t.Fatalf("Read(0) on silence: %v, want ErrTimeout", err)
	}
	want := report(20, 0x11, 0x01, 0x08, 0x5a)
	kbWrite(t, long, want)
	got, err := r.Read(time.Second)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("Read after a timeout = % x, %v", got, err)
	}
}

func TestReportsCloseInterrupts(t *testing.T) {
	r, _, _ := newTestReports(t)
	done := make(chan error, 1)
	go func() {
		_, err := r.Read(time.Minute)
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, ErrClosed) {
			t.Fatalf("Read interrupted by Close: %v, want ErrClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not interrupt Read")
	}
	if err := r.Write(report(20, 0x11)); !errors.Is(err, ErrClosed) {
		t.Fatalf("Write after Close: %v", err)
	}
	if err := r.Close(); !errors.Is(err, ErrClosed) {
		t.Fatalf("second Close: %v", err)
	}
}

func TestReportsWithoutTheShortCollection(t *testing.T) {
	lDev, long := pipe(t)
	r, err := newReports(lDev, windows.InvalidHandle)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	want := report(20, 0x11, 0x01, 0x00, 0x1a)
	kbWrite(t, long, want)
	if got, err := r.Read(time.Second); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("Read = % x, %v", got, err)
	}
}
