// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

// Lamps is what GiveLampsBack did.
type Lamps struct {
	Asked     bool // the mouse was found, in onboard mode, and was read
	ControlTo bool // the mouse was put in control of its lamps
	LampsOn   bool // the lamps were switched on
}

// GiveLampsBack puts the mouse in control of its own lamps again, after the
// user switched the Logitech LampArray Service off. While that service ran
// it took over switching the lamps on and off, and could leave them off
// although the mouse was moved (measured on 2026-12-04, see
// docs/design/g703-lighting.md).
//
// Nothing is sent unless the mouse is found, in onboard mode and G HUB does
// not run. Then who is in control and the lamp power mode are read; only a
// control that is not the mouse's is set to the mouse (01 00 06), and only
// lamps that are off are switched on (01 01). Values that are right already
// are left as they are.
//
// A failure is logged and nothing more: the service was switched off all
// the same.
func (o *Owner) GiveLampsBack() Lamps {
	o.mu.Lock()
	defer o.mu.Unlock()
	var done Lamps
	if o.ghubRunning() {
		o.logf("mouse: the lamps are left as they are: G HUB runs")
		return done
	}
	c, err := o.open()
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			o.logf("mouse: the lamps are left as they are: the mouse was not found")
		} else {
			o.logf("mouse: the lamps are left as they are: %v", err)
		}
		return done
	}
	defer c.d.Close()
	d := c.d
	mode, err := d.OnboardMode()
	if err != nil {
		o.logf("mouse: the lamps are left as they are: the onboard mode was not read: %v", err)
		return done
	}
	if mode != hidpp.ModeOnboard {
		o.logf("mouse: the lamps are left as they are: the mouse is in mode %02x, not in onboard mode", mode)
		return done
	}
	control, err := d.LampControl()
	if err != nil {
		o.logf("mouse: the lamps are left as they are: who is in control of them was not read: %v", err)
		return done
	}
	power, err := d.LampPower()
	if err != nil {
		o.logf("mouse: the lamps are left as they are: their power mode was not read: %v", err)
		return done
	}
	done.Asked = true
	o.logf("mouse: lamp control reads %02x, lamp power mode %02x", control, power)
	if control != hidpp.LampControlMouse {
		if err := d.GiveLampControlToMouse(); err != nil {
			o.logf("mouse: the mouse was not put in control of its lamps: %v", err)
		} else {
			done.ControlTo = true
			o.logf("mouse: the mouse is in control of its lamps again")
		}
	}
	if power == hidpp.LampPowerOff {
		if err := d.SwitchLampsOn(); err != nil {
			o.logf("mouse: the lamps were not switched on: %v", err)
		} else {
			done.LampsOn = true
			o.logf("mouse: the lamps were switched on")
		}
	}
	return done
}
