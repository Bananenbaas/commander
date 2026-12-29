// SPDX-License-Identifier: GPL-2.0-or-later

package module

import (
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type EverestStatus struct {
	Connected, Held, Unanswered bool
	Refusal                     device.Refusal
	Dock, Numpad                string
	Game                        string
	DockNow                     layout.EverestDock
	DockRead                    bool
}
