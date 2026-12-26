// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

func TestLockAtLastSet(t *testing.T) {
	for _, path := range []string{"stop", "Swarm II"} {
		for _, release := range []time.Duration{0, 100 * time.Millisecond, time.Hour} {
			t.Run(path+"/"+release.String(), func(t *testing.T) {
				test(t, func(h *harness) {
					cfg := litConfig(t)
					h.lit(cfg)
					h.stored = map[byte]proto.LightPayload{0: storedBlue()}
					var at time.Time
					h.lockHeld = func() bool {
						return !at.IsZero() && time.Since(at) < release
					}
					h.onPoll[2] = func() {
						at = time.Now()
						if path == "Swarm II" {
							h.running[procs.Swarm[0]] = true
							return
						}
						h.cancel()
					}
					h.onPoll[3] = h.cancel
					h.run(cfg)
					elapsed := time.Since(at)
					if path != "Swarm II" && elapsed > 510*time.Millisecond {
						t.Errorf("stop took %v", elapsed)
					}
					start := at.Sub(h.start)
					if release == time.Hour {
						if n := h.framesBetween(start, time.Hour); n != 0 {
							t.Errorf("%d sets during the hold", n)
						}
						return
					}
					h.wantOneRest(start, storedBlue())
					delay := h.setAfter(start) - start
					if release == 0 && delay != restRead {
						t.Errorf("ordinary stop took %v, want %v", delay, restRead)
					}
					if release > 0 && delay < release+lockWait {
						t.Errorf("last set after %v, need at least %v", delay, release+lockWait)
					}
				})
			})
		}
	}
}

func TestRestOfUnlitProfileWaitsForRelease(t *testing.T) {
	test(t, func(h *harness) {
		cfg := litConfig(t)
		h.lit(cfg)
		h.stored = map[byte]proto.LightPayload{2: storedBlue()}
		const start = 4 * time.Second
		const release = start + 300*time.Millisecond
		h.lockHeld = func() bool {
			at := time.Since(h.start)
			return at >= start && at < release
		}
		h.onPoll[2] = func() { h.push(event(proto.ProfileChanged{Profile: 2})) }
		h.onPoll[3] = h.cancel
		h.run(cfg)
		h.wantOneRest(start, storedBlue())
		if at := h.setAfter(start); at < release+lockWait {
			t.Errorf("last set at %v, want at least %v", at, release+lockWait)
		}
	})
}

func TestStopDuringLightingSet(t *testing.T) {
	test(t, func(h *harness) {
		cfg := litConfig(t)
		h.lit(cfg)
		held := false
		h.lockHeld = func() bool { return held }
		h.streamErr = func(n int) error {
			held = true
			h.cancel()
			return nil
		}
		h.run(cfg)
		if len(h.frames) != 1 {
			t.Errorf("finished %d sets, want just the one in progress", len(h.frames))
		}
	})
}

func TestStopDuringReleaseDelay(t *testing.T) {
	test(t, func(h *harness) {
		cfg := litConfig(t)
		h.lit(cfg)
		const release = 3950 * time.Millisecond
		h.lockHeld = func() bool {
			at := time.Since(h.start)
			return at >= 3*time.Second && at < release
		}
		h.onPoll[2] = h.cancel
		h.run(cfg)
		if last := h.frames[len(h.frames)-1].at; last < release+lockWait {
			t.Errorf("last set at %v, want at least %v", last, release+lockWait)
		}
	})
}
