// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"encoding/binary"
	"testing"
)

// TASKDIALOGCONFIG in commctrl.h, inside #include <pshpack1.h> (1-byte
// packing, so no padding: each field starts where the previous one ends).
// On 64-bit Windows UINT, int, LONG and the flag types are 4 bytes; HWND,
// HINSTANCE, HICON, PCWSTR, pointers, the callback and LONG_PTR are 8:
//
//	UINT cbSize                       0 + 4
//	HWND hwndParent                   4 + 8
//	HINSTANCE hInstance              12 + 8
//	TASKDIALOG_FLAGS dwFlags         20 + 4
//	TASKDIALOG_COMMON_BUTTON_FLAGS   24 + 4
//	PCWSTR pszWindowTitle            28 + 8
//	union hMainIcon / pszMainIcon    36 + 8
//	PCWSTR pszMainInstruction        44 + 8
//	PCWSTR pszContent                52 + 8
//	UINT cButtons                    60 + 4
//	const TASKDIALOG_BUTTON *pButtons 64 + 8
//	int nDefaultButton               72 + 4
//	UINT cRadioButtons               76 + 4
//	const TASKDIALOG_BUTTON *pRadio  80 + 8
//	int nDefaultRadioButton          88 + 4
//	PCWSTR pszVerificationText       92 + 8
//	PCWSTR pszExpandedInformation   100 + 8
//	PCWSTR pszExpandedControlText   108 + 8
//	PCWSTR pszCollapsedControlText  116 + 8
//	union hFooterIcon / pszFooterIcon 124 + 8
//	PCWSTR pszFooter                132 + 8
//	PFTASKDIALOGCALLBACK pfCallback 140 + 8
//	LONG_PTR lpCallbackData         148 + 8
//	UINT cxWidth                    156 + 4  = 160 bytes in all
//
// TASKDIALOG_BUTTON, packed the same way: int nButtonID at 0, PCWSTR
// pszButtonText at 4, 12 bytes in all. With natural alignment these would be
// 8 and 16, and Windows would read every field after cbSize at the wrong place.
var wantConfigOffsets = []struct {
	name   string
	offset int
}{
	{"cbSize", 0},
	{"hwndParent", 4},
	{"hInstance", 12},
	{"dwFlags", 20},
	{"dwCommonButtons", 24},
	{"pszWindowTitle", 28},
	{"hMainIcon", 36},
	{"pszMainInstruction", 44},
	{"pszContent", 52},
	{"cButtons", 60},
	{"pButtons", 64},
	{"nDefaultButton", 72},
	{"cRadioButtons", 76},
	{"pRadioButtons", 80},
	{"nDefaultRadioButton", 88},
	{"pszVerificationText", 92},
	{"pszExpandedInformation", 100},
	{"pszExpandedControlText", 108},
	{"pszCollapsedControlText", 116},
	{"hFooterIcon", 124},
	{"pszFooter", 132},
	{"pfCallback", 140},
	{"lpCallbackData", 148},
	{"cxWidth", 156},
}

func TestTaskDialogConfigLayout(t *testing.T) {
	if ptrSize != 8 {
		t.Skipf("the offsets below are for 64-bit Windows; pointers are %d bytes here", ptrSize)
	}
	if taskDialogConfigSize != 160 {
		t.Fatalf("taskDialogConfigSize = %d, want 160", taskDialogConfigSize)
	}
	c := taskDialogConfig{
		title: 0x1111111111111111, instruction: 0x2222222222222222, content: 0x3333333333333333,
		buttons: 0x4444444444444444, buttonCount: 2, defaultButton: idCancel,
		flags: tdfAllowDialogCancellation, callback: 0x5555555555555555,
	}
	fields := taskDialogConfigFields(c)
	var buf [taskDialogConfigSize]byte
	offsets := packFields(buf[:], fields)
	if len(fields) != len(wantConfigOffsets) {
		t.Fatalf("%d fields, want %d", len(fields), len(wantConfigOffsets))
	}
	for i, w := range wantConfigOffsets {
		if fields[i].name != w.name || offsets[i] != w.offset {
			t.Errorf("field %d is %s at %d, want %s at %d", i, fields[i].name, offsets[i], w.name, w.offset)
		}
	}

	u32 := func(off int) uint32 { return binary.LittleEndian.Uint32(buf[off:]) }
	u64 := func(off int) uint64 { return binary.LittleEndian.Uint64(buf[off:]) }
	checks := []struct {
		name      string
		got, want uint64
	}{
		{"cbSize", uint64(u32(0)), 160},
		{"dwFlags", uint64(u32(20)), tdfAllowDialogCancellation},
		{"pszWindowTitle", u64(28), 0x1111111111111111},
		{"hMainIcon", u64(36), 0},
		{"pszMainInstruction", u64(44), 0x2222222222222222},
		{"pszContent", u64(52), 0x3333333333333333},
		{"cButtons", uint64(u32(60)), 2},
		{"pButtons", u64(64), 0x4444444444444444},
		{"nDefaultButton", uint64(u32(72)), idCancel},
		{"pfCallback", u64(140), 0x5555555555555555},
		{"cxWidth", uint64(u32(156)), 0},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %#x, want %#x", c.name, c.got, c.want)
		}
	}
}

func TestTaskDialogButtonLayout(t *testing.T) {
	if ptrSize != 8 {
		t.Skipf("the offsets below are for 64-bit Windows; pointers are %d bytes here", ptrSize)
	}
	if taskDialogButtonSize != 12 {
		t.Fatalf("taskDialogButtonSize = %d, want 12", taskDialogButtonSize)
	}
	var mem taskDialogMemory
	if len(mem.buttons) != 24 {
		t.Fatalf("room for the two buttons is %d bytes, want 24", len(mem.buttons))
	}
	fields := taskDialogButtonFields(idUpdateButton, 0x6666666666666666)
	offsets := packFields(mem.buttons[taskDialogButtonSize:], fields)
	if fields[0].name != "nButtonID" || offsets[0] != 0 || fields[1].name != "pszButtonText" || offsets[1] != 4 {
		t.Errorf("button fields %s at %d and %s at %d, want nButtonID at 0 and pszButtonText at 4",
			fields[0].name, offsets[0], fields[1].name, offsets[1])
	}
	second := mem.buttons[12:]
	if got := binary.LittleEndian.Uint32(second); got != idUpdateButton {
		t.Errorf("nButtonID = %d, want %d", got, idUpdateButton)
	}
	if got := binary.LittleEndian.Uint64(second[4:]); got != 0x6666666666666666 {
		t.Errorf("pszButtonText = %#x", got)
	}
}

func TestPackFieldsRefusesWrongSize(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("packFields accepted a buffer larger than its fields")
		}
	}()
	packFields(make([]byte, taskDialogConfigSize+1), taskDialogConfigFields(taskDialogConfig{}))
}
