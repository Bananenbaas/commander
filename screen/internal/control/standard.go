// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

// deviceKB7 is the only device the calls for the standard know. The argument
// is there so that other devices can use the same calls later.
const deviceKB7 = "kb7"

// notAvailableText answers a call for the standard that Commander gave no
// function for.
const notAvailableText = "Not available."

// takenLayout is how the date of the standard is given to the window.
const takenLayout = "2006-01-02"

// standardDevice checks the argument of a call for the standard: none, or a
// device that is the KB7.
func standardDevice(call string, args json.RawMessage) error {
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

// notAvailable is the answer of a call for the standard without its function.
func notAvailable() map[string]any {
	return map[string]any{"ok": false, "error": notAvailableText}
}

type standardInfoOut struct {
	Device string `json:"device"`
	// Exists is false while Commander has no standard for the keyboard: it
	// takes one before its first write.
	Exists bool `json:"exists"`
	// Taken is the local date the standard was taken, "" without a standard
	// and for the builtin one, which was never read from the keyboard.
	Taken string `json:"taken"`
	// Kind is standard.KindFactory, KindFound or KindBuiltin, "" without a
	// standard.
	Kind    string `json:"kind"`
	Rest    bool   `json:"rest"`
	Changed bool   `json:"changed"`
	// Busy is set while Commander works on the keyboard: an apply, or the
	// standard being written back or read.
	Busy bool `json:"busy"`
}

// standardInfo answers the "standard" call: what the standard of the keyboard
// is, and whether Commander is at rest, found the keyboard changed or is busy
// with it. It reads the folder and never the keyboard.
func (s *Service) standardInfo(args json.RawMessage) (any, error) {
	if err := standardDevice("standard", args); err != nil {
		return nil, err
	}
	if s.d.StandardInfo == nil {
		return notAvailable(), nil
	}
	info, ok, err := s.d.StandardInfo()
	if err != nil {
		return nil, fmt.Errorf("standard: %w", err)
	}
	s.mu.Lock()
	st := s.st
	s.mu.Unlock()
	out := standardInfoOut{
		Device:  deviceKB7,
		Rest:    st.Rest,
		Changed: st.Changed,
		Busy:    st.Phase == supervisor.Applying,
	}
	if ok {
		out.Exists, out.Kind = true, info.Kind
		if !info.Taken.IsZero() {
			out.Taken = info.Taken.Local().Format(takenLayout)
		}
	}
	return out, nil
}

// standardRequest answers one of the calls that hand a request for the
// standard to Commander: ask is nil when Commander gave no function for it.
// The answer only says that the request was handed over; how it ended comes
// with the state.
func (s *Service) standardRequest(call string, args json.RawMessage, ask func()) (any, error) {
	if err := standardDevice(call, args); err != nil {
		return nil, err
	}
	if ask == nil {
		return notAvailable(), nil
	}
	s.logf("%s asked in the window", call)
	ask()
	return map[string]any{"ok": true}, nil
}
