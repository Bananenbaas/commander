// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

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
