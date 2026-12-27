// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

const (
	copyFullText = "Could not copy the button. That game profile is full."
	moveFullText = "Could not move the button. That game profile is full."

	copyTakenText = "Could not copy the button. That spot already has a button."
	moveTakenText = "Could not move the button. That spot already has a button."

	copyNoStepText = "Could not copy the button. Add at least one step first."
	moveNoStepText = "Could not move the button. Add at least one step first."
)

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

func padPlaces() [][2]int {
	out := make([][2]int, 0, layout.PadKeys)
	for p := 0; p < layout.PadKeys; p++ {
		out = append(out, [2]int{1, p})
	}
	return out
}

type errNoPlace struct {
	mode  string
	taken bool
}

func (e errNoPlace) Error() string {
	switch {
	case e.taken && e.mode == "copy":
		return copyTakenText
	case e.taken:
		return moveTakenText
	case e.mode == "copy":
		return copyFullText
	}
	return moveFullText
}

func placesOf(device string) [][2]int {
	if device == devicePad {
		return padPlaces()
	}
	return kb7Places()
}

func pickPlace(mode, device string, buttons []buttonJSON, want *[2]int) ([2]int, error) {
	places := placesOf(device)
	if want != nil && !slices.Contains(places, *want) {
		return [2]int{}, fmt.Errorf("there is no place at page %d position %d", want[0], want[1])
	}
	taken := map[[2]int]bool{}
	for _, b := range buttons {
		taken[[2]int{b.Page, b.Position}] = true
	}
	if want != nil {
		if taken[*want] {
			return [2]int{}, errNoPlace{mode: mode, taken: true}
		}
		return *want, nil
	}
	for _, p := range places {
		if !taken[p] {
			return p, nil
		}
	}
	return [2]int{}, errNoPlace{mode: mode}
}

type errNoStep struct{ mode string }

func (e errNoStep) Error() string {
	if e.mode == "copy" {
		return copyNoStepText
	}
	return moveNoStepText
}

type errOutside struct {
	mode string
	err  error
}

func (e errOutside) Error() string {
	return "Could not " + e.mode + " the button. " + e.reason()
}

func (e errOutside) reason() string {
	why := e.err.Error()
	return strings.ToUpper(why[:1]) + why[1:] + "."
}

func checkFilesIn(mode string, b buttonJSON, target []buttonJSON) error {
	files := func(b buttonJSON) layout.FileButton {
		return layout.FileButton{Font: b.Font, Symbol: b.Symbol, Picture: b.Picture}
	}
	had := make([]layout.FileButton, len(target))
	for i, t := range target {
		had[i] = files(t)
	}
	if err := layout.CheckFiles(files(b), had...); err != nil {
		return errOutside{mode, err}
	}
	return nil
}

func nameBeforeValue(says string) string {
	name, _, hasValue := strings.Cut(says, "{value}")
	if !hasValue {
		return ""
	}
	return strings.TrimSpace(name)
}

type placed struct {
	source, target []buttonJSON
	labelDropped   bool
	lightDropped   string
	page, position int
}

func place(mode, from string, page, position int, source []buttonJSON, to string, target []buttonJSON, states []string, same bool, want *[2]int) (placed, error) {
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
	goal, err := pickPlace(mode, to, target, want)
	if err != nil {
		return placed{}, err
	}

	b := source[at]
	b.Steps = append([]stepJSON{}, b.Steps...)
	b.Page, b.Position = goal[0], goal[1]
	b.ConfirmOff = nil
	out := placed{page: b.Page, position: b.Position}
	if from != devicePad && to == devicePad && b.Label != "" {
		b.Label = ""
		out.labelDropped = true
	}
	if to == devicePad || !slices.Contains(states, b.State) {
		out.lightDropped = b.State
		b.State = ""
	}
	if to != devicePad {
		if b.Plugin != "" && b.Title == "" {
			b.Title = nameBeforeValue(b.PluginText)
			if b.Title == "" {
				b.PictureText = false
			}
		}
		b.Plugin, b.PluginValue, b.PluginText, b.TitleOnKey = "", "", "", false
	}
	if len(b.Steps) == 0 && b.State == "" && b.Plugin == "" {
		return placed{}, errNoStep{mode}
	}
	if err := checkFilesIn(mode, b, target); !same && err != nil {
		return placed{}, err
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

type placeArgs struct {
	Mode     string          `json:"mode"`
	Device   string          `json:"device"`
	Profile  json.RawMessage `json:"profile"`
	Page     int             `json:"page"`
	Position int             `json:"position"`
	Group    []buttonPlace   `json:"group"`
	Replace  bool            `json:"replace"`
	Source   []buttonJSON    `json:"source"`
	To       struct {
		Device    string          `json:"device"`
		Profile   json.RawMessage `json:"profile"`
		Page      *int            `json:"page"`
		Position  *int            `json:"position"`
		Positions []int           `json:"positions"`
		Columns   int             `json:"columns"`
	} `json:"to"`
	Target *struct {
		Version string       `json:"version"`
		Buttons []buttonJSON `json:"buttons"`
		States  []string     `json:"states"`
	} `json:"target"`
}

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
	if a.Group == nil && (a.To.Page == nil) != (a.To.Position == nil) {
		return nil, errors.New("placeButton: bad arguments: page and position go together")
	}
	var want *[2]int
	if a.Group == nil && a.To.Page != nil {
		want = &[2]int{*a.To.Page, *a.To.Position}
	}
	same := a.Device == a.To.Device && string(a.Profile) == string(a.To.Profile)
	if same && a.Group != nil {
		return nil, errors.New("placeButton: several buttons stay within their game profile by the window's own work")
	}
	file, version, states := "", "", []string{}
	var target []buttonJSON
	pad := a.To.Device == devicePad
	switch {
	case a.Target != nil:
		version, target = a.Target.Version, a.Target.Buttons
		if a.Target.States != nil {
			states = a.Target.States
		}
	case same:
	case pad:
		out, err := s.padCall("placeButton", profileArgs(devicePad, a.To.Profile), s.padProfile)
		if err != nil {
			return nil, err
		}
		p := out.(padProfileOut)
		file, version, target, states = p.File, p.Version, p.Buttons, p.States
	default:
		out, err := s.deviceProfile(profileArgs("kb7", a.To.Profile))
		if err != nil {
			return nil, err
		}
		p := out.(deviceProfileOut)
		file, version, target, states = p.File, p.Version, p.Buttons, p.States
	}
	if target == nil {
		target = []buttonJSON{}
	}
	if a.Group != nil {
		out, err := s.placeGroup(a, target, states, pad)
		if err != nil {
			return placementError(err)
		}
		out["file"], out["version"], out["states"] = file, version, states
		return out, nil
	}
	got, err := place(a.Mode, a.Device, a.Page, a.Position, a.Source, a.To.Device, target, states, same, want)
	if err != nil {
		return placementError(err)
	}
	titleCut := !same && s.shortenTitle(&got.target[len(got.target)-1], a.To.Device)
	return map[string]any{
		"ok": true, "source": got.source, "target": got.target,
		"file": file, "version": version, "states": states, "labelDropped": got.labelDropped, "lightDropped": got.lightDropped, "titleCut": titleCut,
		"page": got.page, "position": got.position,
	}, nil
}

func placementError(err error) (any, error) {
	var full errNoPlace
	var noStep errNoStep
	var outside errOutside
	var refused groupRefused
	if errors.As(err, &refused) {
		return refused.answer(), nil
	}
	if errors.As(err, &full) || errors.As(err, &noStep) || errors.As(err, &outside) {
		return map[string]any{"ok": false, "error": err.Error()}, nil
	}
	return nil, fmt.Errorf("placeButton: %w", err)
}

func profileArgs(device string, profile json.RawMessage) json.RawMessage {
	out, _ := json.Marshal(map[string]any{"device": device, "profile": profile})
	return out
}

type sideArgs struct {
	Device  string          `json:"device"`
	Profile json.RawMessage `json:"profile"`
	Version string          `json:"version"`
	Buttons []buttonJSON    `json:"buttons"`
}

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
			bad = append(bad, errorAt(b.Page, b.Position, fe))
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
				return nil, errors.New("saveDeviceProfiles: " + s.padNotAvailable())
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
				pb, err := s.toPad(b)
				if err == nil {
					side.PadButtons = append(side.PadButtons, pb)
					continue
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
	if err != nil && res.Written {
		if kb7 {
			s.changed(store.Reload)
		}
		if res.Pad && s.padOn() {
			s.d.PadReload()
		}
	}
	if errors.Is(err, store.ErrChanged) {
		return map[string]any{"ok": false, "changed": true, "error": padChangedText}, nil
	}
	if err != nil {
		var se *store.SideError
		var be *store.ButtonError
		if errors.As(err, &se) && errors.As(se.Err, &be) {
			return map[string]any{"ok": false, "side": se.Side, "errors": []buttonErrorOut{errorAt(be.Page, be.Position, be.Err)}}, nil
		}
		s.logf("control: saveDeviceProfiles: %v", err)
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

var saveSides = store.SaveSides
