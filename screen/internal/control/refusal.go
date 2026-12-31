// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func kb7Refused(st supervisor.State) bool {
	return st.Phase == supervisor.Running && st.Run.Refusal.Kind != device.NotRefused
}

type deviceInfo struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Known      bool         `json:"known"`
	Connected  bool         `json:"connected"`
	Renamed    bool         `json:"renamed,omitempty"`
	Status     string       `json:"status,omitempty"`
	Tone       string       `json:"tone,omitempty"`
	Held       bool         `json:"held,omitempty"`
	HeldLines  []string     `json:"heldLines,omitempty"`
	HeldHelp   *module.Help `json:"heldHelp,omitempty"`
	Refused    []string     `json:"refused,omitempty"`
	Unanswered bool         `json:"unanswered,omitempty"`
	Failed     bool         `json:"failed,omitempty"`
	Missing    string       `json:"missing,omitempty"`
	Battery    string       `json:"battery,omitempty"`
}

func (e *deviceInfo) refuse(n module.DeviceName, r device.Refusal) {
	switch r.Kind {
	case device.NotRefused:
		return
	case device.Failed, device.Silent:
		e.trouble(r.Kind)
		return
	}
	e.Known, e.Refused, e.Unanswered = true, module.RefusalLines(n, r), r.Kind == device.Incomplete
	if e.Status != "" {
		e.Status = "not in use"
		if e.Unanswered {
			e.Status = "not responding"
		}
	}
}

func (e *deviceInfo) trouble(kind device.RefusalKind) {
	if e.Connected || e.Held {
		return
	}
	e.Known, e.Failed, e.Unanswered = true, kind == device.Failed, kind == device.Silent
	if e.Status != "" {
		e.Status = map[device.RefusalKind]string{device.Failed: "error", device.Silent: "not responding"}[kind]
	}
}

func refusedCode(mo *mouse.Owner, code string) string {
	if code == "notFound" && mo.Refusal().Kind == device.Firmware {
		return "firmware"
	}
	return code
}

var mouseAgainEvery = 2 * time.Second

func (s *Service) checkMouseAgain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.mouseAgain != nil {
		return
	}
	s.mouseAgain = time.AfterFunc(mouseAgainEvery, func() {
		defer panics.Log()
		s.mu.Lock()
		s.mouseAgain = nil
		s.mu.Unlock()
		s.checkMouse()
	})
}

func (s *Service) DevicesChanged() {
	s.mu.Lock()
	refused := s.mouseRefusal.Kind != device.NotRefused
	s.mu.Unlock()
	if refused {
		s.checkMouse()
		s.checkMouseAgain()
	}
}
