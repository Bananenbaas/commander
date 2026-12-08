// SPDX-License-Identifier: GPL-2.0-or-later

package gui

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800
	ofnNoChangeDir   = 0x00000008
	ofnExplorer      = 0x00080000

	bifReturnOnlyFSDirs = 0x00000001
	bifNewDialogStyle   = 0x00000040

	// pickBufLen is the file buffer in UTF-16 units: room for long paths.
	pickBufLen = 32768
)

var (
	comdlg32                 = windows.NewLazySystemDLL("comdlg32.dll")
	procGetOpenFileName      = comdlg32.NewProc("GetOpenFileNameW")
	procCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")

	shell32                   = windows.NewLazySystemDLL("shell32.dll")
	procSHBrowseForFolder     = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListEx = shell32.NewProc("SHGetPathFromIDListEx")
	procCoTaskMemFree         = windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree")
)

// openFileName is OPENFILENAMEW (64-bit layout; Go's alignment rules match
// the C ones for these fields).
type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

// filterList is the double-NUL terminated filter list of a kind.
func filterList(kind pickKind) []uint16 {
	var f []uint16
	name, pattern := kind.filter()
	for _, s := range []string{name, pattern} {
		f = append(f, windows.StringToUTF16(s)...) // keeps the NUL after each
	}
	return append(f, 0)
}

// pickFile shows the open-file dialog owned by the window and returns the
// chosen path, or "" when the user canceled. It runs on the window thread.
func (w *window) pickFile(kind pickKind) (string, error) {
	if kind == pickDir {
		return w.pickFolder()
	}
	filter := filterList(kind)
	file := make([]uint16, pickBufLen)
	title, err := windows.UTF16PtrFromString(kind.title())
	if err != nil {
		return "", err
	}
	ofn := openFileName{
		hwndOwner:    w.hwnd,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &file[0],
		nMaxFile:     pickBufLen,
		lpstrTitle:   title,
		flags:        ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnExplorer,
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	r, _, _ := procGetOpenFileName.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(file)
	runtime.KeepAlive(title)
	if r == 0 {
		if code, _, _ := procCommDlgExtendedError.Call(); code != 0 {
			return "", fmt.Errorf("the file dialog failed (error %d)", code)
		}
		return "", nil
	}
	return windows.UTF16ToString(file), nil
}

// browseInfo is BROWSEINFOW.
type browseInfo struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// pickFolder shows the folder dialog owned by the window and returns the
// chosen folder, or "" when the user canceled. It runs on the window
// thread, where OLE is initialized as the dialog's new style needs.
func (w *window) pickFolder() (string, error) {
	title, err := windows.UTF16PtrFromString(pickDir.title())
	if err != nil {
		return "", err
	}
	name := make([]uint16, windows.MAX_PATH)
	bi := browseInfo{
		hwndOwner:      w.hwnd,
		pszDisplayName: &name[0],
		lpszTitle:      title,
		ulFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle,
	}
	pidl, _, _ := procSHBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	runtime.KeepAlive(title)
	runtime.KeepAlive(name)
	if pidl == 0 {
		return "", nil
	}
	defer procCoTaskMemFree.Call(pidl)
	path := make([]uint16, pickBufLen)
	r, _, _ := procSHGetPathFromIDListEx.Call(pidl, uintptr(unsafe.Pointer(&path[0])), pickBufLen, 0)
	runtime.KeepAlive(path)
	if r == 0 {
		return "", fmt.Errorf("the folder dialog gave no folder on disk")
	}
	return windows.UTF16ToString(path), nil
}
