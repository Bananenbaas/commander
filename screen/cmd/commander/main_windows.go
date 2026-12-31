// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/autostart"
	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/deviceupdate"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
	"github.com/Bananenbaas/commander/screen/internal/startenv"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/tray"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

func main() {
	os.Exit(commander(&commanderRun{self: os.Executable, out: realOutside()}, os.Args[1:]))
}

type commanderRun struct {
	self          func() (string, error)
	out           outside
	deviceUpdates *deviceupdate.Checker
	pluginUpdates *plugin.Schedule
	args          []string
	exe           string
	exeErr        error
	parsed        startArgs
	parseErr      error
	logErr        error
	logf          func(string, ...any)
	dir           string

	tr         trayIcon
	prev       supervisor.State
	refusal    refusalBalloon
	crashOnce  sync.Once
	svc        *control.Service
	plugins    *plugin.Manager
	reg        *module.Registry
	guests     *guestdevices.Devices
	bat        *batteryTray
	reader     *battery.Reader
	sw         *gameswitch.Switch
	keys       *action.Keys
	starts     action.Launcher
	win        *windowServer
	windowOpen atomic.Pointer[func() bool]
	sup        *supervisor.Supervisor
	upd        *updater
	record     startRecord
	own        *ownProgram
	second     *secondfile.File

	normal, failed, lamp []byte

	served     chan struct{}
	serveErr   error
	sessionEnd atomic.Bool
	ctx        context.Context
	cancel     context.CancelFunc
	updCtx     context.Context
	updCancel  context.CancelFunc
	trayUp     chan struct{}
}

func commander(c *commanderRun, args []string) int {
	if isTestVersion && hasService(args) {
		return 1
	}
	if hasService(args) {
		return runService(args, winsvc.Control{})
	}
	exe, exeErr := c.self()
	if exeErr != nil {
		exe = ""
	}
	portable, installedErr := portableStart(exe)
	parsed, parseErr := parseStart(args, portable, savedFolder)
	parts, isAllowed := outsideFor(exe, parseErr == nil && parsed.portable, c.out)
	if !isAllowed {
		return 1
	}
	c.out = parts
	if errors.Is(parseErr, errBadSetup) || (parseErr == nil && parsed.setup != nil) {
		return setupMain(c.out, args, exe, portable, installedErr, parsed.setup)
	}
	if parseErr == nil && parsed.portable {
		appdata.SetPortable(portableHome(parsed.dir))
	}
	if parseErr == nil && parsed.window {
		return windowMain(installedErr)
	}
	envErr := startenv.Restore()

	logw, logErr := appdata.OpenLog()
	out := io.Discard
	if logErr == nil {
		defer logw.Close()
		out = logw
		boxLogOK.Store(true)
	}
	logf := log.New(out, "", 0).Printf
	panics.SetLog(logf)
	logf("Commander %s starts", version)
	if parseErr == nil && parsed.portable {
		logf("portable: using %s", parsed.dir)
	}
	logInstalled(logf, installedErr)
	if envErr != nil {
		logf("cannot put the WEBVIEW2_* environment variables back: %v", envErr)
	}

	c.args, c.exe, c.exeErr, c.parsed, c.parseErr, c.logErr, c.logf = args, exe, exeErr, parsed, parseErr, logErr, logf
	if code, ended := c.lookAtUpdate(); ended {
		return code
	}
	if code, ended := c.mayStart(); ended {
		return code
	}
	takeOverSettings(exe, portable, c.logf, c.dir)
	startLogSettings(c.logf)

	c.prev = supervisor.State{Phase: supervisor.Starting, Run: run.Status{Profile: -1}}
	if code, ended := c.makeRegistry(); ended {
		return code
	}
	c.followLead()
	if code, ended := c.startSupervisor(); ended {
		return code
	}
	c.makePlugins()
	c.recordStart()

	if code, ended := c.drawIcons(); ended {
		return code
	}

	c.served = make(chan struct{})
	c.ctx, c.cancel = context.WithCancel(context.Background())
	defer c.cancel()
	c.updCtx, c.updCancel = context.WithCancel(context.Background())
	defer c.updCancel()
	c.trayUp = make(chan struct{})
	c.upd = newUpdater(c.out, c.exe, c.dir, func(title, text string, onClick func()) {
		<-c.trayUp
		c.tr.BalloonAction(title, text, onClick)
	}, c.sup.Stop, c.logf)
	c.second = newSecondFile(c.exe, newUpdateClient(c.out.web, c.logf), c.upd, c.logf)
	c.makeBatteryTray()
	c.makeService()
	c.startModules()
	c.plugins.Start()
	defer c.plugins.Close()
	c.win = newWindowServer(c.svc, c.exe, c.logf)
	isOpen := c.win.conn.connected
	c.windowOpen.Store(&isOpen)
	if code, ended := c.showTray(); ended {
		return code
	}
	close(c.trayUp)
	c.trayIsUp()
	c.serve()
	c.waitForEnd()
	return c.stop()
}

func setupMain(real outside, args []string, exe, portable string, installedErr error, sa *setupArgs) int {
	logw, err := appdata.OpenLog()
	out := io.Discard
	if err == nil {
		defer logw.Close()
		out = logw
	}
	logf := log.New(out, "", 0).Printf
	logf("Commander %s setup", version)
	logInstalled(logf, installedErr)
	if sa == nil {
		logf("setup: unusable arguments: %q", args)
		return 1
	}
	lost := takeOverAtSetup(*sa, exe, portable, logf)
	err = runSetup(*sa, setupDeps{
		exe:              exe,
		saveFolder:       appdata.SaveFolder,
		saveCheckUpdates: appdata.SaveCheckUpdates,
		enabled:          real.startup.enabled,
		enable:           real.startup.enable,
		disable:          real.startup.disable,
		logf:             logf,
	})
	if err != nil {
		logf("setup not finished: %v", err)
	} else {
		logf("setup done")
	}
	if exe != "" {
		newOwnProgram(exe, savedUpdateFiles, logf).setup()
	}
	newSecondFile(exe, newUpdateClient(real.web, logf), &updater{}, logf).Keep()
	return setupCode(err, lost)
}

func menu(sup *supervisor.Supervisor, start startup, kb7 func() (save, restore bool), kb7Name func() module.DeviceName, reloadModules func(), dir, exe string, logf func(string, ...any), openWindow func(), updates []tray.Item) []tray.Item {
	items := []tray.Item{
		{Label: "Open Commander", OnClick: func() {
			logf("Open Commander chosen")
			openWindow()
		}},
		{Separator: true},
		{Label: "Reload configuration", OnClick: func() {
			logf("Reload configuration chosen")
			sup.Reload()
			reloadModules()
		}},
		{
			LabelFunc: func() string { return saveLabel(kb7Name()) },
			Visible:   func() bool { save, _ := kb7(); return save },
			OnClick: func() {
				logf("Save to the KB7 chosen")
				sup.Apply()
			},
		},
		{
			Label:   "Restore Commander settings",
			Visible: func() bool { _, restore := kb7(); return restore },
			OnClick: func() {
				logf("Restore Commander settings chosen")
				sup.PutProfilesBack()
			},
		},
		{Separator: true},
		{
			Label: "Start with Windows",
			Checked: func() bool {
				on, err := start.enabled(exe)
				if err != nil {
					logf("Start with Windows: %v", err)
				}
				return on
			},
			OnClick: func() { toggleAutostart(start, exe, dir, logf) },
		},
	}
	items = append(items, updates...)
	return append(items, []tray.Item{
		{Label: "Open configuration folder", OnClick: func() { openPath(dir, logf) }},
		{Label: "Open log", OnClick: func() { openPath(appdata.LogPath(), logf) }},
		{Label: "Help", OnClick: func() {
			logf("Help chosen")
			openPath(control.HelpURL, logf)
		}},
		{Separator: true},
		{Label: "Quit", OnClick: func() {
			logf("Quit chosen")
			sup.Stop()
		}},
	}...)
}

func toggleAutostart(start startup, exe, dir string, logf func(string, ...any)) {
	if exe == "" {
		messageBox("Could not change Start with Windows. Commander can't find its own program file.", windows.MB_ICONWARNING)
		return
	}
	on, err := start.enabled(exe)
	if err != nil {
		logf("Start with Windows not changed: %v", err)
	} else {
		err = setAutostart(start, exe, dir, !on, logf)
	}
	if err != nil {
		messageBox(errorBoxText("Could not change Start with Windows.", err), windows.MB_ICONWARNING)
	}
}

func setAutostart(start startup, exe, dir string, on bool, logf func(string, ...any)) error {
	if exe == "" {
		return errNoExe
	}
	var err error
	if on {
		err = start.enable(exe, dir)
	} else {
		err = start.disable()
	}
	if err != nil {
		logf("Start with Windows not changed: %v", causeOf(err))
		return err
	}
	if on {
		logf("Start with Windows switched on: %s", autostart.Command(exe, dir))
	} else {
		logf("Start with Windows switched off")
	}
	return nil
}

func openPath(path string, logf func(string, ...any)) {
	if err := shellOpen(path); err != nil {
		logf("cannot open %s: %v", path, err)
		messageBox(openFailureText(path, err), windows.MB_ICONWARNING)
	}
}

func shellOpen(path string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	switch err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err {
	case nil, syscall.Errno(windows.S_FALSE):
		defer windows.CoUninitialize()
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

var messageBox = func(text string, style uint32) {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString(appTitle)
	windows.MessageBox(0, t, title, windows.MB_OK|style)
}
