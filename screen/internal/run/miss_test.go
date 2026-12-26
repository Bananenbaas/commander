// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func TestHistoryOnMissAfterRecovery(t *testing.T) {
	test(t, func(h *harness) {
		cfg := litConfig(t)
		h.lit(cfg)
		d := h.deps()
		d.Trace = device.NewTrace(h.logf)
		const start = 3 * time.Second
		gaps := []time.Duration{0, time.Second, time.Minute, 10 * time.Minute, 11 * time.Minute}
		h.streamErr = func(n int) error {
			if len(gaps) > 0 && time.Since(h.start) >= start+gaps[0] {
				gaps = gaps[1:]
				return device.ErrTimeout
			}
			return nil
		}
		h.onPoll[12] = h.cancel
		d.Poll = time.Minute
		if err := Run(h.ctx, cfg, d); err != nil {
			t.Fatal(err)
		}
		h.wantLogged(2, "history: missed lighting answer")
		h.wantLogged(1, "trace: a lighting set was not acknowledged in full")
	})
}
