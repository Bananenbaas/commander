// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/proto"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

var saveScreenOffAfter = store.SaveScreenOffAfter

func (s *Service) saveScreen(args json.RawMessage) (any, error) {
	var a struct {
		Minutes *int `json:"minutes"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveScreen: bad arguments: %w", err)
	}
	if a.Minutes == nil || *a.Minutes < proto.MinScreenOff || *a.Minutes > proto.MaxScreenOff {
		return nil, fmt.Errorf("saveScreen: bad arguments: no minutes %d to %d given", proto.MinScreenOff, proto.MaxScreenOff)
	}
	res, err := saveScreenOffAfter(s.d.Dir, *a.Minutes)
	return s.saveAnswer("saveScreen", "", res, err, noRefusals), nil
}
