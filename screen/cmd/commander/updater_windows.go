// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/tray"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

// newUpdater returns the updater that talks to GitHub and shows its
// questions and balloons; notify must not be called before the tray exists.
func newUpdater(exe, dir string, notify func(title, text string, onClick func()), stop func(), logf func(string, ...any)) *updater {
	client := &update.Client{HTTP: &http.Client{}, UserAgent: "Commander/" + version, Logf: logf}
	return &updater{
		releases: client.Releases,
		download: client.Download,
		confirm:  func(text string) bool { return askUpdate(text, logf) },
		notify:   notify,
		logf:     logf,
		start:    startProgram,
		launch:   launchProgram,
		stop:     stop,
		appsList: func(tag string) (bool, error) {
			if exe == "" {
				return false, nil
			}
			return setAppsListVersion(exe, tag)
		},
		current: version,
		exe:     exe,
		dir:     dir,
	}
}

// startProgram starts exe with args and lets it run on its own. Commander is
// a program without a console, so no console window appears.
func startProgram(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// autoCheck checks for an update when the settings allow it.
func autoCheck(ctx context.Context, u *updater, logf func(string, ...any)) {
	on, err := appdata.LoadCheckUpdates()
	if err != nil {
		logf("automatic update check skipped: cannot read the settings: %v", err)
		return
	}
	if on {
		u.check(ctx, false)
	}
}

// scheduleChecks runs autoCheck firstCheck after it is called and then every
// checkEvery, until ctx ends.
func scheduleChecks(ctx context.Context, u *updater, logf func(string, ...any)) {
	first := time.NewTimer(firstCheck)
	defer first.Stop()
	select {
	case <-ctx.Done():
		return
	case <-first.C:
	}
	autoCheck(ctx, u, logf)
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			autoCheck(ctx, u, logf)
		}
	}
}

// updateItems are the tray menu items for updates.
func updateItems(ctx context.Context, u *updater, logf func(string, ...any)) []tray.Item {
	return []tray.Item{
		{
			Label: "Check for updates automatically",
			Checked: func() bool {
				on, err := appdata.LoadCheckUpdates()
				if err != nil {
					logf("Check for updates: %v", err)
				}
				return on
			},
			OnClick: func() { toggleCheckUpdates(ctx, u, logf) },
		},
		{Label: "Check now", OnClick: func() {
			logf("Check now chosen")
			u.check(ctx, true)
		}},
		{
			LabelFunc: func() string {
				rel, _ := u.offered()
				return "Update to " + rel.Tag
			},
			Visible: func() bool {
				_, ok := u.offered()
				return ok
			},
			OnClick: func() {
				logf("Update chosen")
				u.installOffer(ctx)
			},
		},
	}
}

// toggleCheckUpdates switches automatic checks on or off; switching them on
// checks at once.
func toggleCheckUpdates(ctx context.Context, u *updater, logf func(string, ...any)) {
	on, err := appdata.LoadCheckUpdates()
	if err != nil {
		logf("Check for updates not changed: %v", err)
	} else {
		err = setCheckUpdates(!on, func() { u.check(ctx, false) }, logf)
	}
	if err != nil {
		messageBox(errorBoxText("Check for updates automatically was not changed.", err), windows.MB_ICONWARNING)
	}
}

// setCheckUpdates switches automatic checks on or off; switching them on
// from off runs checkNow. The menu and the window both use it; the menu's
// tick reads the settings each time.
func setCheckUpdates(on bool, checkNow func(), logf func(string, ...any)) error {
	was, err := appdata.LoadCheckUpdates()
	if err == nil {
		err = appdata.SaveCheckUpdates(on)
	}
	if err != nil {
		logf("Check for updates not changed: %v", err)
		return err
	}
	switch {
	case on && !was:
		logf("Check for updates switched on")
		checkNow()
	case !on && was:
		logf("Check for updates switched off")
	}
	return nil
}

const readyEvent = `Local\Commander-Ready`

func launchProgram(exe string, args []string) (func(time.Duration) error, error) {
	name, err := windows.UTF16PtrFromString(readyEvent)
	if err != nil {
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 1, 0, name)
	if err != nil {
		return nil, err
	}
	if err := windows.ResetEvent(ev); err != nil {
		windows.CloseHandle(ev)
		return nil, err
	}
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(ev)
		return nil, err
	}
	proc, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
	if err != nil {
		cmd.Process.Kill()
		cmd.Process.Release()
		windows.CloseHandle(ev)
		return nil, err
	}
	return func(wait time.Duration) error {
		defer windows.CloseHandle(ev)
		defer windows.CloseHandle(proc)
		defer cmd.Process.Release()
		got, err := windows.WaitForMultipleObjects([]windows.Handle{ev, proc}, false, uint32(wait.Milliseconds()))
		switch {
		case err != nil:
			return err
		case got == windows.WAIT_OBJECT_0:
			return nil
		case got == windows.WAIT_OBJECT_0+1:
			var code uint32
			if err := windows.GetExitCodeProcess(proc, &code); err != nil {
				return fmt.Errorf("the new Commander ended: %w", err)
			}
			return fmt.Errorf("the new Commander ended with exit code %d", code)
		}
		if err := windows.TerminateProcess(proc, 1); err != nil {
			return fmt.Errorf("the new Commander did not report within %v and could not be ended: %w", wait, err)
		}
		windows.WaitForSingleObject(proc, windows.INFINITE)
		return errNotReady
	}, nil
}

var errNotReady = errors.New("the new Commander did not report that it runs in time")

func reportReady(logf func(string, ...any)) {
	name, err := windows.UTF16PtrFromString(readyEvent)
	if err == nil {
		var ev windows.Handle
		if ev, err = windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name); err == nil {
			err = windows.SetEvent(ev)
			windows.CloseHandle(ev)
		}
	}
	if err != nil {
		logf("the Commander that started this one was not told that it runs: %v", err)
		return
	}
	logf("told the Commander that started this one that it runs")
}
