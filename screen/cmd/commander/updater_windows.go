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
		files:   savedUpdateFiles,
		current: version,
		exe:     exe,
		dir:     dir,
	}
}

var savedUpdateFiles = updateFiles{load: appdata.LoadUpdateFiles, save: appdata.SaveUpdateFiles}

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

var (
	waitForAny       = windows.WaitForMultipleObjects
	terminateProcess = windows.TerminateProcess
)

func launchProgram(exe string, args []string) (*newCommander, error) {
	return launchNamed(readyEvent, exe, args)
}

func launchNamed(event, exe string, args []string) (*newCommander, error) {
	name, err := windows.UTF16PtrFromString(event)
	if err != nil {
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 1, 0, name)
	if err != nil && !(ev != 0 && errors.Is(err, windows.ERROR_ALREADY_EXISTS)) {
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
	with := func(f func(proc windows.Handle) error) error {
		var ferr error
		err := cmd.Process.WithHandle(func(h uintptr) { ferr = f(windows.Handle(h)) })
		return errors.Join(err, ferr)
	}
	return &newCommander{
		ready: func(wait time.Duration) error {
			return with(func(proc windows.Handle) error { return waitReady(ev, proc, wait) })
		},
		end: func(wait time.Duration) error {
			return with(func(proc windows.Handle) error { return endProcess(proc, wait) })
		},
		close: func() {
			cmd.Process.Release()
			windows.CloseHandle(ev)
		},
	}, nil
}

func waitReady(ev, proc windows.Handle, wait time.Duration) error {
	got, err := waitForAny([]windows.Handle{ev, proc}, false, uint32(wait.Milliseconds()))
	switch {
	case err != nil:
		return fmt.Errorf("waiting for the new Commander: %w", err)
	case got == windows.WAIT_OBJECT_0:
		return nil
	case got == windows.WAIT_OBJECT_0+1:
		var code uint32
		if err := windows.GetExitCodeProcess(proc, &code); err != nil {
			return fmt.Errorf("the new Commander ended: %w", err)
		}
		return fmt.Errorf("the new Commander ended with exit code %d", code)
	}
	return errNotReady
}

func endProcess(proc windows.Handle, wait time.Duration) error {
	terr := terminateProcess(proc, 1)
	got, err := windows.WaitForSingleObject(proc, uint32(wait.Milliseconds()))
	switch {
	case err == nil && got == windows.WAIT_OBJECT_0:
		return nil
	case terr != nil:
		return fmt.Errorf("the new Commander could not be ended: %w", terr)
	case err != nil:
		return fmt.Errorf("whether the new Commander ended is not known: %w", err)
	}
	return fmt.Errorf("the new Commander did not end within %v", wait)
}

var errNotReady = errors.New("the new Commander did not report that it runs in time")

const switchMark = `Local\Commander-Switching`

func markSwitch(mark string) (release func() error, err error) {
	name, err := windows.UTF16PtrFromString(mark)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil && !(h != 0 && errors.Is(err, windows.ERROR_ALREADY_EXISTS)) {
		return nil, err
	}
	return func() error { return windows.CloseHandle(h) }, nil
}

func switchMarked(mark string) (bool, error) {
	name, err := windows.UTF16PtrFromString(mark)
	if err != nil {
		return false, err
	}
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	switch {
	case err == nil:
		return true, windows.CloseHandle(h)
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return true, nil
	case errors.Is(err, windows.ERROR_FILE_NOT_FOUND):
		return false, nil
	}
	return false, err
}

func reportReady(logf func(string, ...any)) bool { return tellReady(readyEvent, logf) }

func tellReady(event string, logf func(string, ...any)) bool {
	name, err := windows.UTF16PtrFromString(event)
	if err == nil {
		var ev windows.Handle
		if ev, err = windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name); err == nil {
			err = windows.SetEvent(ev)
			windows.CloseHandle(ev)
		}
	}
	if err != nil {
		logf("the Commander that started this one was not told that it runs: %v", err)
		return false
	}
	logf("told the Commander that started this one that it runs")
	return true
}
