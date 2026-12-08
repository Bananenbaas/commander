// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

// The texts of a service switch that did not go through, as approved in
// docs/design/g703-lighting.md and, for the Base Camp service of the
// DisplayPad, docs/design/displaypad.md. The window words what it shows
// itself; these say the same for anyone reading the answer.
const (
	serviceOffFailed = "The service could not be switched off. Nothing was changed."
	serviceOnFailed  = "The service could not be switched back on. Nothing was changed."
)

// The states of a service in the answers: it runs, it is as Commander's
// switch off leaves it (not running, started only when asked), or anything
// else, for which the window shows nothing.
const (
	serviceRunning = "running"
	serviceOff     = "off"
	serviceNone    = "none"
)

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

// serviceState reads the service for an answer. A state that cannot be read
// is logged and shown as nothing.
func (s *Service) serviceState(svc winsvc.Service) string {
	st, err := s.d.ServiceState(svc.Name)
	if err != nil {
		s.logf("service %s: %v", svc.Name, err)
		return serviceNone
	}
	switch {
	case st.Installed && st.Running:
		return serviceRunning
	case st.SwitchedOff():
		return serviceOff
	}
	return serviceNone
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
	return map[string]any{"ok": true, "device": svc.Device, "service": svc.Display, "state": s.serviceState(svc)}, nil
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

// switchService answers the switchService call, which the window makes
// only from its two buttons: the service of the device is switched off
// (stopped, its start set to manual) or back on (its start automatic,
// started), by Commander started with administrator rights for that one
// change. Nothing else calls Deps.SwitchService.
//
// After a switch off of the G703's service the G703 is put in control of
// its own lamps again; a failure there is logged and does not fail the
// switch. A switch of another device's service sends no device anything.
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
	if s.d.ServiceState == nil || s.d.SwitchService == nil || s.switchedOff(svc.Device) {
		return notAvailable(), nil
	}
	// One switch at a time: a second click waits for the first.
	s.serviceMu.Lock()
	defer s.serviceMu.Unlock()
	word, failed := "off", serviceOffFailed
	if on {
		word, failed = "on", serviceOnFailed
	}
	s.logf("switchService asked in the window: %s %s", svc.Name, word)
	if err := s.d.SwitchService(svc.Name, on); err != nil {
		s.logf("service %s not switched %s: %v", svc.Name, word, err)
		return map[string]any{"ok": false, "error": failed, "state": s.serviceState(svc)}, nil
	}
	s.logf("service %s switched %s", svc.Name, word)
	if mo := s.mouseOwner(); !on && svc.Device == mouse.ID && mo != nil {
		mo.GiveLampsBack()
	}
	return map[string]any{"ok": true, "on": on, "state": s.serviceState(svc)}, nil
}
