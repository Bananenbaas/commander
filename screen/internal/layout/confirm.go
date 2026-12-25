// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

const (
	minConfirm = 200 * time.Millisecond
	maxConfirm = action.MaxHold
)

func parseConfirm(s string) (time.Duration, error) {
	bad := fmt.Errorf("confirm must be \"hold <duration>\", e.g. \"hold 1s\"")
	rest, ok := strings.CutPrefix(s, "hold ")
	if !ok || rest == "" || strings.TrimSpace(rest) != rest {
		return 0, bad
	}
	d, err := time.ParseDuration(rest)
	if err != nil {
		return 0, bad
	}
	if d < minConfirm || d > maxConfirm {
		return 0, fmt.Errorf("confirm duration must be from %v to %v, got %v", minConfirm, maxConfirm, d)
	}
	return d, nil
}

func confirmOff(rb rawButton, steps []action.Step) []action.Plugin {
	var off []action.Plugin
	for i, s := range steps {
		if a, ok := s.(action.Plugin); ok && slices.Contains(rb.ConfirmOff, rb.Action[i]) && !slices.Contains(off, a) {
			off = append(off, a)
		}
	}
	return off
}

func (b Button) Press() action.Press {
	return action.Press{Confirm: b.Confirm, Off: b.ConfirmOff}
}

func HoldingAgain(buttons []FileButton) []FileButton {
	out := slices.Clone(buttons)
	for i := range out {
		out[i].ConfirmOff = nil
	}
	return out
}
