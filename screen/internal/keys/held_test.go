// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

const (
	testLShift = 0xA0
	testRCtrl  = 0xA3
	testLWin   = 0x5B
)

type heldRig struct {
	t      *testing.T
	h      *Held
	now    time.Time
	down   map[uint16]bool
	asked  map[uint16]bool
	higher bool
	lines  []string
}

func newHeldRig(t *testing.T) *heldRig {
	r := &heldRig{t: t, now: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC), down: map[uint16]bool{}, asked: map[uint16]bool{}}
	r.h = NewHeld(
		func(f string, a ...any) { r.lines = append(r.lines, fmt.Sprintf(f, a...)) },
		func() time.Time { return r.now },
		func(vk uint16) bool { r.asked[vk] = true; return r.down[vk] },
		func() bool { return r.higher },
	)
	r.h.Reading(true)
	r.h.Look()
	return r
}

func (r *heldRig) pass(d time.Duration) {
	for ; d >= time.Second; d -= time.Second {
		r.now = r.now.Add(time.Second)
		r.h.Look()
	}
	r.now = r.now.Add(d)
}

func (r *heldRig) kb7(k action.Key, down bool) {
	r.h.Key(Event{Key: k, Down: down, At: r.now})
}

func (r *heldRig) press(k action.Key, vk uint16) {
	r.kb7(k, true)
	r.down[vk] = true
}

func (r *heldRig) release(k action.Key, vk uint16) {
	r.kb7(k, false)
	r.down[vk] = false
}

func (r *heldRig) want(lines ...string) {
	r.t.Helper()
	if !slices.Equal(r.lines, lines) {
		r.t.Fatalf("log:\n%s\nwant:\n%s", strings.Join(r.lines, "\n"), strings.Join(lines, "\n"))
	}
	r.lines = nil
}

func TestHistoryGetsOnlyThePressTime(t *testing.T) {
	for _, key := range heldKeys {
		t.Run(key.name, func(t *testing.T) {
			r := newHeldRig(t)
			var got []time.Time
			r.h.OnHold(func(press time.Time) {
				r.h.Reading(false)
				got = append(got, press)
			})
			r.pass(500 * time.Millisecond)
			press := r.now
			r.press(key.key, key.vk)
			r.pass(key.long + 2*time.Second)
			r.release(key.key, key.vk)
			r.pass(5 * time.Second)
			if key.function {
				if len(got) != 0 {
					t.Errorf("history of the KB7 for %s: %v", key.name, got)
				}
				return
			}
			if !slices.Equal(got, []time.Time{press}) {
				t.Errorf("history for %v, want just %v", got, press)
			}
		})
	}
}

func TestHeldWindowsKeyIsLoggedOnceAndOnRelease(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(9 * time.Second)
	r.want()
	r.pass(30 * time.Second)
	r.want("the left Windows key has been down for 10s according to Windows; the KB7 reported the press 10s ago and no release since")
	r.pass(500 * time.Millisecond)
	r.release(action.LWin, testLWin)
	r.pass(10 * time.Second)
	r.want("the left Windows key is up again according to Windows, after 40.5s; the KB7 reported the release 4s ago; the last press came from the KB7 43.5s ago")
}

func TestHeldKeyReleasedInTimeIsNotLogged(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(5 * time.Second)
	r.release(action.LWin, testLWin)
	r.pass(time.Minute)
	r.want()
}

func TestHeldShiftMayStayDownForLong(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LShift, testLShift)
	r.pass(119 * time.Second)
	r.want()
	r.pass(time.Second)
	r.want("the left Shift key has been down for 2m0s according to Windows; the KB7 reported the press 2m0s ago and no release since")
}

func TestHeldTellsALostRelease(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(200 * time.Millisecond)
	r.kb7(action.LWin, false)
	r.pass(20 * time.Second)
	r.want("the left Windows key has been down for 10.2s according to Windows; the KB7 reported the release 10s ago; the last press came from the KB7 10.2s ago")
}

func TestHeldWithoutAReportOfTheKB7(t *testing.T) {
	r := newHeldRig(t)
	r.pass(20 * time.Second)
	r.down[testRCtrl] = true
	r.pass(2*time.Minute + time.Second)
	r.want("the right Ctrl key has been down for 2m0s according to Windows; the KB7 hasn't reported this key in the last 2m21s; Commander saw no press of it")

	r = newHeldRig(t)
	r.kb7(action.LWin, true)
	r.h.Reading(false)
	r.down[testLWin] = true
	r.pass(11 * time.Second)
	r.want("the left Windows key has been down for 10s according to Windows; Commander isn't reading the KB7's keys; Commander saw no press of it")
}

func TestHeldCountsEveryPressOnItsOwn(t *testing.T) {
	r := newHeldRig(t)
	for range 300 {
		r.press(action.LShift, testLShift)
		r.pass(time.Second)
		r.kb7(action.LShift, false)
	}
	r.want()
}

func TestHeldDoesNotTakeAnOldReportForTheStart(t *testing.T) {
	r := newHeldRig(t)
	r.kb7(action.LShift, true)
	r.pass(time.Hour)
	r.down[testLShift] = true
	r.pass(time.Minute)
	r.want()
}

func TestHeldKeyPressedAgainBetweenTwoLooks(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(10 * time.Second)
	r.lines = nil
	r.down[testLWin] = false
	r.pass(time.Second)
	r.press(action.LWin, testLWin)
	r.pass(9 * time.Second)
	if len(r.lines) != 1 || !strings.Contains(r.lines[0], "up again according to Windows, after 11s") {
		t.Fatalf("log %q, want the one release", r.lines)
	}
}

func TestHeldNamesTheLastWorkOnTheKB7(t *testing.T) {
	const line = "the left Windows key has been down for 10s according to Windows; the KB7 reported the press 10s ago and no release since; last on the KB7: "
	r := newHeldRig(t)
	done := r.h.Doing("switching to profile 2")
	r.pass(400 * time.Millisecond)
	done()
	r.pass(300 * time.Millisecond)
	r.press(action.LWin, testLWin)
	r.pass(10 * time.Second)
	r.want(line + "switching to profile 2, finished 10.3s ago after 400ms")

	r = newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(time.Second)
	r.h.Doing("save to the KB7")
	r.pass(9 * time.Second)
	r.want(line + "save to the KB7, started 9s ago and not finished")

	r = newHeldRig(t)
	r.h.Doing("profile 3 chosen on the keyboard")()
	r.press(action.LWin, testLWin)
	r.pass(10 * time.Second)
	r.want(line + "profile 3 chosen on the keyboard, 10s ago")
}

func TestHeldOlderWorkDoesNotEndTheNewer(t *testing.T) {
	r := newHeldRig(t)
	first := r.h.Doing("switching to profile 1")
	r.h.Doing("save to the KB7")
	first()
	r.press(action.LWin, testLWin)
	r.pass(10 * time.Second)
	if len(r.lines) != 1 || !strings.HasSuffix(r.lines[0], "save to the KB7, started 10s ago and not finished") {
		t.Fatalf("log %q", r.lines)
	}
}

func TestWindowsLockedWhileTheWindowsKeyIsHeld(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(200 * time.Millisecond)
	r.kb7(action.LWin, false)
	r.pass(4 * time.Second)
	r.down[testLWin] = false
	r.pass(time.Second)
	r.h.Locked(true)
	r.want("Windows was locked while the left Windows key had been down for 4.2s according to Windows; the KB7 reported the release 5s ago; the last press came from the KB7 5.2s ago")
	r.h.Locked(false)
	r.pass(time.Minute)
	r.want()
}

func TestWindowsLockedWithANormalShortcut(t *testing.T) {
	r := newHeldRig(t)
	r.pass(500 * time.Millisecond)
	r.press(action.LWin, testLWin)
	r.pass(1500 * time.Millisecond)
	r.down[testLWin] = false
	r.pass(time.Second)
	r.h.Locked(true)
	r.want()
}

func TestWindowsLockedAfterTheWindowsKeyWasReleased(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(5 * time.Second)
	r.release(action.LWin, testLWin)
	r.pass(time.Second)
	r.h.Locked(true)
	r.want()
}

func TestWindowsLockedWithAnotherKeyHeld(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LShift, testLShift)
	r.pass(time.Minute)
	r.h.Locked(true)
	r.want()
}

func TestTheLockForgetsWhatTheKB7Reported(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(time.Second)
	r.h.Locked(true)
	r.down[testLWin] = false
	r.pass(time.Minute)
	r.h.Locked(false)
	r.pass(5 * time.Second)
	r.down[testLWin] = true
	r.pass(11 * time.Second)
	r.want("the left Windows key has been down for 10s according to Windows; the KB7 hasn't reported this key in the last 16s; Commander saw no press of it")
}

func TestHeldStartsOverAfterAPause(t *testing.T) {
	r := newHeldRig(t)
	r.press(action.LWin, testLWin)
	r.pass(5 * time.Second)
	r.now = r.now.Add(time.Hour)
	r.h.Locked(true)
	r.want()
	r.h.Look()
	r.pass(9 * time.Second)
	r.want()
}

func TestHeldKeepsNothingOfOtherKeys(t *testing.T) {
	r := newHeldRig(t)
	allowed := []action.Key{action.LWin, action.RWin, action.LCtrl, action.RCtrl, action.LAlt, action.RAlt, action.LShift, action.RShift}
	for k := action.F13; k <= action.F24; k++ {
		allowed = append(allowed, k)
	}
	before := fmt.Sprintf("%+v", r.h)
	others := 0
	for k := range action.Key(0x1000) {
		if slices.Contains(allowed, k) {
			continue
		}
		others++
		for _, from := range []source{{}, sourceOf(1, "VID_2DC8&PID_5204"), sourceOf(2, ""), sourceOf(0, "")} {
			for _, down := range []bool{true, false, true} {
				r.h.Key(Event{Key: k, Down: down, At: r.now, from: from})
				if after := fmt.Sprintf("%+v", r.h); after != before {
					t.Fatalf("key %#x from %v left something behind:\n%s\nbefore:\n%s", k, from, after, before)
				}
			}
		}
	}
	if others != 0x1000-len(allowed) {
		t.Fatalf("%d other keys tried", others)
	}
	r.pass(time.Hour)
	r.want()
}

func TestHeldAsksWindowsForItsOwnKeysOnly(t *testing.T) {
	r := newHeldRig(t)
	r.pass(time.Minute)
	var asked []int
	for vk := range r.asked {
		asked = append(asked, int(vk))
	}
	slices.Sort(asked)
	if want := []int{0x5B, 0x5C, 0x7C, 0x7D, 0x7E, 0x7F, 0x80, 0x81, 0x82, 0x83, 0x84, 0x85, 0x86, 0x87, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5}; !slices.Equal(asked, want) {
		t.Fatalf("asked for %#x, want %#x", asked, want)
	}
}

func TestHeldNamesEveryKey(t *testing.T) {
	names := map[action.Key]string{
		action.LWin: "left Windows", action.RWin: "right Windows", action.LCtrl: "left Ctrl", action.RCtrl: "right Ctrl",
		action.LAlt: "left Alt", action.RAlt: "right Alt", action.LShift: "left Shift", action.RShift: "right Shift",
	}
	vks := map[action.Key]uint16{
		action.LWin: 0x5B, action.RWin: 0x5C, action.LShift: 0xA0, action.RShift: 0xA1,
		action.LCtrl: 0xA2, action.RCtrl: 0xA3, action.LAlt: 0xA4, action.RAlt: 0xA5,
	}
	for k, name := range names {
		r := newHeldRig(t)
		r.press(k, vks[k])
		r.pass(3 * time.Minute)
		if len(r.lines) != 1 || !strings.HasPrefix(r.lines[0], "the "+name+" key has been down") || !strings.Contains(r.lines[0], "no release since") {
			t.Errorf("%s: log %q", name, r.lines)
		}
	}
}

func TestNoHeldDoesNothing(t *testing.T) {
	var h *Held
	h.Reading(true)
	h.Key(Event{Key: action.LWin, Down: true})
	h.Doing("save to the KB7")()
	h.Locked(true)
	h.Look()
}

func TestHeldWatchLooksOnlyWhenAsked(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	looked := make(chan struct{}, 1)
	asked := 0
	h := NewHeld(t.Logf, time.Now, func(uint16) bool {
		if asked < 3 {
			t.Error("a look while it was off")
		}
		select {
		case looked <- struct{}{}:
		default:
		}
		return false
	}, func() bool { return false })
	over := make(chan struct{})
	go func() {
		defer close(over)
		h.Watch(ctx, time.Millisecond, func() bool { asked++; return asked >= 3 })
	}()
	for _, c := range []<-chan struct{}{looked, over} {
		select {
		case <-c:
		case <-time.After(5 * time.Second):
			t.Fatal("the watch neither looked nor ended")
		}
		stop()
	}
}

func TestDeliverReachesTheWatcherWithAFullChannel(t *testing.T) {
	out := make(chan Event, 1)
	var seen []Event
	for _, down := range []bool{true, false} {
		deliver(out, func(ev Event) { seen = append(seen, ev) }, Event{Key: action.LWin, Down: down})
	}
	if len(seen) != 2 || seen[1].Down || len(out) != 1 {
		t.Fatalf("seen %v, %d in the channel", seen, len(out))
	}
	deliver(out, nil, Event{Key: action.LWin})
}

func (r *heldRig) mouse(k action.Key, down bool) {
	r.h.Key(Event{Key: k, Down: down, At: r.now, from: sourceOf(7, `\\?\HID#VID_046D&PID_C539&MI_01#a`)})
}

func TestFunctionKeyThatStaysDown(t *testing.T) {
	r := newHeldRig(t)
	r.pass(500 * time.Millisecond)
	r.mouse(action.F13, true)
	r.down[0x7C] = true
	r.pass(59 * time.Second)
	r.want()
	r.pass(2 * time.Second)
	r.want("the F13 key has been down for 1m0s according to Windows; another keyboard (USB 046d:c539) reported the press 1m1s ago and no release since")
	r.mouse(action.F13, false)
	r.down[0x7C] = false
	r.pass(4 * time.Second)
	r.want("the F13 key is up again according to Windows, after 1m1s; another keyboard (USB 046d:c539) reported the release 4s ago")
}

func TestFunctionKeyWhoseReleaseWindowsMissed(t *testing.T) {
	r := newHeldRig(t)
	r.mouse(action.F13, true)
	r.down[0x7C] = true
	r.pass(5 * time.Second)
	r.mouse(action.F13, false)
	r.pass(2 * time.Second)
	r.want()
	r.pass(time.Second)
	r.want("the F13 key has been down for 7s according to Windows; another keyboard (USB 046d:c539) reported the release 3s ago")
	r.pass(time.Minute)
	r.want()
}

func TestFunctionKeyPressedAgain(t *testing.T) {
	r := newHeldRig(t)
	for range 20 {
		r.mouse(action.F13, true)
		r.down[0x7C] = true
		r.pass(9 * time.Second)
		r.mouse(action.F13, false)
		r.down[0x7C] = false
		r.pass(time.Second)
	}
	r.want()
}

func TestFunctionKeyWithoutAReport(t *testing.T) {
	r := newHeldRig(t)
	r.down[0x87] = true
	r.pass(61 * time.Second)
	r.want("the F24 key has been down for 1m0s according to Windows; Commander saw no press of it")
	r.h.Reading(false)
	r.down[0x87] = false
	r.pass(4 * time.Second)
	r.want("the F24 key is up again according to Windows, after 1m1s; Commander isn't reading keys")
}
