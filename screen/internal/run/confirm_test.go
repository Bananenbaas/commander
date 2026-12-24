// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

const confirmPos = 12 // a tap of A that needs the finger to stay down

// confirmConfig is testConfig with a tap button of A at position 12 of
// profile 0 that fires after d.
func confirmConfig(d time.Duration) *layout.Config {
	cfg := testConfig()
	for i := range cfg.Profiles {
		if cfg.Profiles[i].Number == 0 {
			b := tapButton(confirmPos, chord(action.A))
			b.Confirm = d
			cfg.Profiles[i].Buttons = append(cfg.Profiles[i].Buttons, b)
		}
	}
	return cfg
}

func (h *harness) wantFiredOnce() {
	h.t.Helper()
	h.want("poll", "open", "notify", "fresh 0", "down A", "up A", "poll", "close")
	if len(h.downAt) != 1 || h.downAt[0] < time.Second || h.downAt[0] > time.Second+readTimeout {
		h.t.Errorf("fired at %v, want once from 1s to %v", h.downAt, time.Second+readTimeout)
	}
}

func TestConfirmReleasedTooSoonDoesNothing(t *testing.T) {
	test(t, func(h *harness) {
		h.scripts = [][]item{{touch(confirmPos, true), idleFor(500 * time.Millisecond), touch(confirmPos, false)}}
		h.onPoll[1] = h.cancel
		h.run(confirmConfig(time.Second))
		h.want("poll", "open", "notify", "fresh 0", "poll", "close")
	})
}

func TestConfirmFiresOnceWhileHeld(t *testing.T) {
	test(t, func(h *harness) {
		h.scripts = [][]item{{touch(confirmPos, true), idleFor(1500 * time.Millisecond), touch(confirmPos, false)}}
		h.onPoll[1] = h.cancel
		h.run(confirmConfig(time.Second))
		h.wantFiredOnce()
	})
}

func TestConfirmRestartsOnEveryTouch(t *testing.T) {
	test(t, func(h *harness) {
		// The release of the first touch is lost: it fired, and the next
		// touch must fire again after its own full wait.
		h.scripts = [][]item{{
			touch(confirmPos, true), idleFor(1500 * time.Millisecond),
			touch(confirmPos, true), idleFor(1500 * time.Millisecond),
		}}
		h.onPoll[2] = h.cancel
		h.run(confirmConfig(time.Second))
		h.want("poll", "open", "notify", "fresh 0", "down A", "up A", "poll", "down A", "up A", "poll", "close")
		if len(h.downAt) != 2 || h.downAt[1] < 2500*time.Millisecond || h.downAt[1] > 2500*time.Millisecond+readTimeout {
			h.t.Errorf("fired at %v, want the second from 2.5s", h.downAt)
		}
	})
	test(t, func(h *harness) {
		// Unfired and unreleased, then touched again 0.3 s later: the wait
		// starts over from the second touch.
		h.scripts = [][]item{{
			touch(confirmPos, true), idleFor(300 * time.Millisecond),
			touch(confirmPos, true), idleFor(1500 * time.Millisecond),
		}}
		h.onPoll[1] = h.cancel
		h.run(confirmConfig(time.Second))
		if len(h.downAt) != 1 || h.downAt[0] < 1300*time.Millisecond || h.downAt[0] > 1300*time.Millisecond+readTimeout {
			h.t.Errorf("fired at %v, want once from 1.3s", h.downAt)
		}
	})
}

func TestConfirmFiresWithoutOtherInput(t *testing.T) {
	test(t, func(h *harness) {
		// No release at all: the loop's own wake-ups find the deadline.
		h.scripts = [][]item{{touch(confirmPos, true)}}
		h.onPoll[1] = h.cancel
		h.run(confirmConfig(time.Second))
		h.wantFiredOnce()
		if h.maxWait > readTimeout {
			h.t.Errorf("NextEvent waited up to %v", h.maxWait)
		}
	})
}

func TestConfirmIsCanceled(t *testing.T) {
	for _, c := range []struct {
		name    string
		input   []item
		confirm time.Duration
		setup   func(h *harness)
		want    []string // programs launched
	}{
		{"profile change", script(touch(confirmPos, true), idleFor(500*time.Millisecond),
			event(proto.ProfileChanged{Profile: 0}), idleFor(time.Second)), time.Second, nil, nil},
		{"touch elsewhere", script(touch(confirmPos, true), idleFor(300*time.Millisecond),
			touch(7, true), idleFor(time.Second)), time.Second, nil, []string{"launch tool"}},
		{"keyboard error", script(touch(confirmPos, true), idleFor(500*time.Millisecond),
			failure(device.ErrDisconnected)), time.Second, nil, nil},
		{"swarm", script(touch(confirmPos, true), idleFor(3500*time.Millisecond)), 3 * time.Second,
			func(h *harness) { h.onPoll[1] = func() { h.running[procs.Swarm[0]] = true } }, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			test(t, func(h *harness) {
				h.scripts = [][]item{c.input}
				h.onPoll[1] = h.cancel
				if c.setup != nil {
					c.setup(h)
					h.onPoll[2] = h.cancel
				}
				h.run(confirmConfig(c.confirm))
				var launched []string
				for _, s := range h.log {
					if strings.HasPrefix(s, "down ") {
						h.t.Errorf("a key was pressed: %q", h.log)
					}
					if strings.HasPrefix(s, "launch ") {
						launched = append(launched, s)
					}
				}
				if !slices.Equal(launched, c.want) {
					h.t.Errorf("launched %q, want %q", launched, c.want)
				}
			})
		})
	}
}

func TestConfirmFlipsTheStateWhenConfirmed(t *testing.T) {
	for _, hold := range []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond} {
		test(t, func(h *harness) {
			cfg := litConfig(t)
			for pi := range cfg.Profiles {
				for bi := range cfg.Profiles[pi].Buttons {
					if b := &cfg.Profiles[pi].Buttons[bi]; b.Position == 11 {
						b.Confirm = time.Second
					}
				}
			}
			h.lit(cfg)
			h.scripts = [][]item{{touch(11, true), idleFor(hold), touch(11, false)}}
			h.onPoll[2] = h.cancel
			h.run(cfg)
			wantOn := hold < time.Second // gear flips off only once confirmed
			if got := h.gearAt(3900 * time.Millisecond); got != wantOn {
				h.t.Errorf("held %v: gear on = %v, want %v", hold, got, wantOn)
			}
		})
	}
}

func TestConfirmReleasedWhileTheLoopWasBusyDoesNothing(t *testing.T) {
	for name, waiting := range map[string][]item{
		"released":                 script(touch(confirmPos, false)),
		"other reports before":     script(event(proto.Brightness{Percent: 50}), touch(confirmPos, false)),
		"released, touched again":  script(touch(confirmPos, false), touch(confirmPos, true), touch(confirmPos, false)),
		"released, another button": script(touch(confirmPos, false), touch(5, false)),
		"keyboard error":           script(failure(device.ErrDisconnected)),
	} {
		t.Run(name, func(t *testing.T) {
			test(t, func(h *harness) {
				h.scripts = [][]item{{touch(confirmPos, true)}}
				h.poll = 500 * time.Millisecond
				h.onPoll[1] = func() {
					h.push(waiting...)
					time.Sleep(time.Second)
				}
				h.onPoll[3] = h.cancel
				h.run(confirmConfig(time.Second))
				if len(h.downAt) != 0 {
					h.t.Errorf("fired at %v for a button released before its Confirm was over", h.downAt)
				}
			})
		})
	}
}

type reportKB struct {
	*fakeKB
	reports *waitingReports
}

func (k reportKB) NextEvent(timeout time.Duration) (any, error) {
	return keyboard.New(k.reports).NextEvent(timeout)
}

type waitingReports struct {
	device.Fake
	waiting [][]byte
	until   time.Time
}

func (w *waitingReports) ReadInput(timeout time.Duration) ([]byte, error) {
	const each = 20 * time.Microsecond
	switch {
	case len(w.waiting) > 0:
		time.Sleep(each)
		r := w.waiting[0]
		w.waiting = w.waiting[1:]
		return r, nil
	case time.Now().Before(w.until):
		time.Sleep(each)
		return fnReport(), nil
	}
	time.Sleep(timeout)
	return nil, device.ErrTimeout
}

func fnReport() []byte { return []byte{0x03, 0x00, 0xfa, 0x01, 0x00, 0x00, 0x00, 0x00} }

func touchReport(pos byte, down byte) []byte {
	return []byte{0x33, 0x01, pos, proto.TypeApp, 0x00, 0x00, 0x00, down}
}

func TestConfirmWaitsForEveryReportThatWasWaiting(t *testing.T) {
	for name, tt := range map[string]struct {
		waiting [][]byte
		flood   time.Duration
		fires   int
	}{
		"a release after hundreds of unknown reports": {waiting: append(slices.Repeat([][]byte{fnReport()}, 600), touchReport(confirmPos, 0))},
		"only hundreds of unknown reports":            {waiting: slices.Repeat([][]byte{fnReport()}, 600), fires: 1},
		"unknown reports without an end":              {flood: 1500 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			test(t, func(h *harness) {
				reports := &waitingReports{waiting: [][]byte{touchReport(confirmPos, 1)}}
				h.poll = 500 * time.Millisecond
				h.onPoll[1] = func() {
					reports.waiting = tt.waiting
					time.Sleep(time.Second)
					reports.until = time.Now().Add(tt.flood)
				}
				h.onPoll[8] = h.cancel
				d := h.deps()
				d.Open = func() (Keyboard, error) {
					if _, err := h.open(); err != nil {
						return nil, err
					}
					return reportKB{h.kb, reports}, nil
				}
				if err := Run(h.ctx, confirmConfig(time.Second), d); err != nil {
					t.Fatal(err)
				}
				if len(h.downAt) != tt.fires {
					t.Errorf("fired at %v, want %d times", h.downAt, tt.fires)
				}
				for i := 3; i < len(h.pollTimes); i++ {
					if d := h.pollTimes[i] - h.pollTimes[i-1]; d > h.poll+2*readTimeout {
						t.Errorf("%v between two polls", d)
					}
				}
			})
		})
	}
}
