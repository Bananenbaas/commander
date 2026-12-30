// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/windows"
)

type Feature struct {
	h windows.Handle
}

func OpenFeature(path string) (*Feature, error) {
	for _, p := range []*windows.LazyProc{procHidDSetFeature, procHidDGetFeature} {
		if err := p.Find(); err != nil {
			return nil, fmt.Errorf("device: %w", err)
		}
	}
	h, err := openRW(path)
	if err == nil {
		return &Feature{h: h}, nil
	}
	p, perr := windows.UTF16PtrFromString(path)
	if perr != nil {
		return nil, perr
	}
	h, err0 := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err0 != nil {
		return nil, fmt.Errorf("device: open collection: %w", err)
	}
	return &Feature{h: h}, nil
}

func (f *Feature) SetFeature(buf []byte) error { return hidSetFeature(f.h, buf) }

func (f *Feature) GetFeature(buf []byte) error { return hidGetFeature(f.h, buf) }

func (f *Feature) GetFeatureCount(buf []byte) (int, error) {
	const ioctlHIDGetFeature = 0x000b0192
	if len(buf) == 0 {
		return 0, windows.ERROR_INVALID_PARAMETER
	}
	o, err := newOverlapped(len(buf))
	if err != nil {
		return 0, err
	}
	defer o.free()
	copy(o.buf, buf)
	err = windows.DeviceIoControl(f.h, ioctlHIDGetFeature, nil, 0, &o.buf[0], uint32(len(o.buf)), &o.n, &o.ov)
	if err == windows.ERROR_IO_PENDING {
		err = windows.GetOverlappedResult(f.h, &o.ov, &o.n, true)
	}
	runtime.KeepAlive(o)
	if err != nil {
		return 0, err
	}
	copy(buf, o.buf)
	return int(o.n), nil
}

func (f *Feature) Close() error { return windows.CloseHandle(f.h) }
