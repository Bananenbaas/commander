// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

const (
	stoppedMsg = "the keyboard stopped answering commands"
	againMsg   = "the keyboard answers commands again"
)

// clockAt is the time of day d after the start of the test, as the log
// writes it.
func (h *harness) clockAt(d time.Duration) string { return h.start.Add(d).Format("15:04:05") }

// wantReads checks when the button table was read, each time at most slack
// later than wanted.
func (h *harness) wantReads(slack time.Duration, want ...time.Duration) {
	h.t.Helper()
	ok := len(h.readAt) == len(want)
	for i := 0; ok && i < len(want); i++ {
		ok = h.readAt[i] >= want[i] && h.readAt[i] <= want[i]+slack
	}
	if !ok {
		h.t.Errorf("button table read at %v, want at %v (up to %v later)", h.readAt, want, slack)
	}
}

// wantNoReplug checks that the status never asked for a replug.
func (h *harness) wantNoReplug() {
	h.t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.statuses {
		if s.Waiting == WaitReplug {
			h.t.Errorf("statuses %+v ask for a replug", h.statuses)
			return
		}
	}
}

// timeoutBetween makes the button table reads from from up to, not including,
// to time out.
func timeoutBetween(from, to time.Duration) func(time.Duration) error {
	return func(at time.Duration) error {
		if at >= from && at < to {
			return semaphore
		}
		return nil
	}
}

// The active profile's button table is read once a minute, the first time a
// minute after notifications were enabled, and a read that answers is not
// logged.
func TestHealthReadsOnceAMinute(t *testing.T) {
	t.Run("an unlit profile", func(t *testing.T) {
		test(t, func(h *harness) {
			h.poll = 10 * time.Second
			h.onPoll[13] = h.cancel
			h.run(testConfig())
			h.want("poll", "open", "notify", "fresh 0",
				"poll", "poll", "poll", "poll", "poll", "read 0",
				"poll", "poll", "poll", "poll", "poll", "poll", "read 0",
				"poll", "poll", "close")
			h.wantReads(0, time.Minute, 2*time.Minute)
			h.wantLogged(0, "answer")
			h.wantNoReplug()
		})
	})
	t.Run("a lit profile", func(t *testing.T) {
		test(t, func(h *harness) {
			cfg := litConfig(t)
			h.lit(cfg)
			h.poll = 10 * time.Second
			h.onPoll[13] = h.cancel
			h.run(cfg)
			h.wantReads(100*time.Millisecond, time.Minute, 2*time.Minute)
			if n := h.framesBetween(time.Minute, 2*time.Minute); n < 1100 {
				h.t.Errorf("%d lighting sets in the second minute, want about 1200", n)
			}
			h.wantLogged(0, "answer")
			h.wantNoReplug()
		})
	})
	t.Run("the profile that is active", func(t *testing.T) {
		test(t, func(h *harness) {
			h.poll = 10 * time.Second
			h.running[game] = true
			h.onPoll[7] = h.cancel
			h.run(withGames(testConfig()))
			h.want("poll", "open", "notify", "fresh 2",
				"poll", "poll", "poll", "poll", "poll", "read 2",
				"poll", "poll", "close")
		})
	})
}

// One read that times out is tried again 10 s later; when that one answers,
// nothing is logged or reported and the next read comes a minute after it.
func TestHealthOneTimeoutIsNotReported(t *testing.T) {
	test(t, func(h *harness) {
		h.poll = 10 * time.Second
		h.readErr = timeoutBetween(time.Minute, 65*time.Second)
		h.onPoll[14] = h.cancel
		tracedRun(h)
		h.wantReads(0, 60*time.Second, 70*time.Second, 130*time.Second)
		h.wantLogged(0, "answer")
		h.wantLogged(0, "trace dump")
		h.wantNoReplug()
	})
}

// Two reads in a row that time out are logged once, with the trace, and the
// status asks for a replug; the keyboard stays open. The reads go on once a
// minute without a word, touches do not end the status, and a read that
// answers does.
func TestHealthTwoTimeoutsAskForAReplug(t *testing.T) {
	test(t, func(h *harness) {
		h.poll = 10 * time.Second
		h.readErr = timeoutBetween(2*time.Minute, 5*time.Minute)
		h.onPoll[20] = func() { h.push(tap(3)...) }
		h.onPoll[32] = h.cancel
		tracedRun(h)
		h.wantReads(0, 60*time.Second, 120*time.Second, 130*time.Second, 190*time.Second, 250*time.Second, 310*time.Second)
		want := fmt.Sprintf("the keyboard stopped answering commands between %s and %s (1 read answered since it was opened); "+
			"lighting and typing may go on, but profile switches and the mixer will not: unplug it and plug it back in",
			h.clockAt(time.Minute), h.clockAt(2*time.Minute))
		if got := h.logged(stoppedMsg); !slices.Equal(got, []string{want, "trace dump: " + stoppedMsg}) {
			h.t.Errorf("logged\n got %q\nwant %q and the trace", got, want)
		}
		h.wantLogged(1, againMsg)
		h.mu.Lock()
		defer h.mu.Unlock()
		if n := strings.Count(strings.Join(h.log, " "), "open"); n != 1 {
			h.t.Errorf("the keyboard was opened %d times, want once: %q", n, h.log)
		}
		if !slices.Contains(h.log, "down A") {
			h.t.Errorf("the tap while the keyboard did not answer was not carried out: %q", h.log)
		}
		wantStatuses(h, &h.statuses, Status{Profile: -1, Waiting: "keyboard"}, Status{Profile: 0},
			Status{Profile: -1, Waiting: WaitReplug}, Status{Profile: 0})
		for i, m := range h.msgs {
			if m == againMsg && i < slices.Index(h.msgs, want) {
				h.t.Errorf("%q logged before the keyboard stopped answering", againMsg)
			}
		}
	})
}

// A keyboard that stops answering a second time since it was opened is
// logged again.
func TestHealthReportsEveryTimeTheKeyboardStops(t *testing.T) {
	test(t, func(h *harness) {
		h.poll = 10 * time.Second
		first, second := timeoutBetween(60*time.Second, 100*time.Second), timeoutBetween(180*time.Second, 300*time.Second)
		h.readErr = func(at time.Duration) error { return errors.Join(first(at), second(at)) }
		h.onPoll[32] = h.cancel
		tracedRun(h)
		h.wantReads(0, 60*time.Second, 70*time.Second, 130*time.Second, 190*time.Second, 200*time.Second, 260*time.Second, 320*time.Second)
		h.wantLogged(1, stoppedMsg, "between "+h.clockAt(0)+" and "+h.clockAt(time.Minute), "(0 reads answered")
		h.wantLogged(1, stoppedMsg, "between "+h.clockAt(130*time.Second)+" and "+h.clockAt(190*time.Second), "(1 read answered")
		h.wantLogged(2, againMsg)
	})
}

// While a lock key is held, and for a quarter of a second after, the table is
// not read; it is once the key is released.
func TestHealthWaitsForAHeldLockKey(t *testing.T) {
	test(t, func(h *harness) {
		h.poll = 10 * time.Second
		h.lockHeld = func() bool {
			at := time.Since(h.start)
			return at >= 55*time.Second && at < 75*time.Second
		}
		h.onPoll[14] = h.cancel
		h.run(testConfig())
		h.wantReads(500*time.Millisecond, 75*time.Second, 135*time.Second)
		h.wantNoReplug()
	})
}

// The second read waits for a held lock key too.
func TestHealthRetryWaitsForAHeldLockKey(t *testing.T) {
	test(t, func(h *harness) {
		h.poll = 10 * time.Second
		h.readErr = timeoutBetween(time.Minute, 65*time.Second)
		h.lockHeld = func() bool {
			at := time.Since(h.start)
			return at >= 65*time.Second && at < 80*time.Second
		}
		h.onPoll[9] = h.cancel
		h.run(testConfig())
		h.wantReads(500*time.Millisecond, 60*time.Second, 80*time.Second)
		h.wantNoReplug()
	})
}

// A read that fails because the keyboard is gone closes the keyboard, as any
// such error does; the next poll opens it again and the minute starts anew.
func TestHealthReadOfAKeyboardThatIsGone(t *testing.T) {
	test(t, func(h *harness) {
		h.poll = 10 * time.Second
		h.readErr = func(at time.Duration) error {
			if at == time.Minute {
				return fmt.Errorf("%w: selecting table", device.ErrDisconnected)
			}
			return nil
		}
		h.onPoll[13] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0",
			"poll", "poll", "poll", "poll", "poll", "read 0", "close",
			"poll", "open", "notify", "fresh 0",
			"poll", "poll", "poll", "poll", "poll", "read 0",
			"poll", "poll", "close")
		h.wantLogged(0, stoppedMsg)
		h.wantLogged(1, "reading the buttons of profile 0", "opening the keyboard again")
		h.wantNoReplug()
	})
}

// An answer that is not the table is neither a timeout nor a keyboard that is
// gone: it is logged once and the next read comes a minute later.
func TestHealthOtherReadErrors(t *testing.T) {
	test(t, func(h *harness) {
		h.poll = 10 * time.Second
		h.readErr = func(time.Duration) error { return errors.New("ready reply 05 00, want 05 01") }
		h.onPoll[19] = h.cancel
		h.run(testConfig())
		h.wantReads(0, 60*time.Second, 120*time.Second, 180*time.Second)
		h.wantLogged(1, "ready reply 05 00")
		h.wantLogged(0, stoppedMsg)
		h.wantNoReplug()
	})
}
