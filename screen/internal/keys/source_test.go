// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

func TestSourceOf(t *testing.T) {
	for _, c := range []struct {
		device     uintptr
		name, want string
	}{
		{0, "", "a program, not a keyboard"},
		{1, "HID#Vid_10F5&Pid_5038&MI_00", "the KB7"},
		{2, "HID#VID_2DC8&PID_5204#private", "another keyboard (USB 2dc8:5204)"},
		{3, "hid#vid_046d&pid_C31C", "another keyboard (USB 046d:c31c)"},
		{4, "ACPI#keyboard", "another keyboard"},
		{5, "", "another keyboard"},
		{6, "VID_1234&PID_yyyy", "another keyboard"},
		{7, "VID_1234&PID_56789", "another keyboard"},
	} {
		if got := sourceOf(c.device, c.name).String(); got != c.want {
			t.Errorf("%q: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDeliverOnlyTheKB7ToTheChannel(t *testing.T) {
	out := make(chan Event, 8)
	var seen []Event
	for _, from := range []source{sourceOf(0, ""), sourceOf(2, ""), sourceOf(1, "VID_10F5&PID_5038")} {
		for _, k := range []action.Key{action.LWin, action.W} {
			deliver(out, func(e Event) { seen = append(seen, e) }, Event{Key: k, Down: true, from: from})
		}
	}
	close(out)
	if len(seen) != 4 || seen[0].from != sourceOf(0, "") || seen[1].from != sourceOf(2, "") {
		t.Fatalf("watcher saw %v", seen)
	}
	for _, want := range []action.Key{action.LWin, action.W} {
		if e, ok := <-out; !ok || e.Key != want || e.from != kb7 {
			t.Fatalf("got %+v, want %v on the KB7", e, want)
		}
	}
	if e, ok := <-out; ok {
		t.Fatalf("extra event %+v", e)
	}
}

func (r *heldRig) send(from source, down bool) {
	r.h.Key(Event{Key: action.LWin, Down: down, At: r.now, from: from})
}

func TestHeldProgramNeverReleases(t *testing.T) {
	r := newHeldRig(t)
	program := sourceOf(0, "")
	r.send(program, true)
	r.down[testLWin] = true
	r.pass(4 * time.Second)
	r.send(program, true)
	r.pass(7 * time.Second)
	r.want("the left Windows key has been down for 10s according to Windows; the KB7 hasn't reported this key in the last 11s; the last press came from a program, not a keyboard, 11s ago")
}

func TestHeldAnotherKeyboardWhileTheKB7Holds(t *testing.T) {
	r := newHeldRig(t)
	other := sourceOf(2, "VID_2DC8&PID_5204")
	r.press(action.LWin, testLWin)
	r.pass(2 * time.Second)
	r.send(other, true)
	r.pass(time.Second)
	r.kb7(action.LWin, true)
	r.send(other, true)
	r.pass(7 * time.Second)
	r.want("the left Windows key has been down for 10s according to Windows; the KB7 reported the press 10s ago and no release since; the last press came from another keyboard (USB 2dc8:5204) 8s ago")
}

func TestHeldReleaseOnlyEndsRepeatsFromThatDevice(t *testing.T) {
	r := newHeldRig(t)
	a, b := sourceOf(1, "VID_2DC8&PID_5204"), sourceOf(2, "VID_2DC8&PID_5204")
	r.down[testLWin] = true
	r.send(a, true)
	r.pass(time.Second)
	r.send(b, true)
	r.pass(time.Second)
	r.send(a, false)
	r.pass(time.Second)
	r.send(a, true)
	r.pass(time.Second)
	r.send(b, true)
	r.pass(7 * time.Second)
	r.want("the left Windows key has been down for 10s according to Windows; the KB7 hasn't reported this key in the last 11s; the last press came from another keyboard (USB 2dc8:5204) 8s ago")
}

func TestHeldCountsANewPressAfterALostRelease(t *testing.T) {
	for from, want := range map[source]string{program: "the last press came from a program, not a keyboard, 11.5s ago", kb7: "the KB7 reported the press 10.5s ago"} {
		r := newHeldRig(t)
		r.send(from, true)
		r.down[testLWin] = true
		r.pass(3 * time.Second)
		r.down[testLWin] = false
		r.pass(time.Minute)
		r.send(from, true)
		r.down[testLWin] = true
		r.pass(500 * time.Millisecond)
		r.send(from, true)
		r.pass(11 * time.Second)
		if len(r.lines) != 1 || !strings.Contains(r.lines[0], want) {
			t.Fatalf("%v: log %q", from, r.lines)
		}
	}
}
