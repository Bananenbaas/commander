// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

func TestSecondStartConnectsWithoutAWarning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := start(t, setupWith(nil), func(h *harness) {
			h.open = func() (Transport, error) {
				h.pad.silent = h.pad.openCount() == 0
				return h.pad.Open()
			}
		})
		synctest.Wait()
		if s := h.status(); s != (Status{}) {
			t.Errorf("after the first start: %+v", s)
		}
		time.Sleep(h.retry)
		synctest.Wait()
		if !h.status().Connected {
			t.Fatalf("second start: %+v", h.status())
		}
		h.stop()
		for i, s := range h.all() {
			if s.Refusal.Kind != device.NotRefused {
				t.Errorf("report %d: %+v", i, s)
			}
		}
		ws := h.pad.writes()
		if h.pad.openCount() != 2 || !bytes.Equal(ws[0].r, startCommand()) || !bytes.Equal(ws[1].r, startCommand()) {
			t.Fatal("wanted the same start on each open")
		}
	})
}

func TestStartRetryTimes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := start(t, setupWith(nil), func(h *harness) {
			h.poll, h.retry = defaultPoll, 0
			h.pad.silent = true
		})
		synctest.Wait()
		if s := h.status(); s != (Status{}) {
			t.Errorf("after the first start: %+v", s)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if s := h.status(); s.Connected || s.Refusal.Kind != device.Silent {
			t.Errorf("after the second start: %+v", s)
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		ws := h.pad.writes()
		if len(ws) != 3 {
			t.Fatalf("got %d writes, want three starts", len(ws))
		}
		if first, later := ws[1].at.Sub(ws[0].at), ws[2].at.Sub(ws[1].at); first != time.Second || later != 5*time.Second {
			t.Errorf("waits %v and %v, want 1s and 5s", first, later)
		}
	})
}

func TestFirstMissAfterThePadAnswered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := start(t, setupWith(nil), func(h *harness) { h.pad.noTake = true })
		synctest.Wait()
		if s := h.status(); s.Connected || !s.PicturesFailed || s.Refusal.Kind != device.Silent {
			t.Fatalf("after the first picture: %+v", s)
		}
		h.pad.set(func(f *fakePad) { f.silent = true })
		time.Sleep(h.retry)
		synctest.Wait()
		if h.pad.openCount() != 2 || h.status().Refusal.Kind != device.Silent {
			t.Errorf("after the next start: %+v", h.all())
		}
	})
}

func TestUnansweredStartsAfterUnplug(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := start(t, setupWith(nil), func(h *harness) {
			h.pad.silent = true
			tries := 0
			h.open = func() (Transport, error) {
				tries++
				if tries == 2 {
					return nil, ErrNotFound
				}
				return h.pad.Open()
			}
		})
		check := func(starts int, want device.RefusalKind) {
			t.Helper()
			synctest.Wait()
			if got := h.status(); got.Connected || got.Refusal.Kind != want || h.pad.openCount() != starts {
				t.Errorf("after %d starts: %+v, want %d starts and kind %d", h.pad.openCount(), got, starts, want)
			}
		}
		check(1, device.NotRefused)
		time.Sleep(h.retry)
		check(1, device.NotRefused)
		time.Sleep(h.poll)
		check(2, device.NotRefused)
		time.Sleep(h.retry)
		check(3, device.Silent)
	})
}

func TestADisplayPadThatFailsIsNotGone(t *testing.T) {
	kind := func(h *harness, k device.RefusalKind) func() bool {
		return func() bool { s := h.status(); return !s.Connected && s.Refusal.Kind == k }
	}
	t.Run("can't be opened", func(t *testing.T) {
		var err error
		h := start(t, setupWith(nil), func(h *harness) {
			pad := h.pad
			err = errors.New("access is denied")
			h.open = func() (Transport, error) {
				h.mu.Lock()
				defer h.mu.Unlock()
				if err != nil {
					return nil, err
				}
				return pad.Open()
			}
		})
		say := func(e error) { h.mu.Lock(); err = e; h.mu.Unlock() }
		h.until("the failure", kind(h, device.Failed))
		say(fmt.Errorf("opening: %w", ErrNotFound))
		h.until("gone", kind(h, device.NotRefused))
		say(errors.New("access is denied"))
		h.until("the failure again", kind(h, device.Failed))
		h.setRunning(procs.BaseCamp[0], true)
		h.until("Base Camp", func() bool { return h.status() == Status{BaseCamp: true} })
		h.setRunning(procs.BaseCamp[0], false)
		say(nil)
		h.until("in use", func() bool { return h.status().Connected && h.status().Refusal == device.Refusal{} })
	})
	t.Run("doesn't answer the start", func(t *testing.T) {
		h := start(t, setupWith(nil), func(h *harness) { h.pad.silent = true })
		h.until("no answer", kind(h, device.Silent))
		h.pad.set(func(f *fakePad) { f.silent = false })
		h.until("in use", func() bool { return h.status().Connected && h.status().Refusal == device.Refusal{} })
	})
	t.Run("doesn't take the pictures", func(t *testing.T) {
		gone := false
		h := start(t, setupWith(nil), func(h *harness) {
			pad := h.pad
			pad.noTake = true
			h.open = func() (Transport, error) {
				h.mu.Lock()
				defer h.mu.Unlock()
				if gone {
					return nil, ErrNotFound
				}
				return pad.Open()
			}
		})
		h.until("no answer", func() bool { return h.status().PicturesFailed && kind(h, device.Silent)() })
		h.mu.Lock()
		gone = true
		h.mu.Unlock()
		h.until("gone", func() bool { return h.status() == Status{} })
	})
	t.Run("pulled out", func(t *testing.T) {
		h := start(t, setupWith(nil), nil)
		h.until("in use", func() bool { return h.status().Connected })
		n := len(h.all())
		h.pad.set(func(f *fakePad) { f.readErr = fmt.Errorf("reading: %w", device.ErrDisconnected) })
		h.until("gone", func() bool { return len(h.all()) > n })
		if s := h.all()[n]; s.Connected || s.Refusal != (device.Refusal{}) {
			t.Errorf("%+v", s)
		}
	})
}

func (h *harness) all() []Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Status(nil), h.statuses...)
}
