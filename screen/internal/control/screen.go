// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/proto"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

// saveScreenOffAfter is store.SaveScreenOffAfter; tests replace it.
var saveScreenOffAfter = store.SaveScreenOffAfter

// saveScreen answers the Screen tab's save: the KB7's screen timeout in
// minutes, 1 to 30, saved in devices/kb7/settings.toml. Commander then
// reloads, and the loop writes it to the KB7 at its next connect; the state
// says when the KB7 has it (keyboard.screenOff) or what failed
// (keyboard.screenFailed).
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
	// The file holds no section another save could have changed: there is
	// no version to check, so no sentence for one.
	return s.saveAnswer("saveScreen", "", res, err, noRefusals), nil
}
