// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"fmt"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The error Windows gives when the keyboard does not take the selector write
// counts as a read that timed out, as the logs of 2026-12-01 needed: two in a
// row are logged with the trace and the status asks for a replug.
func TestHealthCountsTheWindowsSemaphoreTimeout(t *testing.T) {
	sem := fmt.Errorf("keyboard: selecting table: device: set feature report 0x05: %w", windows.ERROR_SEM_TIMEOUT)
	test(t, func(h *harness) {
		h.poll = 10 * time.Second
		h.readErr = func(at time.Duration) error {
			if at >= time.Minute {
				return sem
			}
			return nil
		}
		h.onPoll[9] = h.cancel
		tracedRun(h)
		h.wantReads(0, 60*time.Second, 70*time.Second)
		h.wantLogged(1, stoppedMsg, "between "+h.clockAt(0)+" and "+h.clockAt(time.Minute))
		h.wantLogged(0, "checking that the keyboard answers commands")
		h.mu.Lock()
		defer h.mu.Unlock()
		replug := false
		for _, s := range h.statuses {
			replug = replug || s.Waiting == WaitReplug
		}
		if !replug {
			t.Errorf("statuses %+v never ask for a replug", h.statuses)
		}
	})
}
