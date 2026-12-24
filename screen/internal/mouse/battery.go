// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/g703"
)

// Battery is the mouse's battery as read for the notification area.
type Battery struct {
	Percent  int  // -1: not known
	Charging bool // the battery charges
}

// Battery reads only the battery: it opens the mouse, makes sure it is the
// supported one (as every piece of work does), asks for the voltage and
// closes it. While G HUB runs, or when that cannot be known, nothing is
// opened and ErrGHub is returned; ErrNotFound (wrapped) when the mouse is
// not there. While the battery charges the level is the voltage's estimate.
// It waits for any other work on the mouse to end first.
func (o *Owner) Battery() (Battery, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ghubRunning() {
		o.see(nil)
		return Battery{Percent: -1}, ErrGHub
	}
	c, err := o.open()
	if err != nil {
		return Battery{Percent: -1}, err
	}
	defer c.d.Close()
	mv, flags, err := c.d.BatteryVoltage()
	if err != nil {
		if gone(err) {
			return Battery{Percent: -1}, notFound(err)
		}
		return Battery{Percent: -1}, fmt.Errorf("mouse: %w", err)
	}
	b := Battery{Percent: -1, Charging: g703.Charging(flags)}
	percent, ok := g703.BatteryPercent(mv)
	if !ok {
		return b, errors.New("mouse: the battery voltage is not believable")
	}
	b.Percent = percent
	return b, nil
}
