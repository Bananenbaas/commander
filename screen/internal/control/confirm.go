// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type confirmOffJSON struct {
	Page     int              `json:"page"`
	Position int              `json:"position"`
	Actions  []pluginStepJSON `json:"actions"`
}

type pluginStepJSON struct {
	Plugin string `json:"plugin"`
	Action string `json:"action"`
}

func confirmOffOf(b buttonJSON, steps []string) []string {
	off := b.ConfirmOff
	if off == nil || off.Page != b.Page || off.Position != b.Position || b.ConfirmMs > 0 {
		return nil
	}
	var out []string
	for _, a := range off.Actions {
		text, err := action.FormatStep(action.Plugin(a))
		if err == nil && slices.Contains(steps, text) && !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	return out
}

func confirmOffFrom(fb layout.FileButton) *confirmOffJSON {
	if fb.Confirm != "" {
		return nil
	}
	off := &confirmOffJSON{Page: fb.Page, Position: fb.Position}
	for _, text := range fb.Action {
		if !slices.Contains(fb.ConfirmOff, text) {
			continue
		}
		s, err := action.ParseStep(text)
		if a, ok := s.(action.Plugin); err == nil && ok && !slices.Contains(off.Actions, pluginStepJSON(a)) {
			off.Actions = append(off.Actions, pluginStepJSON(a))
		}
	}
	if len(off.Actions) == 0 {
		return nil
	}
	return off
}
