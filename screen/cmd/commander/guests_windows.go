// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"

	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
)

func (c *commanderRun) makeGuests() {
	c.guests = guestdevices.New(guestOptions(c.second, c.dir, c.reg, func() { c.svc.ModulesChanged() }, c.logf))
}

func (c *commanderRun) stopGuests() bool {
	return c.guests.Stop(whyStopped(c.sessionEnd.Load(), c.upd.pendingRestart() != nil), guestdevices.StopWait)
}

func (c *commanderRun) fetchAfterUpdate(ctx context.Context) {
	isUpdated := c.parsed.updatedFrom != ""
	if got, _ := c.second.ByItself(ctx, isUpdated, isUpdated && c.guests.NeedsFile(ctx)); got == secondfile.Fetched {
		c.guests.FileIsThere(ctx)
	}
}
