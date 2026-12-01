// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

var _ screenKeyboard = (*keyboard.KB)(nil)

// screenFake is a fake keyboard with screen settings: it records "read0d"
// and "write0d". A write directly after a keyboard event is refused, as for
// the tables.
type screenFake struct {
	*fakeKB
	screen   *proto.Table0d
	readErr  error
	writeErr error
}

func (f *screenFake) ReadScreen() (*proto.Table0d, error) {
	f.record("read0d")
	f.event = false
	if f.readErr != nil {
		return nil, f.readErr
	}
	return proto.ParseTable0d(f.screen.Bytes())
}

func (f *screenFake) WriteScreen(t *proto.Table0d) error {
	f.record("write0d")
	if err := f.refuse("screen settings"); err != nil {
		return err
	}
	if f.writeErr != nil {
		return f.writeErr
	}
	c, err := proto.ParseTable0d(t.Bytes())
	if err != nil {
		return err
	}
	f.screen = c
	return nil
}

func screenOf(t *testing.T, minutes byte) *proto.Table0d {
	t.Helper()
	s, err := proto.ParseTable0d([]byte{0x0d, 0x14, minutes, 0x08, 0x00, 0x0f, 0x64, 0x00, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newScreenFake(t *testing.T, minutes byte) *screenFake {
	return &screenFake{fakeKB: newFake(t), screen: screenOf(t, minutes)}
}

// The defaults take the screen settings as read, right after the names.
func TestReadDefaultsReadsTheScreen(t *testing.T) {
	f := newScreenFake(t, 15)
	s, err := ReadDefaults(f)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(allReads, "read16, ", "read16, read0d, ", 1)
	checkAllCalls(t, f.fakeKB, 0, want)
	if s.Screen == nil || !bytes.Equal(s.Screen.Bytes(), f.screen.Bytes()) {
		t.Errorf("screen %v, want 15 minutes as read", s.Screen)
	}
}

func TestReadDefaultsStopsAtAFailedScreenRead(t *testing.T) {
	f := newScreenFake(t, 15)
	f.readErr = fmt.Errorf("keyboard: reading screen settings: %w", device.ErrTimeout)
	s, err := ReadDefaults(f)
	if err == nil || !strings.Contains(err.Error(), "screen settings") || s != nil {
		t.Fatalf("ReadDefaults = %v, %v, want no snapshot and an error naming the screen settings", s, err)
	}
	checkAllCalls(t, f.fakeKB, 0, "read16, read0d")
}

// EnsureDefaults saves screen.bin with the rest.
func TestEnsureDefaultsSavesTheScreen(t *testing.T) {
	f := newScreenFake(t, 15)
	dir := t.TempDir()
	if taken, err := EnsureDefaults(f, &ledger.Ledger{}, dir, defaults.Info{Taken: takenAt, Version: "1"}); err != nil || !taken {
		t.Fatalf("EnsureDefaults = %v, %v", taken, err)
	}
	got, err := os.ReadFile(filepath.Join(defaults.Dir(dir), "screen.bin"))
	if err != nil || !bytes.Equal(got, screenOf(t, 15).Bytes()) {
		t.Errorf("screen.bin % x, %v", got, err)
	}
}

// Restoring writes the snapshot's screen settings right after reading them,
// last, and only when they differ.
func TestWriteDefaultsWritesTheScreen(t *testing.T) {
	f := newScreenFake(t, 30)
	s := defaults.Factory()
	holds(f.fakeKB, s)
	s.Screen = screenOf(t, 5)
	rep, err := WriteDefaults(context.Background(), f, s, &ledger.Ledger{}, nil, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f.fakeKB, 0, defaultsReads+", read0d, write0d")
	if f.screen.Minutes() != 5 || !rep.Began {
		t.Errorf("screen %d minutes, Began %v, want 5 and begun", f.screen.Minutes(), rep.Began)
	}

	// Again: the keyboard holds them now and nothing is written.
	n := len(f.calls)
	rep, err = WriteDefaults(context.Background(), f, s, &ledger.Ledger{}, nil, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f.fakeKB, n, defaultsReads+", read0d")
	if rep.Began {
		t.Error("Began set though nothing was written")
	}
}

// A snapshot without the screen settings leaves the screen as it is.
func TestWriteDefaultsWithoutTheScreen(t *testing.T) {
	f := newScreenFake(t, 30)
	s := defaults.Factory()
	holds(f.fakeKB, s)
	if _, err := WriteDefaults(context.Background(), f, s, &ledger.Ledger{}, nil, NoProfile); err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f.fakeKB, 0, defaultsReads)
	if f.screen.Minutes() != 30 {
		t.Errorf("screen %d minutes, want 30 as it was", f.screen.Minutes())
	}
}

// After a whole restore, with writes and switches before it, the screen
// settings are still written after a read only.
func TestWriteDefaultsScreenAfterTheRest(t *testing.T) {
	f := newScreenFake(t, 30)
	s := defaults.Factory()
	s.Screen = screenOf(t, 5)
	if _, err := WriteDefaults(context.Background(), f, s, seeded(t), f.save, NoProfile); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(defaultsWrites("fresh 0", false), "write16, ", "write16, read0d, write0d, ", 1)
	checkAllCalls(t, f.fakeKB, 0, want)
}

func TestWriteDefaultsScreenFailure(t *testing.T) {
	f := newScreenFake(t, 30)
	s := defaults.Factory()
	holds(f.fakeKB, s)
	s.Screen = screenOf(t, 5)
	f.writeErr = errors.New("no answer")
	rep, err := WriteDefaults(context.Background(), f, s, &ledger.Ledger{}, nil, NoProfile)
	if err == nil || !strings.Contains(err.Error(), "screen settings") || !rep.Began {
		t.Fatalf("WriteDefaults = %+v, %v, want an error naming the screen settings, begun", rep, err)
	}
}
