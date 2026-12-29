// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

func placesChangedText(n module.DeviceName) string {
	return "The profiles on " + n.InSentence() + " were changed outside Commander since you moved them."
}

func placeInUseText(n module.DeviceName, place byte) string {
	return fmt.Sprintf("Profile %d on %s is in use now.", place+1, n.InSentence())
}

func isPlace(n int) bool { return n >= 0 && n < kb7ProfileCount }

func (s *Service) saveProfilePlaces(args json.RawMessage) (any, error) {
	var a struct {
		Device  string `json:"device"`
		Version string `json:"version"`
		Places  []struct {
			ID    string `json:"id"`
			Place int    `json:"place"`
		} `json:"places"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveProfilePlaces: bad arguments: %w", err)
	}

	to := map[string]byte{}
	for _, p := range a.Places {
		if _, twice := to[p.ID]; twice || p.Place < 0 || p.Place > 255 {
			return nil, fmt.Errorf("saveProfilePlaces: %s can't go to place %d", p.ID, p.Place)
		}
		to[p.ID] = byte(p.Place)
	}
	return s.kb7Call("saveProfilePlaces", func() (any, error) {
		cfg, err := s.load()
		if err != nil {
			return nil, fmt.Errorf("saveProfilePlaces: %w", err)
		}
		on := s.kb7PlacesOf(cfg, nil)
		if a.Device != on.ID {
			return nil, fmt.Errorf("saveProfilePlaces: %q has no places for game profiles", a.Device)
		}
		res, err := store.MoveProfiles(s.d.Dir, a.Version, on.Max, to)
		return s.saveAnswer("saveProfilePlaces", placesChangedText(s.kb7Naming()), res, err, noRefusals), nil
	})
}

func (s *Service) newProfile(args json.RawMessage) (any, error) {
	var a struct {
		Place *int `json:"place"`
	}
	if !noArgs(args) {
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("newProfile: bad arguments: %w", err)
		}
	}
	var n byte
	var res store.Result
	var err error
	switch {
	case a.Place == nil:
		n, res, err = store.NewProfile(s.d.Dir)
	case !isPlace(*a.Place):
		return nil, fmt.Errorf("newProfile: unknown profile %d", *a.Place)
	default:
		n, res, err = store.NewProfileOn(s.d.Dir, byte(*a.Place))
	}
	if errors.Is(err, store.ErrPlaceTaken) {
		err = errors.New(placeInUseText(s.kb7Naming(), byte(*a.Place)))
	}
	out := s.saveAnswer("newProfile", profileChangedText, res, err, noRefusals)
	if out["ok"] == true {
		out["newProfile"] = int(n)
	}
	return out, nil
}

func namesOn(st run.Status) []string {
	if st.Names == [5]string{} {
		return nil
	}
	return st.Names[:]
}
