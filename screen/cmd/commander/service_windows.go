// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

// elevatedWait is the longest wait for the elevated run to end once the
// user allowed it. The run itself waits at most 20 s for a service to stop
// or to start, but it may take up to winsvc.LongestSwitch; a run not ended
// by then is winsvc.ErrRunNotEnded, and Commander leaves the service alone
// until that run must have ended.
const elevatedWait = 60 * time.Second

// errRefused means the user refused Windows' permission prompt: nothing was
// started and nothing was changed. It is winsvc's, so the window's call can
// tell it from a switch that failed.
var errRefused = winsvc.ErrRefused

var procShellExecuteExW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// seeMaskNoCloseProcess asks ShellExecuteEx for the handle of the process
// it started; seeMaskNoAsync has it finish before it returns, as a caller
// without a message loop must ask.
const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
)

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	hwnd       windows.Handle
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instApp    windows.Handle
	idList     uintptr
	class      *uint16
	keyClass   windows.Handle
	hotKey     uint32
	icon       windows.Handle
	process    windows.Handle
}

// runElevated starts exe with args with administrator rights (the shell's
// "runas" verb, which shows the permission prompt), waits for it to end and
// returns its exit code. errRefused when the user refused the prompt.
func runElevated(exe string, args []string) (uint32, error) {
	// The shell may use COM, as in shellOpen.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	switch err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err {
	case nil, syscall.Errno(windows.S_FALSE):
		defer windows.CoUninitialize()
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	params, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return 0, err
	}
	info := shellExecuteInfo{
		mask:       seeMaskNoCloseProcess | seeMaskNoAsync,
		verb:       verb,
		file:       file,
		parameters: params,
		show:       windows.SW_HIDE,
	}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return 0, errRefused
		}
		return 0, fmt.Errorf("start with administrator rights: %w", callErr)
	}
	if info.process == 0 {
		return 0, errors.New("start with administrator rights: Windows gave no process")
	}
	defer windows.CloseHandle(info.process)
	ev, err := windows.WaitForSingleObject(info.process, uint32(elevatedWait/time.Millisecond))
	if err != nil {
		return 0, err
	}
	if ev != windows.WAIT_OBJECT_0 {
		return 0, fmt.Errorf("%w: waited %v", winsvc.ErrRunNotEnded, elevatedWait)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return 0, err
	}
	return code, nil
}

// switchService switches a service of the table off or on by starting
// Commander's own program file with administrator rights for that one
// change, and waits for it. nil means the run reported the change made;
// errRefused that the user did not allow it; winsvc.ErrRunNotEnded that the
// run did not end within elevatedWait; a *winsvc.SwitchError the step and
// the Windows error the run reported in its exit code (exitError).
// It is called only for the window's switchService call, which the user's
// button makes.
func switchService(exe, name string, on bool) error {
	if exe == "" {
		return errNoExe
	}
	// Checked here too, before anything is started.
	if _, ok := winsvc.Lookup(name); !ok {
		return fmt.Errorf("%w: %q", winsvc.ErrUnknown, name)
	}
	code, err := runElevated(exe, serviceCommand(serviceArgs{on: on, name: name}))
	if err != nil {
		return err
	}
	return exitError(code)
}
