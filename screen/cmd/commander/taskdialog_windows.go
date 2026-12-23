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

// The update question is a task dialog, so its buttons can say "Update" and
// "Cancel". TASKDIALOGCONFIG and TASKDIALOG_BUTTON are declared inside
// #include <pshpack1.h> in commctrl.h: 1-byte packing, no padding anywhere,
// so a pointer after a 4-byte field is not aligned to 8. Go structs cannot
// express that, so both are written field by field into byte buffers.
// taskdialog_windows_test.go pins every offset and both sizes.

var (
	procTaskDialogIndirect  = windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)

const (
	ptrSize = int(unsafe.Sizeof(uintptr(0)))

	// taskDialogConfigSize is TASKDIALOGCONFIG packed: eight 4-byte
	// fields and sixteen pointer-sized ones (160 bytes on 64-bit).
	taskDialogConfigSize = 8*4 + 16*ptrSize
	// taskDialogButtonSize is TASKDIALOG_BUTTON packed: an int and a
	// pointer (12 bytes on 64-bit).
	taskDialogButtonSize = 4 + ptrSize

	tdfAllowDialogCancellation = 0x0008 // TDF_ALLOW_DIALOG_CANCELLATION
	tdnCreated                 = 0      // TDN_CREATED

	idCancel       = 2   // IDCANCEL
	idUpdateButton = 100 // the "Update" button, outside the standard IDs 1 to 11

	hwndTopmost = ^uintptr(0) // HWND_TOPMOST, (HWND)-1
	swpNoSize   = 0x0001      // SWP_NOSIZE
	swpNoMove   = 0x0002      // SWP_NOMOVE
)

// packedField is one field of a packed Windows structure: its name in the
// header, its size in bytes (4 or ptrSize) and its value.
type packedField struct {
	name  string
	size  int
	value uintptr
}

// packFields writes fields one after the other into dst, little endian and
// without padding, as 1-byte packing lays them out, and returns the offset
// of each field. It panics when dst is not exactly the size of the fields,
// so a wrong size constant cannot reach Windows.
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

// taskDialogConfig holds what TASKDIALOGCONFIG points to, as addresses.
type taskDialogConfig struct {
	title, instruction, content uintptr // PCWSTR
	buttons                     uintptr // const TASKDIALOG_BUTTON *
	buttonCount                 int
	defaultButton               int
	flags                       uint32
	callback                    uintptr
}

// taskDialogConfigFields lists TASKDIALOGCONFIG's fields in header order.
func taskDialogConfigFields(c taskDialogConfig) []packedField {
	return []packedField{
		{"cbSize", 4, uintptr(taskDialogConfigSize)},
		{"hwndParent", ptrSize, 0},
		{"hInstance", ptrSize, 0},
		{"dwFlags", 4, uintptr(c.flags)},
		{"dwCommonButtons", 4, 0},
		{"pszWindowTitle", ptrSize, c.title},
		{"hMainIcon", ptrSize, 0}, // union with pszMainIcon; 0 is no icon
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
		{"hFooterIcon", ptrSize, 0}, // union with pszFooterIcon
		{"pszFooter", ptrSize, 0},
		{"pfCallback", ptrSize, c.callback},
		{"lpCallbackData", ptrSize, 0},
		{"cxWidth", 4, 0},
	}
}

// taskDialogButtonFields lists TASKDIALOG_BUTTON's fields in header order.
func taskDialogButtonFields(id int, text uintptr) []packedField {
	return []packedField{
		{"nButtonID", 4, uintptr(id)},
		{"pszButtonText", ptrSize, text},
	}
}

// taskDialogMemory is everything TaskDialogIndirect reads or writes, in one
// object. Its address is passed to the call, which moves it to the heap,
// where Go does not move objects: the addresses written into config stay
// valid while the dialog runs Go code in its callback.
type taskDialogMemory struct {
	config  [taskDialogConfigSize]byte
	buttons [2 * taskDialogButtonSize]byte
	pressed int32

	// The strings live here, not in variables of taskDialog: stored in this
	// heap object they are on the heap too, so the callback, which runs on
	// the calling goroutine and may grow and move its stack, cannot move them
	// while Windows holds their addresses.
	title, instruction, content, update, cancel []uint16
}

// taskDialogCallback brings the dialog to the front and keeps it above
// other windows, as MB_SETFOREGROUND|MB_TOPMOST did for the message box.
// Created once: callbacks are never freed and their number is limited.
var taskDialogCallback = sync.OnceValue(func() uintptr {
	return windows.NewCallback(func(hwnd, msg, wParam, lParam, refData uintptr) uintptr {
		if msg == tdnCreated {
			procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize)
			procSetForegroundWindow.Call(hwnd)
		}
		return 0 // S_OK
	})
})

// askUpdate asks text, the update question, with the buttons Update and
// Cancel; true means Update. Cancel is the default, and Escape and the close
// box cancel. When the task dialog cannot be shown it asks in a message box
// with Yes and No instead, No being the default, and logs why.
func askUpdate(text string, logf func(string, ...any)) bool {
	pressed, err := taskDialog(text)
	if err == nil {
		return pressed
	}
	logf("update question shown as a message box with Yes and No: %v", err)
	return messageBoxYesNo(text)
}

// taskDialog shows text in a task dialog titled appTitle: the part before
// the first blank line as the main instruction, the rest as content, with
// the buttons Update and Cancel. It returns true when Update was pressed.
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
	var body uintptr // no content without an explanation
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

// idYes is what MessageBox returns for the Yes button.
const idYes = 6

// messageBoxYesNo asks text in a message box with Yes and No, No being the
// default; true means Yes.
func messageBoxYesNo(text string) bool {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	title, _ := windows.UTF16PtrFromString(appTitle)
	id, _ := windows.MessageBox(0, t, title, windows.MB_YESNO|windows.MB_ICONQUESTION|windows.MB_DEFBUTTON2|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
	return id == idYes
}
