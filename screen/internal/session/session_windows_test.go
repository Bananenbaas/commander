// SPDX-License-Identifier: GPL-2.0-or-later

package session

import (
	"context"
	"testing"
	"time"
)

// TestWatchPassesTheNotices posts the two notices Windows sends to the
// watcher's window itself and looks that they arrive, then ends it.
func TestWatchPassesTheNotices(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan bool, 4)
	if err := Watch(ctx, func(locked bool) { got <- locked }); err != nil {
		t.Skipf("no session notices here: %v", err)
	}
	var hwnd uintptr
	watchers.Range(func(k, _ any) bool {
		hwnd = k.(uintptr)
		return false
	})
	if hwnd == 0 {
		t.Fatal("no window")
	}
	procPostMessage.Call(hwnd, wmWTSSessionChange, wtsSessionLock, 0)
	procPostMessage.Call(hwnd, wmWTSSessionChange, 0x5, 0) // a log on: not a lock
	procPostMessage.Call(hwnd, wmWTSSessionChange, wtsSessionUnlock, 0)
	for _, want := range []bool{true, false} {
		select {
		case v := <-got:
			if v != want {
				t.Fatalf("got %v, want %v", v, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no notice arrived")
		}
	}
	cancel()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		n := 0
		watchers.Range(func(any, any) bool { n++; return true })
		if n == 0 {
			return
		}
	}
	t.Fatal("the window stayed after the context ended")
}
