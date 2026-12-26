// SPDX-License-Identifier: GPL-2.0-or-later

package keys

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	wmInput = 0x00FF
	wmQuit  = 0x0012

	ridInput        = 0x10000003
	ridiDeviceName  = 0x20000007
	rimTypeKeyboard = 1

	ridevRemove    = 0x00000001
	ridevInputSink = 0x00000100

	hwndMessage = ^uintptr(2)

	className = "kb7screen-keys"
	chanSize  = 64
)

var (
	user32                      = windows.NewLazySystemDLL("user32.dll")
	procRegisterClassEx         = user32.NewProc("RegisterClassExW")
	procUnregisterClass         = user32.NewProc("UnregisterClassW")
	procCreateWindowEx          = user32.NewProc("CreateWindowExW")
	procDestroyWindow           = user32.NewProc("DestroyWindow")
	procDefWindowProc           = user32.NewProc("DefWindowProcW")
	procGetMessage              = user32.NewProc("GetMessageW")
	procDispatchMessage         = user32.NewProc("DispatchMessageW")
	procPostThreadMessage       = user32.NewProc("PostThreadMessageW")
	procRegisterRawInputDevices = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData         = user32.NewProc("GetRawInputData")
	procGetRawInputDeviceInfo   = user32.NewProc("GetRawInputDeviceInfoW")
	procGetModuleHandle         = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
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

type rawInputDevice struct {
	usagePage uint16
	usage     uint16
	flags     uint32
	target    uintptr
}

type rawInputHeader struct {
	typ    uint32
	size   uint32
	device uintptr
	wParam uintptr
}

type rawKeyboard struct {
	makeCode uint16
	flags    uint16
	reserved uint16
	vKey     uint16
	message  uint32
	extra    uint32
}

type listener struct {
	out     chan Event
	seen    func(Event)
	sources map[uintptr]source
}

var (
	active   atomic.Pointer[listener]
	procOnce sync.Once
	wndProc  uintptr
)

func Listen(ctx context.Context, seen func(Event)) (<-chan Event, error) {
	l := &listener{out: make(chan Event, chanSize), seen: seen, sources: map[uintptr]source{}}
	if !active.CompareAndSwap(nil, l) {
		return nil, errors.New("the key reader is already running")
	}
	procOnce.Do(func() { wndProc = syscall.NewCallback(windowProc) })

	type started struct {
		thread uint32
		err    error
	}
	ready := make(chan started, 1)
	done := make(chan struct{})
	go func() {
		defer panics.Log()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(l.out)
		defer active.Store(nil)
		defer close(done)
		thread := windows.GetCurrentThreadId()
		cleanup, err := l.setup()
		ready <- started{thread, err}
		if err != nil {
			return
		}
		defer cleanup()
		var m winMsg
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()

	s := <-ready
	if s.err != nil {
		return nil, s.err
	}
	go func() {
		defer panics.Log()
		select {
		case <-ctx.Done():
			procPostThreadMessage.Call(uintptr(s.thread), wmQuit, 0, 0)
		case <-done:
		}
	}()
	return l.out, nil
}

func (l *listener) setup() (func(), error) {
	inst, _, _ := procGetModuleHandle.Call(0)
	name, _ := windows.UTF16PtrFromString(className)
	wc := wndClassEx{size: uint32(unsafe.Sizeof(wndClassEx{})), wndProc: wndProc, instance: inst, className: name}
	if r, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return nil, fmt.Errorf("registering the key reader window class: %w", err)
	}
	unregister := func() { procUnregisterClass.Call(uintptr(unsafe.Pointer(name)), inst) }
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, inst, 0)
	if hwnd == 0 {
		unregister()
		return nil, fmt.Errorf("creating the key reader window: %w", err)
	}
	dev := rawInputDevice{usagePage: 1, usage: 6, flags: ridevInputSink, target: hwnd}
	r, _, err := procRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev))
	if r == 0 {
		procDestroyWindow.Call(hwnd)
		unregister()
		return nil, fmt.Errorf("registering for keyboard input: %w", err)
	}
	return func() {
		rm := rawInputDevice{usagePage: 1, usage: 6, flags: ridevRemove}
		procRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&rm)), 1, unsafe.Sizeof(rm))
		procDestroyWindow.Call(hwnd)
		unregister()
	}, nil
}

func windowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == wmInput {
		if l := active.Load(); l != nil {
			l.handle(lParam)
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, msg, wParam, lParam)
	return r
}

func (l *listener) handle(hRawInput uintptr) {
	var size uint32
	hdrSize := unsafe.Sizeof(rawInputHeader{})
	procGetRawInputData.Call(hRawInput, ridInput, 0, uintptr(unsafe.Pointer(&size)), hdrSize)
	if uintptr(size) < hdrSize+unsafe.Sizeof(rawKeyboard{}) {
		return
	}
	buf := make([]uint64, (size+7)/8)
	r, _, _ := procGetRawInputData.Call(hRawInput, ridInput, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), hdrSize)
	if int32(r) <= 0 {
		return
	}
	hdr := (*rawInputHeader)(unsafe.Pointer(&buf[0]))
	if hdr.typ != rimTypeKeyboard {
		return
	}
	kb := (*rawKeyboard)(unsafe.Add(unsafe.Pointer(&buf[0]), hdrSize))
	key, down, ok := decodeWindows(kb.makeCode, kb.flags)
	if !ok {
		return
	}
	deliver(l.out, l.seen, Event{Key: key, Down: down, At: time.Now(), from: l.source(hdr.device)})
}

func (l *listener) source(h uintptr) source {
	if h == 0 {
		return sourceOf(0, "")
	}
	if v, ok := l.sources[h]; ok {
		return v
	}
	var n uint32
	procGetRawInputDeviceInfo.Call(h, ridiDeviceName, 0, uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		return sourceOf(h, "")
	}
	buf := make([]uint16, n)
	r, _, _ := procGetRawInputDeviceInfo.Call(h, ridiDeviceName, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if int32(r) <= 0 {
		return sourceOf(h, "")
	}
	v := sourceOf(h, windows.UTF16ToString(buf))
	l.sources[h] = v
	return v
}
