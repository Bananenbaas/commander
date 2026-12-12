// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

// Moving and copying a button to another game profile or device, as
// docs/design/move-and-copy-buttons.md has it. placeButton works on the
// window's drafts and writes nothing; saveDeviceProfiles saves the sides it
// changed with one Save.

// The texts of a move or a copy to a game profile without a free place, as
// approved in docs/design/move-and-copy-buttons.md.
const (
	copyFullText = "Could not copy the button. All places of that game profile are taken."
	moveFullText = "Could not move the button. All places of that game profile are taken."
)

// kb7Places are the places of a KB7 profile in the order a button sent there
// takes the first free one: page 1, then 2, then 3, which has no position 11.
func kb7Places() [][2]int {
	var out [][2]int
	for page := 1; page <= 3; page++ {
		for p := 0; p < 12; p++ {
			if page == 3 && p == 11 {
				continue
			}
			out = append(out, [2]int{page, p})
		}
	}
	return out
}

// padPlaces are the DisplayPad's twelve keys, on its one page.
func padPlaces() [][2]int {
	out := make([][2]int, 0, layout.PadKeys)
	for p := 0; p < layout.PadKeys; p++ {
		out = append(out, [2]int{1, p})
	}
	return out
}

// errNoPlace is a target without a free place; its text is the mode's.
type errNoPlace struct{ mode string }

func (e errNoPlace) Error() string {
	if e.mode == "copy" {
		return copyFullText
	}
	return moveFullText
}

// placed is what place made of the two sides.
type placed struct {
	source, target []buttonJSON
	// labelDropped: the button went from the KB7 to the DisplayPad with a
	// label, which the DisplayPad does not show and was left out.
	labelDropped bool
	// page and position: where the button went in the target.
	page, position int
}

// place moves (mode "move") or copies (mode "copy") the button at page and
// position of source, a draft of device from, to the first free place of
// target, the buttons of a game profile of device to. states are the
// lighting states of the target: a state the target does not have is left
// out, as is every state on the DisplayPad, the KB7's label on the way to
// the DisplayPad, and a plugin value on the way to the KB7. With same,
// target is the source itself (a copy within one game profile) and the
// result's target is the whole draft. Nothing is changed when the target is
// full: the error is an errNoPlace.
func place(mode, from string, page, position int, source []buttonJSON, to string, target []buttonJSON, states []string, same bool) (placed, error) {
	if mode != "move" && mode != "copy" {
		return placed{}, fmt.Errorf("unknown mode %q", mode)
	}
	if same && mode != "copy" {
		return placed{}, errors.New("a button moves within its game profile by being dragged")
	}
	at := -1
	for i, b := range source {
		if b.Page == page && b.Position == position {
			at = i
		}
	}
	if at < 0 {
		return placed{}, fmt.Errorf("there is no button at page %d position %d", page, position)
	}
	if same {
		target = source
	}
	taken := map[[2]int]bool{}
	for _, b := range target {
		taken[[2]int{b.Page, b.Position}] = true
	}
	places := kb7Places()
	if to == devicePad {
		places = padPlaces()
	}
	free := -1
	for i, p := range places {
		if !taken[p] {
			free = i
			break
		}
	}
	if free < 0 {
		return placed{}, errNoPlace{mode}
	}

	b := source[at]
	b.Steps = append([]stepJSON{}, b.Steps...)
	b.Page, b.Position = places[free][0], places[free][1]
	out := placed{page: b.Page, position: b.Position}
	if from != devicePad && to == devicePad && b.Label != "" {
		b.Label = ""
		out.labelDropped = true
	}
	if to == devicePad || !slices.Contains(states, b.State) {
		b.State = ""
	}
	if to != devicePad {
		// The KB7 shows no plugin values: the button shows its title.
		b.Plugin, b.PluginValue, b.PluginText = "", "", ""
	}
	out.target = append(append([]buttonJSON{}, target...), b)
	switch {
	case same:
		out.source = out.target
	case mode == "move":
		out.source = slices.Delete(slices.Clone(source), at, at+1)
	default:
		out.source = slices.Clone(source)
	}
	return out, nil
}

// placeArgs are the arguments of placeButton.
type placeArgs struct {
	Mode     string          `json:"mode"`    // "move" or "copy"
	Device   string          `json:"device"`  // the device of the button
	Profile  json.RawMessage `json:"profile"` // the game profile it is in
	Page     int             `json:"page"`
	Position int             `json:"position"`
	Source   []buttonJSON    `json:"source"` // the draft the button is in
	To       struct {
		Device  string          `json:"device"`
		Profile json.RawMessage `json:"profile"`
	} `json:"to"`
	// Target is the target's buttons as the window has them, with its
	// version and lighting states; null: as they are saved.
	Target *struct {
		Version string       `json:"version"`
		Buttons []buttonJSON `json:"buttons"`
		States  []string     `json:"states"`
	} `json:"target"`
}

// placeButton moves or copies a button of the window's draft to the first
// free place of a game profile of a device, and answers both sides as they
// are then, for the window to show as unsaved changes. It writes nothing.
func (s *Service) placeButton(args json.RawMessage) (any, error) {
	var a placeArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("placeButton: bad arguments: %w", err)
	}
	for _, d := range []string{a.Device, a.To.Device} {
		if d != "kb7" && d != devicePad {
			return nil, errors.New("placeButton: unknown device")
		}
		if d == deviceKB7 && !s.kb7Open() {
			return nil, fmt.Errorf("placeButton: %s is not available", s.kb7Naming().InSentence())
		}
	}
	same := a.Device == a.To.Device && string(a.Profile) == string(a.To.Profile)
	version, states := "", []string{}
	var target []buttonJSON
	switch {
	case a.Target != nil:
		version, target = a.Target.Version, a.Target.Buttons
		if a.Target.States != nil {
			states = a.Target.States
		}
	case same:
		// The draft itself is the target: nothing to read.
	case a.To.Device == devicePad:
		out, err := s.padCall("placeButton", profileArgs(devicePad, a.To.Profile), s.padProfile)
		if err != nil {
			return nil, err
		}
		p := out.(padProfileOut)
		version, target, states = p.Version, p.Buttons, p.States
	default:
		out, err := s.deviceProfile(profileArgs("kb7", a.To.Profile))
		if err != nil {
			return nil, err
		}
		p := out.(deviceProfileOut)
		version, target, states = p.Version, p.Buttons, p.States
	}
	if target == nil {
		target = []buttonJSON{}
	}
	got, err := place(a.Mode, a.Device, a.Page, a.Position, a.Source, a.To.Device, target, states, same)
	var full errNoPlace
	if errors.As(err, &full) {
		return map[string]any{"ok": false, "error": full.Error()}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("placeButton: %w", err)
	}
	return map[string]any{
		"ok": true, "source": got.source, "target": got.target,
		"version": version, "states": states, "labelDropped": got.labelDropped,
		"page": got.page, "position": got.position,
	}, nil
}

// profileArgs are the arguments of deviceProfile for a game profile of a
// device.
func profileArgs(device string, profile json.RawMessage) json.RawMessage {
	out, _ := json.Marshal(map[string]any{"device": device, "profile": profile})
	return out
}

// sideArgs is one side of saveDeviceProfiles: the buttons of one game
// profile of one device, as saveDeviceProfile takes them.
type sideArgs struct {
	Device  string          `json:"device"`
	Profile json.RawMessage `json:"profile"` // a KB7 profile's number, or the DisplayPad's game profile id
	Version string          `json:"version"`
	Buttons []buttonJSON    `json:"buttons"`
}

// saveDeviceProfiles saves the buttons of several game profiles, of the KB7,
// the DisplayPad or both, as one save: the sides a move or a copy changed.
// Commander reloads or applies once, after every file is written; a file
// that cannot be written leaves none of them changed.
func (s *Service) saveDeviceProfiles(args json.RawMessage) (any, error) {
	var a struct {
		Sides []sideArgs `json:"sides"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveDeviceProfiles: bad arguments: %w", err)
	}
	if len(a.Sides) == 0 {
		return nil, errors.New("saveDeviceProfiles: bad arguments: no game profile to save")
	}
	sides := make([]store.Side, len(a.Sides))
	kb7 := false
	for i, sd := range a.Sides {
		var bad []buttonErrorOut
		refuse := func(b buttonJSON, err error) error {
			var fe *layout.FieldError
			if !errors.As(err, &fe) {
				return fmt.Errorf("saveDeviceProfiles: %w", err)
			}
			bad = append(bad, buttonErrorOut{b.Page, b.Position, fe.Field, fe.Step, fe.Error()})
			return nil
		}
		switch sd.Device {
		case "kb7":
			if !s.kb7Open() {
				return nil, fmt.Errorf("saveDeviceProfiles: %s is not available", s.kb7Naming().InSentence())
			}
			var n int
			if err := json.Unmarshal(sd.Profile, &n); err != nil {
				return nil, fmt.Errorf("saveDeviceProfiles: bad arguments: %w", err)
			}
			slot, err := kb7Slot(sd.Device, n)
			if err != nil {
				return nil, fmt.Errorf("saveDeviceProfiles: %w", err)
			}
			kb7 = true
			side := store.Side{Slot: slot, Base: sd.Version, Buttons: []layout.FileButton{}}
			for _, b := range sd.Buttons {
				fb, err := toFile(b)
				if err != nil {
					if err := refuse(b, err); err != nil {
						return nil, err
					}
					continue
				}
				side.Buttons = append(side.Buttons, fb)
			}
			sides[i] = side
		case devicePad:
			if !s.padOn() {
				return nil, errors.New("saveDeviceProfiles: the DisplayPad is not available")
			}
			var id string
			if err := json.Unmarshal(sd.Profile, &id); err != nil {
				return nil, fmt.Errorf("saveDeviceProfiles: bad arguments: %w", err)
			}
			file, err := s.padFileOf(id)
			if err != nil {
				return nil, fmt.Errorf("saveDeviceProfiles: %w", err)
			}
			side := store.Side{Pad: file, Base: sd.Version, PadButtons: []layout.PadButton{}}
			for _, b := range sd.Buttons {
				fb, err := toFile(b)
				if err == nil {
					pb := layout.PadButtonOf(fb)
					if err = layout.CheckPadButton(s.d.Dir, pb); err == nil {
						side.PadButtons = append(side.PadButtons, pb)
						continue
					}
				}
				if err := refuse(b, err); err != nil {
					return nil, err
				}
			}
			sides[i] = side
		default:
			return nil, errors.New("saveDeviceProfiles: unknown device")
		}
		if len(bad) > 0 {
			return map[string]any{"ok": false, "side": i, "errors": bad}, nil
		}
	}

	res, err := saveSides(s.d.Dir, sides)
	if errors.Is(err, store.ErrChanged) {
		return map[string]any{"ok": false, "changed": true, "error": padChangedText}, nil
	}
	if err != nil {
		var se *store.SideError
		var be *store.ButtonError
		if errors.As(err, &se) && errors.As(se.Err, &be) {
			return map[string]any{"ok": false, "side": se.Side, "errors": []buttonErrorOut{{be.Page, be.Position, be.Err.Field, be.Err.Step, be.Err.Error()}}}, nil
		}
		s.logf("control: saveDeviceProfiles: %v", err)
		if res.Written {
			// Some files changed and could not be put back: what runs is stale.
			if kb7 {
				s.changed(store.Reload)
			}
			if res.Pad && s.padOn() {
				s.d.PadReload()
			}
		}
		return map[string]any{"ok": false, "error": s.storeErrorText(err)}, nil
	}
	if kb7 {
		s.changed(res.Change)
	}
	if res.Pad && s.padOn() {
		s.d.PadReload()
	}
	backups := res.Backups
	if backups == nil {
		backups = []string{}
	}
	s.mu.Lock()
	connected := s.pad.Connected
	s.mu.Unlock()
	return map[string]any{
		"ok": true, "versions": res.Versions, "change": res.Change.String(), "backups": backups,
		"migrated": res.Migrated, "connected": connected,
	}, nil
}

// saveSides is store.SaveSides; tests replace it.
var saveSides = store.SaveSides
