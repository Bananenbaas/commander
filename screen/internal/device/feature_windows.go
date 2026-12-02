// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// Feature is one HID collection opened for feature reports only: no input
// report is read and no output report is written.
type Feature struct {
	h windows.Handle
}

// OpenFeature opens the collection at path (a path ListHID gave) for
// HidD_SetFeature and HidD_GetFeature. It asks for read and write access
// first. Windows keeps keyboard and mouse collections to itself and refuses
// that; such a collection is then opened without read or write access,
// which still allows feature reports.
func OpenFeature(path string) (*Feature, error) {
	// A missing function would make LazyProc.Call panic.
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

// SetFeature sends one feature report; buf[0] is its report id.
func (f *Feature) SetFeature(buf []byte) error { return hidSetFeature(f.h, buf) }

// GetFeature reads one feature report into buf; buf[0] is its report id
// and the length of buf the length asked for.
func (f *Feature) GetFeature(buf []byte) error { return hidGetFeature(f.h, buf) }

// Close closes the collection.
func (f *Feature) Close() error { return windows.CloseHandle(f.h) }
