// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

func TestHeldThroughHigherWindow(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(4 * time.Second)
	r.higher = true
	clear(r.asked)
	r.down[testLWin] = false
	r.down[testLShift] = true
	r.pass(2 * time.Minute)
	r.want()
	if len(r.asked) != 0 {
		t.Fatalf("asked for keys %v", r.asked)
	}
	r.higher = false
	r.down[testLWin] = true
	r.down[testLShift] = false
	r.pass(time.Second)
	r.want("the left Windows key has been down for 2m5s according to Windows; the KB7 reported the press 2m5s ago and no release since; a program run as administrator was in front until 1s ago, so Commander may have missed keys")
	r.down[testLWin] = false
	r.pass(4 * time.Second)
	r.want("the left Windows key is up again according to Windows, after 2m6s; the KB7 reported the press 2m9s ago and no release since; a program run as administrator was in front until 5s ago, so Commander may have missed keys")
}

func TestHigherWindowBeforeTheHold(t *testing.T) {
	const line = "the left Windows key has been down for 10s according to Windows; the KB7 reported the press 10s ago and no release since"
	for _, age := range []time.Duration{time.Minute, time.Minute + time.Second} {
		r := newHeldRig(t)
		r.higher = true
		r.pass(time.Second)
		r.higher = false
		r.pass(age)
		r.press(action.LWin, testLWin)
		r.pass(10 * time.Second)
		if age == time.Minute {
			r.want(line + "; a program run as administrator was in front until 1m10s ago, so Commander may have missed keys")
		} else {
			r.want(line)
		}
	}
}

func TestHigherWindowAfterTheRelease(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(10 * time.Second)
	r.lines = nil
	r.release(action.LWin, testLWin)
	r.pass(time.Second)
	r.higher = true
	r.pass(4 * time.Second)
	r.want()
	r.higher = false
	r.pass(time.Second)
	r.want("the left Windows key is up again according to Windows, after 11s; the KB7 reported the release 6s ago; the last press came from the KB7 16s ago")
}

func TestLockedWithHigherWindowInFront(t *testing.T) {
	r := newHeldRig(t)
	r.h.Doing("save to the KB7")()
	r.press(action.LWin, testLWin)
	r.pass(time.Second)
	r.send(sourceOf(0, ""), true)
	r.pass(2 * time.Second)
	r.higher = true
	r.pass(4 * time.Second)
	r.h.Locked(true)
	r.want("Windows was locked while the left Windows key had been down for 3s according to Windows; the KB7 reported the press 7s ago and no release since; the last press came from a program, not a keyboard, 6s ago; a program run as administrator is in front now, so Commander may have missed keys; last on the KB7: save to the KB7, 7s ago")
}
