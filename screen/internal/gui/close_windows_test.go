// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestCloseAsksThePageFirst(t *testing.T) {
	type outcome struct {
		err    error
		closed bool
		told   int
	}
	done := make(chan outcome)
	go func() {
		runtime.LockOSThread()
		var out outcome
		defer func() { done <- out }()
		procOnce.Do(func() { wndProc = syscall.NewCallback(windowProc) })
		inst, _, _ := procGetModuleHandle.Call(0)
		name := windows.StringToUTF16Ptr("CommanderCloseTest")
		class := wndClassEx{wndProc: wndProc, instance: inst, className: name}
		class.size = uint32(unsafe.Sizeof(class))
		if r, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))); r == 0 {
			out.err = err
			return
		}
		defer procUnregisterClass.Call(uintptr(unsafe.Pointer(name)), inst)
		w := &window{ready: true}
		current = w
		defer func() { current = nil }()
		hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(name)), 0, wsOverlappedWindow, 0, 0, 400, 300, 0, 0, inst, 0)
		if hwnd == 0 {
			out.err = err
			return
		}
		w.hwnd = hwnd
		procSendMessage.Call(hwnd, wmClose, 0, 0)
		out.closed, out.told = w.gone.Load(), len(w.queue.take())
		if !out.closed {
			procDestroyWindow.Call(hwnd)
		}
	}()
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.closed {
		t.Errorf("a click on the close button destroyed the window at once, and the page, which knows of unsaved changes, was told %d times", got.told)
	}
}
