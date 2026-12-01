// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

var _ screenKeyboard = (*keyboard.KB)(nil)

// screenKB is a fake keyboard with a screen timeout.
type screenKB struct{ *fakeKB }

func (k screenKB) screenFails(call string) error {
	n := k.h.screenN[call]
	if k.h.screenN == nil {
		k.h.screenN = map[string]int{}
	}
	k.h.screenN[call]++
	if k.h.screenErr != nil {
		if err := k.h.screenErr(call, n); err != nil {
			k.h.record("screen " + call + " failed")
			return err
		}
	}
	return nil
}

// ReadScreen records "screen read" and returns a report with h.screen.
func (k screenKB) ReadScreen() (*proto.Table0d, error) {
	k.enter("ReadScreen")
	defer k.leave()
	k.h.screenAt = append(k.h.screenAt, time.Since(k.h.start))
	if err := k.screenFails("read"); err != nil {
		return nil, err
	}
	k.h.record("screen read")
	b := []byte{0x0d, 0x14, byte(*k.h.screen), 0x08, 0x00, 0x0f, 0x64, 0x00, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	return proto.ParseTable0d(b)
}

// WriteScreen records "screen write 30" and keeps the minutes. Every byte
// but the minutes must be as read.
func (k screenKB) WriteScreen(t *proto.Table0d) error {
	k.enter("WriteScreen")
	defer k.leave()
	if err := k.screenFails("write"); err != nil {
		return err
	}
	b := t.Bytes()
	if want := []byte{0x0d, 0x14, b[2], 0x08, 0x00, 0x0f, 0x64, 0x00, 0x01}; !slices.Equal(b[:9], want) {
		k.h.t.Errorf("screen report % x", b)
	}
	k.h.record(fmt.Sprintf("screen write %d", b[2]))
	*k.h.screen = int(b[2])
	return nil
}

func screenConfig(off int) *layout.Config {
	cfg := testConfig()
	cfg.KB7.ScreenOffAfter = off
	return cfg
}

func has(h *harness, minutes int) {
	h.screen = &minutes
}

// lastStatus is the last status Run reported.
func lastStatus(h *harness) Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.statuses) == 0 {
		return Status{}
	}
	return h.statuses[len(h.statuses)-1]
}

// statusWith reports whether a status with the screen fields was reported.
func statusWith(h *harness, minutes int, failed string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.statuses {
		if s.ScreenOff == minutes && s.ScreenFailed == failed && s.Waiting == "" && s.Profile >= 0 {
			return true
		}
	}
	return false
}

// Without a value in the configuration the timeout is read once and left.
func TestScreenReadOnceAndLeft(t *testing.T) {
	test(t, func(h *harness) {
		has(h, 15)
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0", "screen read", "poll", "poll", "poll", "close")
		h.wantLogged(1, "the KB7's screen turns off after 15 minutes")
		if !statusWith(h, 15, "") {
			t.Errorf("statuses %+v lack 15 minutes", h.statuses)
		}
	})
}

// The same value is not written again.
func TestScreenSameValueIsNotWritten(t *testing.T) {
	test(t, func(h *harness) {
		has(h, 30)
		h.onPoll[2] = h.cancel
		h.run(screenConfig(30))
		h.want("poll", "open", "notify", "fresh 0", "screen read", "poll", "poll", "close")
		h.wantLogged(1, "the KB7's screen turns off after 30 minutes")
	})
}

// Another value is written right after the read, and the status follows.
func TestScreenWrittenRightAfterTheRead(t *testing.T) {
	test(t, func(h *harness) {
		has(h, 15)
		h.onPoll[2] = h.cancel
		h.run(screenConfig(1))
		h.want("poll", "open", "notify", "fresh 0", "screen read", "screen write 1", "poll", "poll", "close")
		h.wantLogged(1, "the KB7's screen turned off after 15 minutes; now after 1 minute")
		if s := lastStatus(h); s.ScreenOff != 1 || s.ScreenFailed != "" || s.Profile != 0 {
			t.Errorf("last status %+v, want profile 0 with 1 minute", s)
		}
	})
}

// A keyboard without the screen calls is left alone.
func TestScreenWithoutTheCalls(t *testing.T) {
	test(t, func(h *harness) {
		h.onPoll[2] = h.cancel
		h.run(screenConfig(10))
		h.want("poll", "open", "notify", "fresh 0", "poll", "poll", "close")
	})
}

// A read that is not answered is logged once and tried again only at the
// next connect; nothing is written.
func TestScreenReadTimeout(t *testing.T) {
	test(t, func(h *harness) {
		has(h, 15)
		h.screenErr = func(call string, n int) error {
			if call == "read" && n == 0 {
				return fmt.Errorf("keyboard: reading screen settings: %w", device.ErrTimeout)
			}
			return nil
		}
		h.onPoll[2] = func() { h.push(failure(fmt.Errorf("%w: reading input", device.ErrDisconnected))) }
		h.onPoll[4] = h.cancel
		h.run(screenConfig(20))
		h.want("poll", "open", "notify", "fresh 0", "screen read failed", "poll",
			"poll", "close",
			"poll", "open", "notify", "fresh 0", "screen read", "screen write 20",
			"poll", "close")
		h.wantLogged(1, "reading the KB7's screen settings", "did not answer", "tried again when it is connected again")
		if !statusWith(h, 0, ScreenReadFailed) {
			t.Errorf("statuses %+v lack the failed read", h.statuses)
		}
		if !statusWith(h, 20, "") {
			t.Errorf("statuses %+v lack 20 minutes after the reconnect", h.statuses)
		}
	})
}

// A write that is not answered is logged once and the status says so.
func TestScreenWriteTimeout(t *testing.T) {
	test(t, func(h *harness) {
		has(h, 15)
		h.screenErr = func(call string, n int) error {
			if call == "write" {
				return fmt.Errorf("keyboard: reading the status after the screen settings: %w", device.ErrTimeout)
			}
			return nil
		}
		h.onPoll[2] = h.cancel
		h.run(screenConfig(20))
		h.want("poll", "open", "notify", "fresh 0", "screen read", "screen write failed", "poll", "poll", "close")
		h.wantLogged(1, "setting the KB7's screen to turn off after 20 minutes", "did not answer")
		if !statusWith(h, 0, ScreenWriteFailed) {
			t.Errorf("statuses %+v lack the failed write", h.statuses)
		}
	})
}

// A keyboard that is gone is opened again, and read again then.
func TestScreenReadOfAKeyboardThatIsGone(t *testing.T) {
	test(t, func(h *harness) {
		has(h, 15)
		h.screenErr = func(call string, n int) error {
			if call == "read" && n == 0 {
				return fmt.Errorf("%w: selecting table", device.ErrDisconnected)
			}
			return nil
		}
		h.onPoll[2] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0", "screen read failed", "close",
			"poll", "open", "notify", "fresh 0", "screen read",
			"poll", "close")
		h.wantLogged(1, "reading the KB7's screen settings", "opening the keyboard again")
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, s := range h.statuses {
			if s.ScreenFailed != "" {
				t.Errorf("status %+v: a keyboard that is gone is not a failed read", s)
			}
		}
	})
}

// While a lock key is held, and for a quarter of a second after, the report
// is not read; it is once the key is released.
func TestScreenWaitsForAHeldLockKey(t *testing.T) {
	test(t, func(h *harness) {
		has(h, 15)
		h.lockHeld = func() bool { return time.Since(h.start) < 3*time.Second }
		h.onPoll[3] = h.cancel
		h.run(screenConfig(5))
		if len(h.screenAt) != 1 || h.screenAt[0] < 3*time.Second || h.screenAt[0] > 3*time.Second+2*lockWait {
			t.Errorf("screen reads at %v, want one soon after the key was released at 3s", h.screenAt)
		}
		h.wantLogged(1, "now after 5 minutes")
	})
}

// Swarm II taking the keyboard closes it; when it has closed, the next
// connect reads the report again.
func TestScreenReadAgainAfterSwarm(t *testing.T) {
	test(t, func(h *harness) {
		has(h, 15)
		h.onPoll[1] = func() { h.running[procs.Swarm[0]] = true }
		h.onPoll[2] = func() { delete(h.running, procs.Swarm[0]) }
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		reads := 0
		h.mu.Lock()
		for _, e := range h.log {
			if e == "screen read" {
				reads++
			}
		}
		h.mu.Unlock()
		if reads != 2 {
			t.Errorf("%d reads, want one per connect: %q", reads, h.log)
		}
	})
}
