// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

// These tests run the two collections of a Pair on named pipes: the test
// plays the device.

func newTestPair(t *testing.T) (*Pair, *keyboardEnd, *keyboardEnd) {
	t.Helper()
	cDev, cmd := pipe(t)
	dDev, data := pipe(t)
	p, err := newPair(cDev, dDev, 65, 65, 1025)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p, cmd, data
}

// TestPairWriteDoesNotWaitForTheRead is the reason for Pair: a read is kept
// outstanding on the command collection all the time, and a write on the
// same collection must still go out at once.
func TestPairWriteDoesNotWaitForTheRead(t *testing.T) {
	p, cmd, data := newTestPair(t)
	time.Sleep(20 * time.Millisecond) // the reader's read is outstanding
	done := make(chan error, 1)
	want := report(65, 0x00, 0x11, 0x80, 0x00, 0x00, 0x01)
	go func() { done <- p.WriteCommand(want) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the write waited for the read")
	}
	if got := kbRead(t, cmd, 128); !bytes.Equal(got, want) {
		t.Fatalf("device got % x, want % x", got, want)
	}
	block := report(1025, 0x00, 0xaa)
	if err := p.WriteData(block); err != nil {
		t.Fatal(err)
	}
	if got := kbRead(t, data, 2048); !bytes.Equal(got, block) {
		t.Fatalf("device got %d data bytes, want the block", len(got))
	}
	// The answer comes in on the read that was outstanding all along.
	kbWrite(t, cmd, want)
	got, err := p.Read(time.Second)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("Read = % x, %v", got, err)
	}
}

func TestPairRefusesAWrongLength(t *testing.T) {
	p, _, _ := newTestPair(t)
	if err := p.WriteCommand(report(64, 0x11)); err == nil {
		t.Error("a 64 byte command report was accepted")
	}
	if err := p.WriteData(report(1024)); err == nil {
		t.Error("a 1024 byte data report was accepted")
	}
}

func TestPairReadTimeoutAndClose(t *testing.T) {
	p, _, _ := newTestPair(t)
	if _, err := p.Read(20 * time.Millisecond); !errors.Is(err, ErrTimeout) {
		t.Fatalf("Read on silence: %v, want ErrTimeout", err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteCommand(report(65)); !errors.Is(err, ErrClosed) {
		t.Fatalf("WriteCommand after Close: %v", err)
	}
	if _, err := p.Read(time.Second); !errors.Is(err, ErrClosed) {
		t.Fatalf("Read after Close: %v", err)
	}
}
