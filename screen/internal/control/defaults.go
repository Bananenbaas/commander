// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// deviceKB7 is the only device the calls for the defaults know. The argument
// is there so that other devices can use the same calls later.
const deviceKB7 = "kb7"

// notAvailableText answers a call for the defaults that Commander gave no
// function for.
const notAvailableText = "Not available."

// takenLayout is how the date of the defaults is given to the window.
const takenLayout = "2006-01-02"

// defaultsDevice checks the argument of a call for the defaults: none, or a
// device that is the KB7.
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

// confirmedReset refuses a factoryReset call that does not carry confirmed:
// the window sets it only from the button of its question, so the reset is
// never sent without the user's yes to it.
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

// notAvailable is the answer of a call for the defaults without its function.
func notAvailable() map[string]any {
	return map[string]any{"ok": false, "error": notAvailableText}
}

type defaultsInfoOut struct {
	Device string `json:"device"`
	// Exists is false while Commander has no defaults for the keyboard: it
	// saves them before its first write.
	Exists bool `json:"exists"`
	// Taken is the local date the defaults were saved, "" without defaults
	// and for the builtin ones, which were never read from the keyboard.
	Taken string `json:"taken"`
	// Kind is defaults.KindFactory, KindFound or KindBuiltin, "" without
	// defaults.
	Kind string `json:"kind"`
	Rest bool   `json:"rest"`
	// RestKind is defaults.RestDefaults, defaults.RestAsIs or
	// defaults.RestFactory while Rest is set, "" otherwise and when the
	// marker could not be read.
	RestKind string `json:"restKind"`
	Changed  bool   `json:"changed"`
	// Busy is set while Commander works on the keyboard: an apply, or the
	// defaults being written back or read.
	Busy bool `json:"busy"`
}

// defaultsInfo answers the "defaults" call: what the defaults of the keyboard
// are, and whether Commander leaves the keyboard alone (rest), found it
// changed or is busy with it. It reads the folder and never the keyboard.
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

// defaultsRequest answers one of the calls that hand a request for the
// defaults to Commander: ask is nil when Commander gave no function for it.
// The answer only says that the request was handed over; how it ended comes
// with the state.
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
