// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"
	"os"
	"runtime/debug"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

// endSessionWait is the longest wait for the clean stop when the Windows
// session ends.
const endSessionWait = 5 * time.Second

// crashWait is the longest wait for the tray icon to go after a panic.
const crashWait = 2 * time.Second

// crash ends Commander after a panic: it logs it with the stack, takes
// the tray icon away if it can and exits with 1. It is for panics on the
// goroutine that runs Serve, where the process cannot go on; OnState
// handles its own panics.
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
	// The Windows session ends: stop cleanly, but not longer than
	// Windows waits. An upload in progress is not cut short; when
	// the session goes on after all, Commander has stopped.
	c.sessionEnd.Store(true)
	// The window is not stopped here: its pipe breaks when
	// Commander ends, and the window process gets its own end of
	// the session.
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
		// Serve has stopped the loop and given back the locks before a
		// panic gets here.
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
		// The tray's window has ended without ctx: the Windows session
		// ended (OnEndSession has asked for the stop, and Windows may end
		// the process before it is done), or the window was closed from
		// outside. Either way Commander stops.
		if !c.sessionEnd.Load() {
			c.logf("the tray window was closed: stopping")
		}
		c.sup.Stop()
		<-c.served
	}
}

func (c *commanderRun) stop() int {
	// The window process sees its connection end and closes. This does not
	// wait for a window call that is still running.
	c.win.stop()
	// The device modules stop: the DisplayPad is closed and its buttons
	// let go of their keys.
	c.reg.Stop(module.StopWait)
	// The plugins get their input closed, and are killed when they do not
	// end within plugin.Grace.
	c.plugins.Close()
	// Serve has given back the locks by now, so for a moment another
	// Commander or kb7screen run can take the keyboard while this icon is
	// still in the notification area. That is harmless: this one no longer
	// touches the keyboard and only removes its icon.
	c.updCancel()
	c.upd.waitSwap()
	c.cancel()
	<-c.tr.Done()

	// An installed update starts the new Commander now that the locks are
	// free and the icon is gone.
	if restart := c.upd.pendingRestart(); restart != nil {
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
