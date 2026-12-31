// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/autostart"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/pcinfo"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/tray"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

type trayIcon interface {
	trayIcons
	Balloon(title, text string)
	BalloonAction(title, text string, onClick func())
	SetFailed(failed bool)
	SetAlert(on bool)
	Done() <-chan struct{}
}

type startup struct {
	enabled func(exe string) (bool, error)
	enable  func(exe, dir string) error
	disable func() error
}

type outside struct {
	tray      func(context.Context, tray.Options) (trayIcon, error)
	own       func(exe string, files updateFiles, logf func(string, ...any)) *ownProgram
	appsList  func(exe, tag string) (ok bool, err error)
	startup   startup
	services  func(exe string, d *control.Deps)
	web       http.RoundTripper
	board     func() (string, error)
	modules   []module.Module
	guests    func(*guestdevices.Options)
	follows   func(ctx context.Context, changed func())
	kb7       func(*supervisor.Options)
	switching string
	ready     string
}

func realOutside() outside {
	return outside{
		tray: func(ctx context.Context, o tray.Options) (trayIcon, error) {
			t, err := tray.Run(ctx, o)
			if err != nil {
				return nil, err
			}
			return t, nil
		},
		own:      newOwnProgram,
		appsList: setAppsListVersion,
		startup:  startup{enabled: autostart.Enabled, enable: autostart.Enable, disable: autostart.Disable},
		services: func(exe string, d *control.Deps) {
			d.ServiceState = winsvc.Control{}.State
			d.SwitchService = func(name string, on bool) error { return switchService(exe, name, on) }
		},
		web:       http.DefaultTransport,
		board:     pcinfo.Board,
		modules:   modules,
		guests:    func(o *guestdevices.Options) { o.Plugged = device.PluggedIn },
		kb7:       func(*supervisor.Options) {},
		switching: switchMark,
		ready:     readyEvent,
	}
}

func outsideFor(exe string, portable bool, real outside) (parts outside, isAllowed bool) {
	if !isTestVersion {
		return real, true
	}
	p, isOnItsOwn := pretendProgram(exe, portable)
	if !isOnItsOwn {
		return outside{}, false
	}
	return onlyPretend(p, exe, real), true
}

func savedFolder() (string, error) {
	if isTestVersion {
		return "", errNoFolder
	}
	return appdata.LoadFolder()
}

var errPretend = errors.New("a test version with pretend devices doesn't change this PC")

type noWeb struct{}

func (noWeb) RoundTrip(*http.Request) (*http.Response, error) { return nil, errDevBuild }

func onlyPretend(p pretending, exe string, real outside) outside {
	name := func(what string) string {
		at := sha256.Sum256([]byte(strings.ToLower(filepath.Dir(exe))))
		return fmt.Sprintf(`Local\Commander-Pretend-%s-%x`, what, at[:8])
	}
	return outside{
		tray:     real.tray,
		own:      func(string, updateFiles, func(string, ...any)) *ownProgram { return nil },
		appsList: func(string, string) (bool, error) { return false, nil },
		startup: startup{
			enabled: func(string) (bool, error) { return false, nil },
			enable:  func(string, string) error { return &installError{text: logReason, err: errPretend} },
			disable: func() error { return &installError{text: logReason, err: errPretend} },
		},
		services: func(string, *control.Deps) {},
		web:      noWeb{},
		board:    func() (string, error) { return "", nil },
		guests:   p.takes,
		follows:  p.follows,
		kb7: func(o *supervisor.Options) {
			o.UserLock = func() (func() error, error) { return runlock.AcquireUserAs(name("User")) }
			o.Loop = func(context.Context, *layout.Config, *run.Resume, func(run.Status)) error { return errPretend }
			o.Apply = func(context.Context, *layout.Config, bool) (string, error) { return "", errPretend }
			o.Defaults = func(context.Context, supervisor.DefaultsJob, bool) (string, bool, error) {
				return "", false, errPretend
			}
		},
		switching: name("Switching"),
		ready:     name("Ready"),
	}
}
