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

func System() Backend { return scm{} }

type scm struct{}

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

type handle struct{ h windows.Handle }

func (s handle) status() (uint32, error) {
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(s.h, &st); err != nil {
		return 0, err
	}
	return st.CurrentState, nil
}

func (s handle) startType() (Start, error) {
	buf := make([]uint64, 128)
	for {
		var need uint32
		size := uint32(len(buf) * 8)
		cfg := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
		err := windows.QueryServiceConfig(s.h, cfg, size, &need)
		if err == nil {
			switch cfg.StartType {
			case windows.SERVICE_AUTO_START:
				var delayed, size uint32
				err := windows.QueryServiceConfig2(s.h, windows.SERVICE_CONFIG_DELAYED_AUTO_START_INFO, (*byte)(unsafe.Pointer(&delayed)), 4, &size)
				if err != nil {
					return StartOther, err
				}
				if delayed != 0 {
					return StartDelayed, nil
				}
				return StartAuto, nil
			case windows.SERVICE_DEMAND_START:
				return StartManual, nil
			case windows.SERVICE_DISABLED:
				return StartDisabled, nil
			}
			return StartOther, nil
		}
		if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) || need <= size {
			return 0, err
		}
		buf = make([]uint64, (need+7)/8)
	}
}

func (s handle) setStart(mode Start) error {
	start := uint32(windows.SERVICE_AUTO_START)
	if !mode.CanRestore() {
		return windows.ERROR_INVALID_PARAMETER
	}
	if mode == StartManual {
		start = windows.SERVICE_DEMAND_START
	}
	err := windows.ChangeServiceConfig(s.h, windows.SERVICE_NO_CHANGE, start, windows.SERVICE_NO_CHANGE, nil, nil, nil, nil, nil, nil, nil)
	if err != nil || mode == StartManual {
		return err
	}
	var delayed uint32
	if mode == StartDelayed {
		delayed = 1
	}
	return windows.ChangeServiceConfig2(s.h, windows.SERVICE_CONFIG_DELAYED_AUTO_START_INFO, (*byte)(unsafe.Pointer(&delayed)))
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
	st.Start = start
	return st, nil
}

const switchAccess = windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG |
	windows.SERVICE_STOP | windows.SERVICE_START | windows.SERVICE_CHANGE_CONFIG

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

func (scm) On(name string, mode Start) error {
	h, done, err := openForSwitch(name)
	if err != nil {
		return err
	}
	defer done()
	return switchOn(h, realClock, mode)
}
