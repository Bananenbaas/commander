// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

const deviceKB7 = "kb7"

const notAvailableText = "Not available."

const takenLayout = "2006-01-02"

func defaultsDevice(call string, args json.RawMessage) error {
	if noArgs(args) {
		return nil
	}
	var a struct {
		Device *string `json:"device"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return fmt.Errorf("%s: bad arguments: %w", call, err)
	}
	if a.Device != nil && *a.Device != deviceKB7 {
		return fmt.Errorf("%s: unknown device %q", call, *a.Device)
	}
	return nil
}

func confirmedReset(args json.RawMessage) error {
	var a struct {
		Confirmed bool `json:"confirmed"`
	}
	if !noArgs(args) {
		if err := json.Unmarshal(args, &a); err != nil {
			return fmt.Errorf("factoryReset: bad arguments: %w", err)
		}
	}
	if !a.Confirmed {
		return errors.New("factoryReset: not confirmed in the window's question")
	}
	return nil
}

func notAvailable() map[string]any {
	return map[string]any{"ok": false, "error": notAvailableText}
}

type defaultsInfoOut struct {
	Device   string `json:"device"`
	Exists   bool   `json:"exists"`
	Taken    string `json:"taken"`
	Kind     string `json:"kind"`
	Rest     bool   `json:"rest"`
	RestKind string `json:"restKind"`
	Changed  bool   `json:"changed"`
	Busy     bool   `json:"busy"`
}

func (s *Service) defaultsInfo(args json.RawMessage) (any, error) {
	if err := defaultsDevice("defaults", args); err != nil {
		return nil, err
	}
	if s.d.DefaultsInfo == nil {
		return notAvailable(), nil
	}
	info, ok, err := s.d.DefaultsInfo()
	if err != nil {
		return nil, fmt.Errorf("defaults: %w", err)
	}
	s.mu.Lock()
	st := s.st
	s.mu.Unlock()
	out := defaultsInfoOut{
		Device:   deviceKB7,
		Rest:     st.Rest,
		RestKind: st.RestKind,
		Changed:  st.Changed,
		Busy:     st.Phase == supervisor.Applying,
	}
	if ok {
		out.Exists, out.Kind = true, info.Kind
		if !info.Taken.IsZero() {
			out.Taken = info.Taken.Local().Format(takenLayout)
		}
	}
	return out, nil
}

func (s *Service) defaultsRequest(call string, args json.RawMessage, ask func()) (any, error) {
	if err := defaultsDevice(call, args); err != nil {
		return nil, err
	}
	if ask == nil {
		return notAvailable(), nil
	}
	s.logf("%s asked in the window", call)
	ask()
	return map[string]any{"ok": true}, nil
}
