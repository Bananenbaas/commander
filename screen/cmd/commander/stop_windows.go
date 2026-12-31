// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"
	"os"
	"runtime/debug"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const endSessionWait = 5 * time.Second

const crashWait = 2 * time.Second

func (c *commanderRun) crash(v any) {
	c.crashOnce.Do(func() {
		c.logf("Commander failed: %v\n%s", v, debug.Stack())
		if c.cancel != nil {
			c.cancel()
		}
		if c.tr != nil {
			select {
			case <-c.tr.Done():
			case <-time.After(crashWait):
			}
		}
		os.Exit(1)
	})
}

func (c *commanderRun) endSession() {
	c.sessionEnd.Store(true)
	c.logf("the Windows session ends: stopping")
	c.sup.Stop()
	select {
	case <-c.served:
	case <-time.After(endSessionWait):
		c.logf("not stopped within %v", endSessionWait)
	}
}

func (c *commanderRun) serve() {
	go func() {
		defer panics.Log()
		defer func() {
			if v := recover(); v != nil {
				c.crash(v)
			}
		}()
		defer close(c.served)
		c.serveErr = c.sup.Serve(context.Background())
	}()
}

func (c *commanderRun) waitForEnd() {
	select {
	case <-c.served:
	case <-c.tr.Done():
		if !c.sessionEnd.Load() {
			c.logf("the tray window was closed: stopping")
		}
		c.sup.Stop()
		<-c.served
	}
}

func (c *commanderRun) stopDevices() {
	c.upd.hasLetGo = freeAfterStop(guestdevices.StopTogether(c.reg.Stop, c.stopGuests, c.guests.IsRunning()), c.sup.FreeLocks, c.logf)
	c.keys.Close()
}

func (c *commanderRun) stop() int {
	if c.serveErr == nil {
		c.own.ended()
	}
	c.win.stop()
	c.stopDevices()
	c.plugins.Close()
	c.updCancel()
	c.upd.waitSwap()
	c.cancel()
	<-c.tr.Done()

	if restart := c.upd.pendingRestart(); restart != nil && c.sessionEnd.Load() {
		c.logf("the new Commander starts the next time")
	} else if restart != nil {
		c.logf("starting the new Commander")
		if err := restart(); err != nil {
			c.logf("restart after the update: %v", err)
		}
	}

	if c.sessionEnd.Load() {
		c.logf("stopped for the end of the Windows session; if the session went on, start Commander again")
	}
	if c.serveErr != nil {
		c.logf("Commander ends: %v", c.serveErr)
		return 1
	}
	c.logf("Commander ends")
	return 0
}
