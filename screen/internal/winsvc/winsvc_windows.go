// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package winsvc

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// stopWait is the longest wait for a service to report that it stopped;
// stopPoll is the time between two looks.
const (
	stopWait = 20 * time.Second
	stopPoll = 250 * time.Millisecond
)

// System is Windows' service control manager.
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

// stopped reports whether the service is stopped.
func stopped(h windows.Handle) (bool, error) {
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(h, &st); err != nil {
		return false, err
	}
	return st.CurrentState == windows.SERVICE_STOPPED, nil
}

// startType reads the service's start type from its configuration.
func startType(h windows.Handle) (uint32, error) {
	// The buffer is made of 8 byte words: Windows needs it aligned, and
	// crashes the program on a byte buffer that happens to sit elsewhere.
	buf := make([]uint64, 128)
	for {
		var need uint32
		size := uint32(len(buf) * 8)
		cfg := (*windows.QUERY_SERVICE_CONFIG)(unsafe.Pointer(&buf[0]))
		err := windows.QueryServiceConfig(h, cfg, size, &need)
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
func setStart(h windows.Handle, start uint32) error {
	return windows.ChangeServiceConfig(h, windows.SERVICE_NO_CHANGE, start, windows.SERVICE_NO_CHANGE, nil, nil, nil, nil, nil, nil, nil)
}

func (scm) State(name string) (State, error) {
	h, done, found, err := open(name, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil || !found {
		return State{}, err
	}
	defer done()
	off, err := stopped(h)
	if err != nil {
		return State{}, fmt.Errorf("winsvc: the status of %s: %w", name, err)
	}
	st := State{Installed: true, Running: !off}
	start, err := startType(h)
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

// Off stops the service first and changes its start only once it has
// stopped, so a stop that fails leaves the configuration as it was. When
// the start cannot be set after that, a service that ran is started again.
func (scm) Off(name string) error {
	h, done, found, err := open(name, switchAccess)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("winsvc: Windows has no service %s", name)
	}
	defer done()
	off, err := stopped(h)
	if err != nil {
		return fmt.Errorf("winsvc: the status of %s: %w", name, err)
	}
	ran := !off
	if ran {
		var st windows.SERVICE_STATUS
		if err := windows.ControlService(h, windows.SERVICE_CONTROL_STOP, &st); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return fmt.Errorf("winsvc: stop %s: %w", name, err)
		}
		for end := time.Now().Add(stopWait); ; {
			if off, err = stopped(h); err != nil {
				return fmt.Errorf("winsvc: the status of %s: %w", name, err)
			}
			if off {
				break
			}
			if time.Now().After(end) {
				return fmt.Errorf("winsvc: %s did not stop within %v", name, stopWait)
			}
			time.Sleep(stopPoll)
		}
	}
	if err := setStart(h, windows.SERVICE_DEMAND_START); err != nil {
		if ran {
			windows.StartService(h, 0, nil)
		}
		return fmt.Errorf("winsvc: set the start of %s to manual: %w", name, err)
	}
	return nil
}

// On sets the start to automatic and starts the service. When it does not
// start, the start goes back to what it was.
func (scm) On(name string) error {
	h, done, found, err := open(name, switchAccess)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("winsvc: Windows has no service %s", name)
	}
	defer done()
	was, err := startType(h)
	if err != nil {
		return fmt.Errorf("winsvc: the configuration of %s: %w", name, err)
	}
	if err := setStart(h, windows.SERVICE_AUTO_START); err != nil {
		return fmt.Errorf("winsvc: set the start of %s to automatic: %w", name, err)
	}
	if err := windows.StartService(h, 0, nil); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		setStart(h, was)
		return fmt.Errorf("winsvc: start %s: %w", name, err)
	}
	return nil
}
