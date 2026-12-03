// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// reload makes the mouse load its profile again after a select: the
// onboard mode to host and straight back (hidpp.ReloadProfile), as G HUB
// does when it hands the mouse back. After a profile write and a select
// our G703 shows LED entries 0 and 1 on each other's lamps until it has
// rested about a minute and is touched; this puts them right at once
// (measured on 2026-12-04). It is called only after a save or a restore
// has read the mode as onboard, and the mouse never stays in host mode.
//
// A failure is logged and nothing more: what was saved is in the mouse.
// When the mouse may be left in host mode the log line says so.
func (o *Owner) reload(d *hidpp.Device) {
	err := d.ReloadProfile()
	switch {
	case err == nil:
		o.logf("mouse: the profile was loaded again (host mode and straight back)")
	case errors.Is(err, hidpp.ErrHostMode):
		o.logf("mouse: the mouse may be left in host mode: it did not confirm the way back to onboard mode after the reload of its profile: %v", err)
	default:
		o.logf("mouse: the profile was not loaded again, the mode was not changed; the two lamps can show each other's lighting until the mouse has rested: %v", err)
	}
}
