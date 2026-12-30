// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/g703"
)

type Battery struct {
	Percent  int
	Charging bool
}

func (o *Owner) Battery() (Battery, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ghubRunning() {
		o.see(o.verdict(), ErrGHub)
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
