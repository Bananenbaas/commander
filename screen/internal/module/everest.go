// SPDX-License-Identifier: GPL-2.0-or-later

package module

import "github.com/Bananenbaas/commander/screen/internal/device"

type EverestStatus struct {
	Connected, Held, Unanswered bool
	Refusal                     device.Refusal
	Dock, Numpad                string
	Game                        string
}
