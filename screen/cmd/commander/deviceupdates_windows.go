// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/deviceupdate"
)

func (c *commanderRun) deviceInUse() bool {
	_, shown := c.kb7Shown()
	return shown
}

func newDeviceUpdates(c *commanderRun) *deviceupdate.Checker {
	history, err := appdata.LoadDeviceHistory()
	if err != nil {
		c.logf("KB7 updates: reading settings: %v", err)
	}
	checker := deviceupdate.New(deviceupdate.Source{
		Address:   "https://acpv.prod.turtlebeach.com/support/v3/details/en/450.json",
		Name:      "Keyboard",
		Installed: map[uint16]string{0x0139: "0.0.0.22", 0x0141: "0.0.0.25"},
		Fetch:     deviceupdate.GetBy(c.out.web),
	}, history)
	checker.Enabled = appdata.LoadCheckDeviceUpdates
	checker.SetEnabled = appdata.SaveCheckDeviceUpdates
	checker.Save = appdata.SaveDeviceHistory
	checker.Logf = c.logf
	checker.Changed = func() { c.svc.DeviceUpdateChanged() }
	checker.Notify = func() {
		if !c.deviceInUse() {
			return
		}
		c.tr.BalloonAction("An update for the KB7 is available", "To see what's new, open Updates in Commander. You install it with Swarm II.", c.win.ctl.open)
	}
	return checker
}
