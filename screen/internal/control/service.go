// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const (
	serviceRunning    = "running"
	serviceOff        = "off"
	serviceAutomatic  = "automatic"
	serviceUnreadable = "unreadable"
	serviceStarts     = "starts"
	serviceNone       = "none"
)

const (
	failRefused       = "refused"
	failNotResponding = "notResponding"
	failOther         = "other"
)

const serviceSettle = 10 * time.Second

const serviceHoldUnended = winsvc.LongestSwitch + serviceSettle

func settleAfter(err error) time.Duration {
	if errors.Is(err, winsvc.ErrRefused) {
		return 0
	}
	if errors.Is(err, winsvc.ErrRunNotEnded) {
		return serviceHoldUnended
	}
	var se *winsvc.SwitchError
	if errors.As(err, &se) && (se.Pending || se.Step == winsvc.StepOpen || se.Step == winsvc.StepStatus) {
		return 0
	}
	return serviceSettle
}

func serviceOf(call string, args json.RawMessage) (winsvc.Service, error) {
	var a struct {
		Device *string `json:"device"`
	}
	if noArgs(args) {
		return winsvc.Service{}, fmt.Errorf("%s: no device", call)
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return winsvc.Service{}, fmt.Errorf("%s: bad arguments: %w", call, err)
	}
	if a.Device == nil {
		return winsvc.Service{}, fmt.Errorf("%s: no device", call)
	}
	svc, ok := winsvc.ForDevice(*a.Device)
	if !ok {
		return winsvc.Service{}, fmt.Errorf("%s: no service for device %q", call, *a.Device)
	}
	return svc, nil
}

func (s *Service) serviceState(svc winsvc.Service) (state string, pending bool, manual bool) {
	st, err := s.d.ServiceState(svc.Name)
	if err != nil {
		s.logf("service %s: %v", svc.Name, err)
		if !svc.Program {
			return serviceUnreadable, false, false
		}
		return serviceNone, false, false
	}
	if svc.Program && s.stillStarts(svc.Name, st, false) {
		return serviceStarts, false, false
	}
	switch {
	case st.Installed && st.Running:
		return serviceRunning, st.Pending, !svc.Program && st.Start == winsvc.StartManual
	case st.SwitchedOff():
		return serviceOff, false, false
	case !svc.Program && st.Installed && (st.Start == winsvc.StartAuto || st.Start == winsvc.StartDelayed):
		return serviceAutomatic, false, false
	}
	return serviceNone, false, false
}

func (s *Service) stillStarts(name string, st winsvc.State, switched bool) bool {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	left := st.Installed && !st.Running && st.Start == winsvc.StartAuto
	s.svcStarts[name] = left && (switched || s.svcStarts[name])
	return s.svcStarts[name]
}

func (s *Service) forgetStarts(name string) {
	s.svcMu.Lock()
	delete(s.svcStarts, name)
	s.svcMu.Unlock()
}

func (s *Service) serviceWait(name string) (busy bool, left time.Duration) {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if left := s.svcUntil[name].Sub(s.now()); left > 0 {
		return true, left
	}
	return s.svcRunning[name], 0
}

func (s *Service) serviceAnswer(svc winsvc.Service, out map[string]any) map[string]any {
	state, pending, manual := s.serviceState(svc)
	if manual {
		out["manual"] = true
	}
	busy, left := s.serviceWait(svc.Name)
	if pending && !busy {
		busy = true
	}
	out["state"] = state
	out["busy"] = busy
	out["busyMs"] = left.Milliseconds()
	return out
}

func (s *Service) serviceCall(args json.RawMessage) (any, error) {
	svc, err := serviceOf("service", args)
	if err != nil {
		return nil, err
	}
	if s.d.ServiceState == nil || s.switchedOff(svc.Device) {
		return notAvailable(), nil
	}
	return s.serviceAnswer(svc, map[string]any{"ok": true, "device": svc.Device, "service": svc.Display}), nil
}

func (s *Service) serviceHelp(args json.RawMessage) (any, error) {
	svc, err := serviceOf("serviceHelp", args)
	if err != nil {
		return nil, err
	}
	if s.switchedOff(svc.Device) {
		return notAvailable(), nil
	}
	if err := s.d.Open(svc.HelpURL()); err != nil {
		return nil, fmt.Errorf("serviceHelp: %w", err)
	}
	return nil, nil
}

func failureOf(err error) string {
	if errors.Is(err, winsvc.ErrRefused) {
		return failRefused
	}
	var se *winsvc.SwitchError
	if errors.As(err, &se) && se.NotResponding() {
		if se.Also != nil && (se.Step == winsvc.StepStop || se.Step == winsvc.StepStopWait) {
			return "manualFailed"
		}
		if se.Step == winsvc.StepSetStart || se.Step == winsvc.StepStopWait && !se.Timeout {
			return failOther
		}
		return failNotResponding
	}
	return failOther
}

func (s *Service) switchService(args json.RawMessage) (any, error) {
	svc, err := serviceOf("switchService", args)
	if err != nil {
		return nil, err
	}
	var a struct {
		On *bool `json:"on"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("switchService: bad arguments: %w", err)
	}
	if a.On == nil {
		return nil, errors.New("switchService: no on or off")
	}
	on := *a.On
	if on && svc.Program {
		return nil, fmt.Errorf("switchService: %w: %s", winsvc.ErrOnlyOff, svc.Name)
	}
	if s.d.ServiceState == nil || s.d.SwitchService == nil || s.switchedOff(svc.Device) {
		return notAvailable(), nil
	}
	word := "off"
	if on {
		word = "on"
	}
	s.logf("switchService asked in the window: %s %s", svc.Name, word)

	s.svcMu.Lock()
	if s.svcRunning[svc.Name] || s.now().Before(s.svcUntil[svc.Name]) {
		s.svcMu.Unlock()
		s.logf("service %s not switched %s: a switch of it runs or ended less than %v ago", svc.Name, word, serviceSettle)
		return s.serviceAnswer(svc, map[string]any{"ok": false}), nil
	}
	s.svcRunning[svc.Name] = true
	s.svcMu.Unlock()
	out := func() map[string]any {
		defer func() {
			s.svcMu.Lock()
			delete(s.svcRunning, svc.Name)
			s.svcMu.Unlock()
		}()
		return s.runSwitch(svc, on, word)
	}()
	return s.serviceAnswer(svc, out), nil
}

func (s *Service) runSwitch(svc winsvc.Service, on bool, word string) map[string]any {
	s.serviceMu.Lock()
	defer s.serviceMu.Unlock()
	state, pending, _ := s.serviceState(svc)
	if pending {
		if svc.Program {
			s.logf("%s not switched off: its window is open", svc.Name)
		} else {
			s.logf("service %s not switched %s: it is starting or stopping", svc.Name, word)
		}
		return map[string]any{"ok": false}
	}
	if svc.Program {
		return s.endProgram(svc, state == serviceStarts)
	}
	err := s.d.SwitchService(svc.Name, on)
	if err == nil && !on {
		actual, _, _ := s.serviceState(svc)
		if actual != serviceOff {
			err = fmt.Errorf("service state after Off: %s", actual)
		}
	}
	if err != nil {
		s.logf("service %s not switched %s: %v", svc.Name, word, err)
		if d := settleAfter(err); d > 0 {
			s.settle(svc.Name, d)
		}
		return map[string]any{"ok": false, "failure": failureOf(err)}
	}
	s.settle(svc.Name, serviceSettle)
	s.logf("service %s switched %s", svc.Name, word)
	if mo := s.mouseOwner(); !on && svc.Device == mouse.ID && mo != nil {
		mo.GiveLampsBack()
	}
	return map[string]any{"ok": true, "on": on}
}

func (s *Service) endProgram(svc winsvc.Service, ended bool) map[string]any {
	err := s.d.SwitchService(svc.Name, false)
	st, readErr := s.d.ServiceState(svc.Name)
	if readErr == nil {
		s.stillStarts(svc.Name, st, true)
	}
	if !errors.Is(err, winsvc.ErrRefused) {
		if readErr == nil && !st.Running && !ended && svc.Device == deviceBoard {
			s.sendBoardAgain()
		}
		if err == nil {
			err = leftOf(st, readErr)
		}
	}
	if err == nil {
		s.logf("%s switched off", svc.Name)
		return map[string]any{"ok": true, "on": false}
	}
	s.logf("%s not switched off: %v", svc.Name, err)
	if errors.Is(err, winsvc.ErrRunNotEnded) {
		s.settle(svc.Name, serviceHoldUnended)
	}
	var se *winsvc.SwitchError
	if errors.As(err, &se) && se.WindowOpen() {
		return map[string]any{"ok": false}
	}
	return map[string]any{"ok": false, "failure": failureOf(err)}
}

func leftOf(st winsvc.State, err error) error {
	switch {
	case err != nil:
		return fmt.Errorf("checking it afterwards: %w", err)
	case st.Running:
		return errors.New("it still runs")
	case st.Start != winsvc.StartManual:
		return errors.New("its startup entry is still there")
	}
	return nil
}

func (s *Service) sendBoardAgain() {
	owner, _, ok := s.boardOwner()
	if !ok {
		return
	}
	if _, err := owner.Send(context.Background()); err != nil {
		s.logf("control: the motherboard's lighting was not sent again: %v", err)
	}
}

func (s *Service) settle(name string, d time.Duration) {
	s.svcMu.Lock()
	s.svcUntil[name] = s.now().Add(d)
	s.svcMu.Unlock()
}
