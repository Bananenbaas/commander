// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type fileBasicInfo struct {
	created, accessed, written, changed windows.Filetime
	attributes                          uint32
	_                                   uint32
}

func changeOf(path string) (changed time.Time, id uint64, err error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return time.Time{}, 0, err
	}
	h, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return time.Time{}, 0, err
	}
	defer windows.CloseHandle(h)
	var file windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &file); err != nil {
		return time.Time{}, 0, err
	}
	var basic fileBasicInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err != nil {
		return time.Time{}, 0, err
	}
	id = uint64(file.FileIndexHigh)<<32 | uint64(file.FileIndexLow)
	if basic.changed == (windows.Filetime{}) {
		return time.Time{}, id, nil
	}
	return time.Unix(0, basic.changed.Nanoseconds()), id, nil
}
