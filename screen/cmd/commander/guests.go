// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"errors"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

func guestOptions(second *secondfile.File, dir string, reg *module.Registry, changed func(), logf func(string, ...any)) guestdevices.Options {
	return guestdevices.Options{
		Program: second.Program, Version: version, Registry: reg,
		Units:    func() ([]layout.Unit, []error) { return layout.LoadUnits(dir) },
		Remember: func(u layout.Unit) error { _, err := store.RememberUnit(dir, u); return err },
		Plugged:  device.PluggedIn, Changed: changed, Logf: logf,
	}
}

type pretending struct {
	program func() (path, sum string, ok bool)
	args    []string
	plugged func(vendors []uint16) ([]device.Plugged, error)
	follows func(ctx context.Context, changed func())
}

func (p pretending) takes(o *guestdevices.Options) {
	o.Program, o.Args, o.Plugged = p.program, p.args, p.plugged
}

type pausesBoth struct {
	devices stoppable
	program interface {
		stoppable
		IsRunning() bool
	}
}

func (b pausesBoth) Pause(time.Duration) bool {
	return guestdevices.StopTogether(b.devices.Pause, func() bool { return b.program.Pause(guestdevices.StopWait) }, b.program.IsRunning())
}

func (b pausesBoth) Resume() {
	b.program.Resume()
	b.devices.Resume()
}

func whyStopped(sessionEnds, restarts bool) guest.Why {
	switch {
	case sessionEnds:
		return guest.WhySessionEnd
	case restarts:
		return guest.WhyUpdate
	}
	return guest.WhyQuit
}

func fetchFor(life context.Context, fetch func(context.Context) secondfile.Outcome, isThere func(context.Context), logf func(string, ...any)) func(context.Context) error {
	return func(context.Context) error {
		switch fetch(life) {
		case secondfile.Fetched:
			isThere(life)
			return nil
		case secondfile.NoInternet:
			return errors.New(noInternetText)
		case secondfile.Busy:
			logf("the second program is not fetched: an update or another download is busy")
		}
		return errors.New(logReason)
	}
}
