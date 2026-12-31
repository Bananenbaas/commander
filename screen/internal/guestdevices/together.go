// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	TogetherWait = 10 * time.Second
	onceMoreWait = time.Second
)

func StopTogether(devices func(wait time.Duration) bool, program func() bool, isRunning bool) bool {
	limit := time.NewTimer(TogetherWait - onceMoreWait)
	defer limit.Stop()
	ended := make(chan bool, 1)
	panics.Go(func() { ended <- program() })
	stopped := devices(module.StopWait)
	select {
	case isEnded := <-ended:
		return isEnded && (stopped || isRunning && devices(onceMoreWait))
	case <-limit.C:
		return false
	}
}

func (d *Devices) IsRunning() bool {
	return d.p != nil && d.p.Now().Phase != module.Stopped
}
