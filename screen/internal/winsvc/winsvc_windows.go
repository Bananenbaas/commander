// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package winsvc

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// System is Windows' service control manager, and Windows itself for a
// program.
func System() Backend { return scm{} }

type scm struct{}

// open opens the service with the access rights asked for; done closes
// what was opened. found is false, without an error, when Windows has no
// service of that name.
func open(name string, access uint32) (h windows.Handle, done func(), found bool, err error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, nil, false, err
	}
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, nil, false, fmt.Errorf("winsvc: the service control manager: %w", err)
	}
	h, err = windows.OpenService(m, n, access)
	if err != nil {
		windows.CloseServiceHandle(m)
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return 0, nil, false, nil
		}
		return 0, nil, false, fmt.Errorf("winsvc: open %s: %w", name, err)
	}
	return h, func() {
		windows.CloseServiceHandle(h)
		windows.CloseServiceHandle(m)
	}, true, nil
}

// handle is a service opened through the service control manager, as the
// switch of switch.go asks it.
type handle struct{ h windows.Handle }

func (s handle) status() (uint32, error) {
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(s.h, &st); err != nil {
		return 0, err
	}
	return st.CurrentState, nil
}

// startType reads the service's start type from its configuration.
func (s handle) startType() (uint32, error) {
	// The buffer is made of 8 byte words: Windows needs it aligned, and
	// crashes the program on a byte buffer that happens to sit elsewhere.
	buf := make([]uint64, 128)
	for {
		var need uint32
		size := uint32(len(buf) * 8)
		cfg := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
		err := windows.QueryServiceConfig(s.h, cfg, size, &need)
		if err == nil {
			return cfg.StartType, nil
		}
		if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) || need <= size {
			return 0, err
		}
		buf = make([]uint64, (need+7)/8)
	}
}

// setStart changes only the service's start type.
func (s handle) setStart(start uint32) error {
	return windows.ChangeServiceConfig(s.h, windows.SERVICE_NO_CHANGE, start, windows.SERVICE_NO_CHANGE, nil, nil, nil, nil, nil, nil, nil)
}

func (s handle) stop() error {
	var st windows.SERVICE_STATUS
	return windows.ControlService(s.h, windows.SERVICE_CONTROL_STOP, &st)
}

func (s handle) start() error {
	return windows.StartService(s.h, 0, nil)
}

func (scm) State(name string) (State, error) {
	if s, _ := Lookup(name); s.Program {
		a, err := rgbFusion()
		if err != nil {
			return State{}, err
		}
		return a.state()
	}
	h, done, found, err := open(name, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil || !found {
		return State{}, err
	}
	defer done()
	cur, err := handle{h}.status()
	if err != nil {
		return State{}, fmt.Errorf("winsvc: the status of %s: %w", name, err)
	}
	st := State{Installed: true, Running: cur != windows.SERVICE_STOPPED, Pending: pendingState(cur)}
	start, err := handle{h}.startType()
	if err != nil {
		return State{}, fmt.Errorf("winsvc: the configuration of %s: %w", name, err)
	}
	switch start {
	case windows.SERVICE_AUTO_START:
		st.Start = StartAuto
	case windows.SERVICE_DEMAND_START:
		st.Start = StartManual
	case windows.SERVICE_DISABLED:
		st.Start = StartDisabled
	}
	return st, nil
}

// switchAccess is what Off and On ask of the service.
const switchAccess = windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG |
	windows.SERVICE_STOP | windows.SERVICE_START | windows.SERVICE_CHANGE_CONFIG

// openForSwitch opens the service for Off and On. A failure is a
// *SwitchError of the step open; a service Windows does not have is
// ERROR_SERVICE_DOES_NOT_EXIST.
func openForSwitch(name string) (handle, func(), error) {
	h, done, found, err := open(name, switchAccess)
	if err != nil {
		return handle{}, nil, failed(StepOpen, err)
	}
	if !found {
		return handle{}, nil, failed(StepOpen, syscall.Errno(windows.ERROR_SERVICE_DOES_NOT_EXIST))
	}
	return handle{h}, done, nil
}

// Off: see switchOff, and endProgram for a program.
func (scm) Off(name string) error {
	if s, _ := Lookup(name); s.Program {
		a, err := rgbFusion()
		if err != nil {
			return failed(StepFind, err)
		}
		return endProgram(a, realClock)
	}
	h, done, err := openForSwitch(name)
	if err != nil {
		return err
	}
	defer done()
	return switchOff(h, realClock)
}

// On: see switchOn.
func (scm) On(name string) error {
	h, done, err := openForSwitch(name)
	if err != nil {
		return err
	}
	defer done()
	return switchOn(h, realClock)
}
