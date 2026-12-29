// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/store"
)

const profileChangedText = "This profile was changed outside Commander since you opened it."

func (s *Service) duplicateGameProfile(args json.RawMessage) (any, error) {
	var a struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("duplicateGameProfile: bad arguments: %w", err)
	}
	opts := store.CopyOpts{NoLayout: !s.kb7Open(), NoEverest: !s.everestOn()}
	file, res, err := store.DuplicateGame(s.d.Dir, a.ID, opts)
	out := s.saveAnswer("duplicateGameProfile", gameChangedText, res, err, noRefusals)
	if out["ok"] == true {
		out["id"] = file
	}
	return out, nil
}

func (s *Service) newProfile() (any, error) {
	n, res, err := store.NewProfile(s.d.Dir)
	out := s.saveAnswer("newProfile", profileChangedText, res, err, noRefusals)
	if out["ok"] == true {
		out["newProfile"] = int(n)
	}
	return out, nil
}
