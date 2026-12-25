// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const wmQueryEndSession = 0x0011

func onHiddenWindow(t *testing.T, w *window, do func(send func(msg, wParam uintptr) uintptr)) {
	t.Helper()
	failed := make(chan error)
	go func() {
		runtime.LockOSThread()
		var err error
		defer func() { failed <- err }()
		procOnce.Do(func() { wndProc = syscall.NewCallback(windowProc) })
		inst, _, _ := procGetModuleHandle.Call(0)
		name := windows.StringToUTF16Ptr("CommanderCloseTest")
		class := wndClassEx{wndProc: wndProc, instance: inst, className: name}
		class.size = uint32(unsafe.Sizeof(class))
		if r, _, e := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))); r == 0 {
			err = e
			return
		}
		defer procUnregisterClass.Call(uintptr(unsafe.Pointer(name)), inst)
		current = w
		defer func() { current = nil }()
		hwnd, _, e := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(name)), 0, wsOverlappedWindow, 0, 0, 400, 300, 0, 0, inst, 0)
		if hwnd == 0 {
			err = e
			return
		}
		w.hwnd = hwnd
		do(func(msg, wParam uintptr) uintptr {
			r, _, _ := procSendMessage.Call(hwnd, msg, wParam, 0)
			return r
		})
		if !w.gone.Load() {
			procDestroyWindow.Call(hwnd)
		}
	}()
	if err := <-failed; err != nil {
		t.Fatal(err)
	}
}

func TestCloseAsksThePageFirst(t *testing.T) {
	const changed, clean = `{"id":7,"call":"__unsaved","args":true}`, `{"id":8,"call":"__unsaved","args":false}`
	for name, c := range map[string]struct {
		says   []string
		loads  bool
		first  uintptr
		msg    uintptr
		closed bool
		told   int
	}{
		"with unsaved changes":            {[]string{changed}, false, 0, wmClose, false, 1},
		"with nothing changed":            {nil, false, 0, wmClose, true, 0},
		"after a save":                    {[]string{changed, clean}, false, 0, wmClose, true, 0},
		"before the page is there":        {[]string{changed}, true, 0, wmClose, true, 0},
		"when Commander quits":            {[]string{changed}, false, 0, wmEnd, true, 0},
		"when Windows ends the session":   {[]string{changed}, false, 1, wmClose, true, 0},
		"when another program held it up": {[]string{changed}, false, 2, wmClose, false, 1},
	} {
		t.Run(name, func(t *testing.T) {
			w := &window{ready: !c.loads}
			var closed bool
			var told []string
			onHiddenWindow(t, w, func(send func(msg, wParam uintptr) uintptr) {
				for _, s := range c.says {
					w.fromPage(s)
				}
				if c.first > 0 {
					if send(wmQueryEndSession, 0) == 0 {
						t.Error("the window holds up the end of the session")
					}
					send(wmEndSession, c.first&1)
				}
				send(c.msg, 0)
				closed, told = w.gone.Load(), w.queue.take()
			})
			if closed != c.closed || len(told) != c.told {
				t.Errorf("closed %v, want %v; the page was told %q, want %d", closed, c.closed, told, c.told)
			}
		})
	}
}

func TestCloseWithoutAWordFromThePage(t *testing.T) {
	const changed = `{"id":7,"call":"__unsaved","args":true}`
	for name, c := range map[string]struct {
		later  time.Duration
		says   string
		closed bool
	}{
		"a second click right away": {0, "", false},
		"a second click later":      {pageSilence, "", true},
		"after the page answered":   {pageSilence, changed, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := &window{ready: true}
			var first, second bool
			onHiddenWindow(t, w, func(send func(msg, wParam uintptr) uintptr) {
				w.fromPage(changed)
				send(wmClose, 0)
				first = w.gone.Load()
				if c.says != "" {
					w.fromPage(c.says)
				}
				if !w.asked.IsZero() {
					w.asked = w.asked.Add(-c.later)
				}
				send(wmClose, 0)
				second = w.gone.Load()
			})
			if first || second != c.closed {
				t.Errorf("closed at the first click %v, at the second %v, want %v", first, second, c.closed)
			}
		})
	}
}

func TestPageClosesTheWindow(t *testing.T) {
	w := &window{ready: true}
	var before, after bool
	onHiddenWindow(t, w, func(send func(msg, wParam uintptr) uintptr) {
		w.fromPage(`{"id":7,"call":"__unsaved","args":true}`)
		w.fromPage(`{"id":9,"call":"__close"}`)
		before = w.gone.Load()
		var m winMsg
		procGetMessage.Call(uintptr(unsafe.Pointer(&m)), w.hwnd, wmEnd, wmEnd)
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		after = w.gone.Load()
	})
	if before || !after {
		t.Errorf("closed inside the page's message: %v, closed after it: %v", before, after)
	}
}
