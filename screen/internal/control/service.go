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

// The states of a service in the answers: it runs, it is as Commander's
// switch off leaves it (not running, started only when asked), it is a
// program that ended but still starts with Windows after a switch off, or
// anything else, for which the window shows nothing.
const (
	serviceRunning = "running"
	serviceOff     = "off"
	serviceStarts  = "starts"
	serviceNone    = "none"
)

// The kinds of a switch that failed, in the answer's failure: the user did
// not allow it at Windows' permission prompt, the service does not respond
// (winsvc.SwitchError.NotResponding), or anything else. The window words
// what it shows itself, per kind.
const (
	failRefused       = "refused"
	failNotResponding = "notResponding"
	failOther         = "other"
)

// serviceSettle is how long Commander leaves a service alone after a switch
// that may have sent it a control, whether the switch worked or failed: no
// switch of it reaches the run with administrator rights before that time
// is over, whatever the window asks. Only a switch that is known to have
// sent nothing is not followed by it (settles).
//
// The length is an assumption, not a measurement. What was measured on
// 2026-12-09 is only that a stop one to three seconds after Base Camp's
// service was started crashed the service in its stop, after which it
// refused every control until its process was ended. 10 seconds is a margin
// over that; the shortest safe time is not known and can be measured later.
// That a service is just as fragile after a switch that failed is assumed
// too.
const serviceSettle = 10 * time.Second

// serviceHoldUnended is how long Commander leaves a service alone after it
// stopped waiting for the run with administrator rights
// (winsvc.ErrRunNotEnded): that run may still be switching the service, for
// at most winsvc.LongestSwitch from its start, and the service then settles.
// Counted from when Commander stopped waiting, it is longer than needed.
const serviceHoldUnended = winsvc.LongestSwitch + serviceSettle

// settleAfter is how long Commander leaves a service alone after a switch
// that failed with err: 0 when the switch is known to have sent the service
// nothing (the user refused the prompt; the service was starting or
// stopping; it could not be opened or read), serviceHoldUnended when the run
// with administrator rights may still go on, and serviceSettle otherwise.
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

// serviceOf finds the service of a call's device argument in the table of
// winsvc. The window never names a service: the table decides which one a
// device has, so no call can reach another.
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

// serviceState reads the service for an answer: its state as the window
// knows it, and whether it is starting or stopping. A state that cannot be
// read is logged and shown as nothing.
func (s *Service) serviceState(svc winsvc.Service) (state string, pending bool) {
	st, err := s.d.ServiceState(svc.Name)
	if err != nil {
		s.logf("service %s: %v", svc.Name, err)
		return serviceNone, false
	}
	if svc.Program && s.stillStarts(svc.Name, st, false) {
		return serviceStarts, false
	}
	switch {
	case st.Installed && st.Running:
		return serviceRunning, st.Pending
	case st.SwitchedOff():
		return serviceOff, false
	}
	return serviceNone, false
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

// serviceWait says whether Commander leaves the service alone now, and for
// how long more when that is known: a switch of it runs (time not known),
// or a switch of it may have sent it a control less than serviceSettle ago
// (longer after a run Commander stopped waiting for).
func (s *Service) serviceWait(name string) (busy bool, left time.Duration) {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if left := s.svcUntil[name].Sub(s.now()); left > 0 {
		return true, left
	}
	return s.svcRunning[name], 0
}

// serviceAnswer is the state of the service as every answer about it
// carries it: the state, and busy while Commander does not switch it (a
// switch runs, it settles, or it is starting or stopping), with busyMs the
// milliseconds until it settled when that is known, else 0.
func (s *Service) serviceAnswer(svc winsvc.Service, out map[string]any) map[string]any {
	state, pending := s.serviceState(svc)
	busy, left := s.serviceWait(svc.Name)
	if pending && !busy {
		busy = true
	}
	out["state"] = state
	out["busy"] = busy
	out["busyMs"] = left.Milliseconds()
	return out
}

// serviceCall answers the service call: the state of the service that
// belongs to a device. It only reads.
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

// serviceHelp answers the serviceHelp call, which the window makes only
// from the "?" button of a service's notice: the section about the
// device's service in docs/vendor-services.md opens in the user's browser,
// through Deps.Open as the openFolder and openLog calls open theirs. The
// window names the device, never an address: the table gives the page and
// the anchor, so no call can open anything else. It reads and switches
// nothing.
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

// failureOf is the kind of a switch that failed with err.
func failureOf(err error) string {
	if errors.Is(err, winsvc.ErrRefused) {
		return failRefused
	}
	var se *winsvc.SwitchError
	if errors.As(err, &se) && se.NotResponding() {
		return failNotResponding
	}
	return failOther
}

// switchService answers the switchService call, which the window makes
// only from its two buttons: the service of the device is switched off
// (stopped, its start set to manual) or back on (its start automatic,
// started), by Commander started with administrator rights for that one
// change. Nothing else calls Deps.SwitchService.
//
// A service is never sent a switch it is not ready for: while a switch of
// it runs, for serviceSettle after a switch that may have sent it a
// control (settleAfter), and while it is
// starting or stopping, the call answers ok false and busy true, and the
// run with administrator rights is not started. This holds whatever the
// window does: a second window, a window opened anew, a double click.
//
// After a switch off of the G703's service the G703 is put in control of
// its own lamps again; a failure there is logged and does not fail the
// switch. After RGB Fusion ended the motherboard gets its saved lighting once
// more. A switch of another device's service sends no device anything.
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
	// The answer is read once the switch is no longer running: it says busy
	// only while the service settles or is starting or stopping.
	return s.serviceAnswer(svc, out), nil
}

// runSwitch makes the switch for switchService, while svcRunning holds the
// service, and gives the answer without the state.
func (s *Service) runSwitch(svc winsvc.Service, on bool, word string) map[string]any {
	// One switch at a time: a switch of another service waits for the
	// first.
	s.serviceMu.Lock()
	defer s.serviceMu.Unlock()
	state, pending := s.serviceState(svc)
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
	if err := s.d.SwitchService(svc.Name, on); err != nil {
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

// settle leaves the service alone for d from now.
func (s *Service) settle(name string, d time.Duration) {
	s.svcMu.Lock()
	s.svcUntil[name] = s.now().Add(d)
	s.svcMu.Unlock()
}
