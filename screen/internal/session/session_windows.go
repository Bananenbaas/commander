// SPDX-License-Identifier: GPL-2.0-or-later

// Package session tells when Windows locks and unlocks the user's session,
// for the DisplayPad's lock picture.
package session

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	wmDestroy            = 0x0002
	wmClose              = 0x0010
	wmWTSSessionChange   = 0x02B1
	wtsSessionLock       = 0x7
	wtsSessionUnlock     = 0x8
	notifyForThisSession = 0
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procRegisterCls  = user32.NewProc("RegisterClassExW")
	procUnregCls     = user32.NewProc("UnregisterClassW")
	procCreateWindow = user32.NewProc("CreateWindowExW")
	procDestroyWin   = user32.NewProc("DestroyWindow")
	procDefWindow    = user32.NewProc("DefWindowProcW")
	procGetMessage   = user32.NewProc("GetMessageW")
	procDispatch     = user32.NewProc("DispatchMessageW")
	procPostMessage  = user32.NewProc("PostMessageW")
	procPostQuit     = user32.NewProc("PostQuitMessage")
	procModule       = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
	wtsapi32         = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSRegister  = wtsapi32.NewProc("WTSRegisterSessionNotification")
	procWTSUnreg     = wtsapi32.NewProc("WTSUnRegisterSessionNotification")
)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSmall  uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

var (
	watchers sync.Map // hwnd -> func(bool)
	procOnce sync.Once
	wndProc  uintptr
	classSeq atomic.Int64
)

// Watch calls on with true when Windows locks the session and with false
// when it unlocks it, from a thread of its own, until ctx ends. It returns
// once it listens, or with the error that kept it from listening. It sends
// nothing anywhere: it only asks Windows for the session's notices
// (WTSRegisterSessionNotification) on a hidden window of its own.
func Watch(ctx context.Context, on func(locked bool)) error {
	for _, p := range []*windows.LazyProc{procWTSRegister, procWTSUnreg} {
		if err := p.Find(); err != nil {
			return fmt.Errorf("session: %w", err)
		}
	}
	procOnce.Do(func() { wndProc = syscall.NewCallback(windowProc) })
	ready := make(chan error, 1)
	go func() {
		defer panics.Log()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		inst, _, _ := procModule.Call(0)
		name, _ := windows.UTF16PtrFromString(fmt.Sprintf("CommanderSession%d", classSeq.Add(1)))
		wc := wndClassEx{wndProc: wndProc, instance: inst, className: name}
		wc.size = uint32(unsafe.Sizeof(wc))
		if r, _, e := procRegisterCls.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			ready <- fmt.Errorf("session: registering the window class: %w", e)
			return
		}
		defer procUnregCls.Call(uintptr(unsafe.Pointer(name)), inst)
		hwnd, _, e := procCreateWindow.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, 0, inst, 0)
		if hwnd == 0 {
			ready <- fmt.Errorf("session: creating the window: %w", e)
			return
		}
		watchers.Store(hwnd, on)
		defer watchers.Delete(hwnd)
		if r, _, e := procWTSRegister.Call(hwnd, notifyForThisSession); r == 0 {
			procDestroyWin.Call(hwnd)
			ready <- fmt.Errorf("session: asking for the session's notices: %w", e)
			return
		}
		ready <- nil
		stop := context.AfterFunc(ctx, func() { defer panics.Log(); procPostMessage.Call(hwnd, wmClose, 0, 0) })
		defer stop()
		var m winMsg
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procDispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	return <-ready
}

func windowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmWTSSessionChange:
		if v, ok := watchers.Load(hwnd); ok {
			switch wParam {
			case wtsSessionLock:
				v.(func(bool))(true)
			case wtsSessionUnlock:
				v.(func(bool))(false)
			}
		}
		return 0
	case wmClose:
		procWTSUnreg.Call(hwnd)
		procDestroyWin.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuit.Call(0)
		return 0
	}
	r, _, _ := procDefWindow.Call(hwnd, msg, wParam, lParam)
	return r
}
