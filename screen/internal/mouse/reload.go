// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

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
