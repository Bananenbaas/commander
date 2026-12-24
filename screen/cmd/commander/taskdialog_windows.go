// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procTaskDialogIndirect  = windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)

const (
	ptrSize = int(unsafe.Sizeof(uintptr(0)))

	taskDialogConfigSize = 8*4 + 16*ptrSize
	taskDialogButtonSize = 4 + ptrSize

	tdfAllowDialogCancellation = 0x0008
	tdnCreated                 = 0

	idCancel       = 2
	idUpdateButton = 100

	hwndTopmost = ^uintptr(0)
	swpNoSize   = 0x0001
	swpNoMove   = 0x0002
)

type packedField struct {
	name  string
	size  int
	value uintptr
}

func packFields(dst []byte, fields []packedField) []int {
	offsets := make([]int, len(fields))
	off := 0
	for i, f := range fields {
		offsets[i] = off
		switch f.size {
		case 4:
			binary.LittleEndian.PutUint32(dst[off:], uint32(f.value))
		case 8:
			binary.LittleEndian.PutUint64(dst[off:], uint64(f.value))
		default:
			panic(fmt.Sprintf("packed field %s has size %d", f.name, f.size))
		}
		off += f.size
	}
	if off != len(dst) {
		panic(fmt.Sprintf("packed fields take %d bytes, the buffer has %d", off, len(dst)))
	}
	return offsets
}

type taskDialogConfig struct {
	title, instruction, content uintptr
	buttons                     uintptr
	buttonCount                 int
	defaultButton               int
	flags                       uint32
	callback                    uintptr
}

// Source: TASKDIALOGCONFIG and TASKDIALOG_BUTTON in commctrl.h, Windows SDK
func taskDialogConfigFields(c taskDialogConfig) []packedField {
	return []packedField{
		{"cbSize", 4, uintptr(taskDialogConfigSize)},
		{"hwndParent", ptrSize, 0},
		{"hInstance", ptrSize, 0},
		{"dwFlags", 4, uintptr(c.flags)},
		{"dwCommonButtons", 4, 0},
		{"pszWindowTitle", ptrSize, c.title},
		{"hMainIcon", ptrSize, 0},
		{"pszMainInstruction", ptrSize, c.instruction},
		{"pszContent", ptrSize, c.content},
		{"cButtons", 4, uintptr(c.buttonCount)},
		{"pButtons", ptrSize, c.buttons},
		{"nDefaultButton", 4, uintptr(c.defaultButton)},
		{"cRadioButtons", 4, 0},
		{"pRadioButtons", ptrSize, 0},
		{"nDefaultRadioButton", 4, 0},
		{"pszVerificationText", ptrSize, 0},
		{"pszExpandedInformation", ptrSize, 0},
		{"pszExpandedControlText", ptrSize, 0},
		{"pszCollapsedControlText", ptrSize, 0},
		{"hFooterIcon", ptrSize, 0},
		{"pszFooter", ptrSize, 0},
		{"pfCallback", ptrSize, c.callback},
		{"lpCallbackData", ptrSize, 0},
		{"cxWidth", 4, 0},
	}
}

func taskDialogButtonFields(id int, text uintptr) []packedField {
	return []packedField{
		{"nButtonID", 4, uintptr(id)},
		{"pszButtonText", ptrSize, text},
	}
}

type taskDialogMemory struct {
	config  [taskDialogConfigSize]byte
	buttons [2 * taskDialogButtonSize]byte
	pressed int32

	title, instruction, content, update, cancel []uint16
}

var taskDialogCallback = sync.OnceValue(func() uintptr {
	return windows.NewCallback(func(hwnd, msg, wParam, lParam, refData uintptr) uintptr {
		if msg == tdnCreated {
			procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize)
			procSetForegroundWindow.Call(hwnd)
		}
		return 0
	})
})

func askUpdate(text string, logf func(string, ...any)) bool {
	pressed, err := taskDialog(text)
	if err == nil {
		return pressed
	}
	logf("update question shown as a message box with Yes and No: %v", err)
	return messageBoxYesNo(text)
}

func taskDialog(text string) (bool, error) {
	if err := procTaskDialogIndirect.Find(); err != nil {
		return false, err
	}
	instruction, content := splitQuestion(text)
	mem := new(taskDialogMemory)
	for _, s := range []struct {
		dst  *[]uint16
		text string
	}{
		{&mem.title, appTitle},
		{&mem.instruction, instruction},
		{&mem.content, content},
		{&mem.update, "Update"},
		{&mem.cancel, "Cancel"},
	} {
		u, err := windows.UTF16FromString(s.text)
		if err != nil {
			return false, err
		}
		*s.dst = u
	}
	var body uintptr
	if content != "" {
		body = uintptr(unsafe.Pointer(&mem.content[0]))
	}

	packFields(mem.buttons[:taskDialogButtonSize], taskDialogButtonFields(idUpdateButton, uintptr(unsafe.Pointer(&mem.update[0]))))
	packFields(mem.buttons[taskDialogButtonSize:], taskDialogButtonFields(idCancel, uintptr(unsafe.Pointer(&mem.cancel[0]))))
	packFields(mem.config[:], taskDialogConfigFields(taskDialogConfig{
		title:         uintptr(unsafe.Pointer(&mem.title[0])),
		instruction:   uintptr(unsafe.Pointer(&mem.instruction[0])),
		content:       body,
		buttons:       uintptr(unsafe.Pointer(&mem.buttons[0])),
		buttonCount:   2,
		defaultButton: idCancel,
		flags:         tdfAllowDialogCancellation,
		callback:      taskDialogCallback(),
	}))

	hr, _, _ := procTaskDialogIndirect.Call(
		uintptr(unsafe.Pointer(mem)),
		uintptr(unsafe.Pointer(&mem.pressed)),
		0, 0)
	runtime.KeepAlive(mem)
	runtime.KeepAlive(mem.title)
	runtime.KeepAlive(mem.instruction)
	runtime.KeepAlive(mem.content)
	runtime.KeepAlive(mem.update)
	runtime.KeepAlive(mem.cancel)
	if hr := uint32(hr); hr != 0 {
		return false, fmt.Errorf("TaskDialogIndirect failed with HRESULT 0x%08X", hr)
	}
	return mem.pressed == idUpdateButton, nil
}

const idYes = 6

func messageBoxYesNo(text string) bool {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	title, _ := windows.UTF16PtrFromString(appTitle)
	id, _ := windows.MessageBox(0, t, title, windows.MB_YESNO|windows.MB_ICONQUESTION|windows.MB_DEFBUTTON2|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return id == idYes
}
