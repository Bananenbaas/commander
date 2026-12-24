// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package winsvc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/Bananenbaas/commander/screen/internal/procs"
)

type app struct {
	name    string
	folder  string
	starter string
	root    registry.Key
	key     string
	value   string
}

func rgbFusion() (app, error) {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFilesX86, 0)
	if err != nil {
		return app{}, fmt.Errorf("winsvc: the programs folder: %w", err)
	}
	return app{
		name:    procs.RGBFusionApp,
		folder:  filepath.Join(programs, "GIGABYTE", "RGBFusion"),
		starter: "RunLed.exe",
		root:    registry.LOCAL_MACHINE,
		key:     `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`,
		value:   "SelLed",
	}, nil
}

func (a app) state() (State, error) {
	ids, err := procs.Here(a.name)
	if err != nil {
		return State{}, fmt.Errorf("winsvc: looking for %s: %w", a.name, err)
	}
	st := State{Running: len(ids) > 0}
	for _, id := range ids {
		open, err := procs.HasWindow(id)
		if err != nil {
			return State{}, fmt.Errorf("winsvc: the windows of %s: %w", a.name, err)
		}
		st.Pending = st.Pending || open
	}
	if st.Start, err = a.readStartup(); err != nil {
		return State{}, fmt.Errorf("winsvc: the startup entry of %s: %w", a.name, err)
	}
	_, err = os.Stat(filepath.Join(a.folder, a.name))
	st.Installed = st.Running || err == nil
	return st, nil
}

func (a app) open() ([]process, error) {
	ids, err := procs.Here(a.name)
	if err != nil {
		return nil, err
	}
	var out []process
	for _, id := range ids {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, id)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			continue
		}
		if err != nil {
			return out, err
		}
		out = append(out, openProcess{id: id, h: h, path: filepath.Join(a.folder, a.name)})
	}
	return out, nil
}

func (a app) readStartup() (Start, error) {
	entry, err := a.startup(registry.QUERY_VALUE)
	if err != nil {
		return StartOther, err
	}
	defer entry.close()
	return entry.read()
}

func (a app) openStartup() (startup, error) {
	return a.startup(registry.QUERY_VALUE | registry.SET_VALUE)
}

type startupKey struct {
	app app
	k   registry.Key
}

func (a app) startup(access uint32) (startupKey, error) {
	k, err := registry.OpenKey(a.root, a.key, access)
	if errors.Is(err, registry.ErrNotExist) {
		return startupKey{app: a}, nil
	}
	return startupKey{app: a, k: k}, err
}

func (s startupKey) read() (Start, error) {
	if s.k == 0 {
		return StartManual, nil
	}
	a := s.app
	command, _, err := s.k.GetStringValue(a.value)
	switch {
	case errors.Is(err, registry.ErrNotExist):
		return StartManual, nil
	case errors.Is(err, registry.ErrUnexpectedType):
		return StartOther, nil
	case err != nil:
		return StartOther, err
	case starts(command, filepath.Join(a.folder, a.starter)):
		return StartAuto, nil
	}
	return StartOther, nil
}

func (s startupKey) remove() error {
	if err := s.k.DeleteValue(s.app.value); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func (s startupKey) close() {
	if s.k != 0 {
		s.k.Close()
	}
}

type openProcess struct {
	id   uint32
	h    windows.Handle
	path string
}

func (r openProcess) expected() (bool, error) {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(r.h, 0, &buf[0], &n); err != nil {
		return false, err
	}
	if same, err := samePath(windows.UTF16ToString(buf[:n]), r.path); err != nil || !same {
		return false, err
	}
	return procs.InThisSession(r.id)
}

var procCompareStringOrdinal = windows.NewLazySystemDLL("kernel32.dll").NewProc("CompareStringOrdinal")

func samePath(a, b string) (bool, error) {
	const equal, all, ignoreCase = 2, ^uintptr(0), 1
	pa, err := windows.UTF16PtrFromString(a)
	if err != nil {
		return false, err
	}
	pb, err := windows.UTF16PtrFromString(b)
	if err != nil {
		return false, err
	}
	r, _, err := procCompareStringOrdinal.Call(uintptr(unsafe.Pointer(pa)), all, uintptr(unsafe.Pointer(pb)), all, ignoreCase)
	if r == 0 {
		return false, err
	}
	return r == equal, nil
}

func (r openProcess) hasWindow() (bool, error) { return procs.HasWindow(r.id) }

func (r openProcess) end() error { return windows.TerminateProcess(r.h, 1) }

func (r openProcess) ended() (bool, error) {
	ev, err := windows.WaitForSingleObject(r.h, 0)
	return ev == windows.WAIT_OBJECT_0, err
}

func (r openProcess) close() { windows.CloseHandle(r.h) }
