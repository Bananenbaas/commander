// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

const shareAll = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

func openHeld(path string) (*os.File, error) {
	return open(path, windows.GENERIC_READ|windows.DELETE, windows.FILE_SHARE_READ)
}

func openAny(path string) (*os.File, error) { return open(path, windows.GENERIC_READ, shareAll) }

func openToWrite(path string) (*os.File, error) { return open(path, windows.GENERIC_WRITE, shareAll) }

func open(path string, access, share uint32) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(p, access, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

type renameInfo struct {
	flags uint32
	root  windows.Handle
	size  uint32
	name  [1]uint16
}

func moveFile(h *Held, to string, isReplacing bool) error {
	name, err := windows.UTF16FromString(to)
	if err != nil {
		return err
	}
	buf := make([]uint64, (int(unsafe.Sizeof(renameInfo{}))+2*len(name))/8+1)
	info := (*renameInfo)(unsafe.Pointer(&buf[0]))
	info.size = uint32(2 * (len(name) - 1))
	copy(unsafe.Slice(&info.name[0], len(name)), name)
	info.flags = windows.FILE_RENAME_POSIX_SEMANTICS
	if isReplacing {
		info.flags |= windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_IGNORE_READONLY_ATTRIBUTE
	}
	err = setInfo(h, windows.FileRenameInfoEx, unsafe.Pointer(info), 8*len(buf))
	if !isUnknown(err) {
		return err
	}
	info.flags &= windows.FILE_RENAME_REPLACE_IF_EXISTS
	return setInfo(h, windows.FileRenameInfo, unsafe.Pointer(info), 8*len(buf))
}

func deleteFile(h *Held) error {
	flags := uint32(windows.FILE_DISPOSITION_DELETE | windows.FILE_DISPOSITION_IGNORE_READONLY_ATTRIBUTE)
	err := setInfo(h, windows.FileDispositionInfoEx, unsafe.Pointer(&flags), int(unsafe.Sizeof(flags)))
	if !isUnknown(err) {
		return err
	}
	flags = windows.FILE_DISPOSITION_DELETE
	return setInfo(h, windows.FileDispositionInfo, unsafe.Pointer(&flags), int(unsafe.Sizeof(flags)))
}

func setInfo(h *Held, class uint32, info unsafe.Pointer, size int) error {
	return windows.SetFileInformationByHandle(windows.Handle(h.f.Fd()), class, (*byte)(info), uint32(size))
}

func isAnyOf(err error, codes ...windows.Errno) bool {
	return slices.ContainsFunc(codes, func(code windows.Errno) bool { return errors.Is(err, code) })
}

func isUnknown(err error) bool {
	return isAnyOf(err, windows.ERROR_INVALID_PARAMETER, windows.ERROR_INVALID_FUNCTION, windows.ERROR_NOT_SUPPORTED, windows.ERROR_CALL_NOT_IMPLEMENTED)
}

func isBusy(err error) bool {
	return isAnyOf(err, windows.ERROR_ACCESS_DENIED, windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION, windows.ERROR_VIRUS_INFECTED)
}
