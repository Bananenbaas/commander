// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// reload makes the mouse load its profile again after a select: the
// onboard mode to host and straight back (hidpp.ReloadProfile). G HUB
// sets the same two modes, but apart. After a profile write and a select
// our G703 shows LED entries 0 and 1 on each other's lamps until it has
// rested about a minute and is touched; this puts them right at once
// (measured on 2026-12-04). It is called only after a save or a restore
// has read the mode as onboard, and the mouse never stays in host mode.
//
// A failure is logged and nothing more: what was saved is in the mouse.
// When the mouse may be left in host mode the log line says so.
func (o *Owner) reload(d *hidpp.Device) {
	start := time.Now()
	err := d.ReloadProfile()
	if err == nil {
		appdata.Detailf("mouse: the onboard mode was set to host mode and back in %dms, and the mouse confirmed both", time.Since(start).Milliseconds())
	} else {
		appdata.Detailf("mouse: setting the onboard mode to host mode and back failed after %dms", time.Since(start).Milliseconds())
	}
	switch {
	case err == nil:
		o.logf("mouse: the profile was loaded again (host mode and straight back)")
	case errors.Is(err, hidpp.ErrHostMode):
		o.logf("mouse: the mouse may be left in host mode: it did not confirm the way back to onboard mode after the reload of its profile: %v", err)
	default:
		o.logf("mouse: the profile was not loaded again, the mode was not changed; the two lamps can show each other's lighting until the mouse has rested: %v", err)
	}
}
