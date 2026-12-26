// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/keys"
	"github.com/Bananenbaas/commander/screen/internal/run"
)

const testLWin = 0x5B

type heldFake struct {
	mu   sync.Mutex
	at   time.Time
	down bool
	h    *keys.Held
}

func newHeldFake(logf func(string, ...any)) *heldFake {
	c := &heldFake{at: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)}
	c.h = keys.NewHeld(logf, func() time.Time {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.at
	}, func(vk uint16) bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.down && vk == testLWin
	}, func() bool { return false })
	return c
}

func (c *heldFake) hold(d time.Duration) {
	c.mu.Lock()
	c.down = true
	c.mu.Unlock()
	c.h.Look()
	for ; d > 0; d -= time.Second {
		c.mu.Lock()
		c.at = c.at.Add(time.Second)
		c.mu.Unlock()
		c.h.Look()
	}
}

func fakeLocks(t *testing.T) *func(bool) {
	t.Helper()
	var on func(bool)
	old := watchLocks
	watchLocks = func(_ context.Context, f func(bool)) error { on = f; return nil }
	t.Cleanup(func() { watchLocks = old })
	return &on
}

func TestHeldReportsKeyboardHistory(t *testing.T) {
	on := fakeLocks(t)
	f := newFake()
	s, _ := newSupervisor(t, f)
	defer s.Close()
	c := newHeldFake(f.logf)
	c.at = time.Now()
	s.held = c.h
	s.watchHeld(context.Background())()
	d := s.trace.Wrap(&device.Fake{}, "run")
	d.WriteStream([64]byte{0xa1, 1})
	c.hold(10 * time.Second)
	(*on)(true)
	if n := f.logged("history: held key"); n != 2 || f.logged("set 1 bank 1") != 2 {
		t.Errorf("want history for the hold and lock, got %q", f.logs)
	}
}

func TestHeldKeyIsLoggedDuringASave(t *testing.T) {
	fakeLocks(t)
	f := newFake()
	s, _ := newSupervisor(t, f)
	c := newHeldFake(f.logf)
	s.held = c.h
	f.onApply = func() { c.hold(10 * time.Second) }
	serve(t, s)
	s.Apply()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	if n := f.logged("the left Windows key has been down for 10s according to Windows; Commander isn't reading the KB7's keys; Commander saw no press of it; last on the KB7: save to the KB7, started 10s ago and not finished"); n != 1 {
		t.Fatalf("%d lines about the held key, want 1: %q", n, f.logs)
	}
}

func TestHeldKnowsWhichDefaultsJobRan(t *testing.T) {
	fakeLocks(t)
	f := newFake()
	s, _ := newSupervisor(t, f)
	c := newHeldFake(f.logf)
	s.held = c.h
	serve(t, s)
	s.push(opSaveAgain)
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	c.hold(10 * time.Second)
	if f.logged("last on the KB7: save the KB7 as it is now as its default settings, 10s ago") != 1 {
		t.Fatalf("log %q", f.logs)
	}
}

func TestHeldHearsThatWindowsLocks(t *testing.T) {
	on := fakeLocks(t)
	f := newFake()
	s, _ := newSupervisor(t, f)
	c := newHeldFake(f.logf)
	s.held = c.h
	defer s.Close()
	s.watchHeld(context.Background())()
	c.hold(5 * time.Second)
	(*on)(true)
	if f.logged("Windows was locked while the left Windows key had been down for 5s") != 1 {
		t.Fatalf("log %q", f.logs)
	}
}

func TestHeldSaysWhenItCannotSeeTheLock(t *testing.T) {
	fakeLocks(t)
	watchLocks = func(context.Context, func(bool)) error { return errors.New("no window") }
	f := newFake()
	s, _ := newSupervisor(t, f)
	s.held = newHeldFake(f.logf).h
	defer s.Close()
	s.watchHeld(context.Background())()
	if f.logged("no window") != 1 {
		t.Fatalf("log %q", f.logs)
	}
}

func TestHeldLooksOnlyWhileTheKB7IsInUse(t *testing.T) {
	s, _ := newSupervisor(t, newFake())
	defer s.Close()
	for p, want := range map[Phase]bool{Starting: false, Running: true, Applying: true, Failed: false, Stopped: false, Resting: false, Off: false} {
		s.set(State{Phase: p, Run: noStatus})
		if s.usesKB7() != want {
			t.Errorf("%v: looks %v, want %v", p, !want, want)
		}
	}
}

type deafDevice struct{ report []byte }

var errDeaf = errors.New("fake: no answer")

func (d *deafDevice) SetFeature([]byte) error              { return errDeaf }
func (d *deafDevice) GetFeature(byte, int) ([]byte, error) { return nil, errDeaf }
func (d *deafDevice) WriteStream([64]byte) error           { return errDeaf }
func (d *deafDevice) ReadStream(time.Duration) ([64]byte, error) {
	return [64]byte{}, device.ErrTimeout
}
func (d *deafDevice) Close() error { return nil }
func (d *deafDevice) ReadInput(time.Duration) ([]byte, error) {
	r := d.report
	d.report = nil
	if r == nil {
		return nil, device.ErrTimeout
	}
	return r, nil
}

func TestHeldNamesASwitchOfTheKB7(t *testing.T) {
	for want, do := range map[string]func(run.Keyboard, *deafDevice){
		"switching to profile 2": func(kb run.Keyboard, _ *deafDevice) { _ = kb.SwitchProfile(2) },
		"switching to profile 3": func(kb run.Keyboard, _ *deafDevice) { _ = kb.SwitchProfileFresh(3) },
		"profile 4 chosen on the keyboard": func(kb run.Keyboard, d *deafDevice) {
			d.report = []byte{0x03, 0x00, 0x01, 4, 0, 0, 0, 0}
			_, _ = kb.NextEvent(time.Second)
		},
	} {
		f := newFake()
		c := newHeldFake(f.logf)
		d := &deafDevice{}
		do(notedKeyboard{keyboard.New(d), c.h}, d)
		c.h.Reading(true)
		c.h.Key(keys.Event{Key: action.LWin, Down: true, At: c.at})
		c.hold(10 * time.Second)
		if f.logged("last on the KB7: "+want+", 10s ago") != 1 {
			t.Errorf("%s: log %q", want, strings.Join(f.logs, "\n"))
		}
	}
}

func TestTheNotedKeyboardKeepsWhatTheLoopAsksFor(t *testing.T) {
	var kb run.Keyboard = notedKeyboard{keyboard.New(&deafDevice{}), nil}
	if _, ok := kb.(interface {
		ProfileNames() ([5]string, error)
		WriteMixerList([]byte) error
		SendFrame([64]byte) error
	}); !ok {
		t.Error("the names or the mixer are gone")
	}
}
