// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"

	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
)

func (c *commanderRun) makeGuests() {
	o := guestOptions(c.second, c.dir, c.reg, func() { c.svc.ModulesChanged() }, c.logf)
	pretend, pretends := pretendProgram(c.exe, c.parsed.portable)
	if pretends {
		pretend.takes(&o)
	}
	c.guests = guestdevices.New(o)
	if pretends {
		c.logf("a test version with pretend devices")
		panics.Go(func() { pretend.follows(c.updCtx, c.guests.PluggedChanged) })
	}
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
