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
	"runtime/debug"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/autostart"
	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/icon"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	"github.com/Bananenbaas/commander/screen/internal/pcinfo"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/startenv"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/tray"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

// endSessionWait is the longest wait for the clean stop when the Windows
// session ends.
const endSessionWait = 5 * time.Second

// crashWait is the longest wait for the tray icon to go after a panic.
const crashWait = 2 * time.Second

func main() {
	os.Exit(commander(os.Args[1:]))
}

type commanderRun struct {
	args     []string
	exe      string
	exeErr   error
	parsed   startArgs
	parseErr error
	logErr   error
	logf     func(string, ...any)
	dir      string

	// The tray exists before Serve starts, and OnState is only called by
	// Serve. Its calls never overlap, so prev needs no lock.
	tr        *tray.Tray
	prev      supervisor.State
	refusal   refusalBalloon
	crashOnce sync.Once
	// svc is set before Serve starts, so OnState sees it.
	svc *control.Service
	// The plugins are made once the folder is known, and the device
	// modules start then; the supervisor only calls them from Serve on.
	plugins *plugin.Manager
	reg     *module.Registry
	// bat keeps the tooltip and the battery icon; made before Serve.
	bat    *batteryTray
	reader *battery.Reader
	// The game profile switched to by hand, which the KB7's loop and the
	// DisplayPad's share, led by the device the settings follow.
	sw  *gameswitch.Switch
	win *windowServer
	// windowOpen says whether the window is open; set once its server
	// exists.
	windowOpen atomic.Pointer[func() bool]
	sup        *supervisor.Supervisor
	upd        *updater
	record     startRecord

	normal, failed, lamp []byte

	served     chan struct{} // closed when Serve has returned
	serveErr   error
	sessionEnd atomic.Bool
	ctx        context.Context
	cancel     context.CancelFunc
	// updCtx ends checks and downloads once the loop has stopped.
	updCtx    context.Context
	updCancel context.CancelFunc
	// trayUp is closed once tr is set; a menu click could come before.
	trayUp chan struct{}
}

// commander runs Commander and returns the exit code: 0 after a clean stop,
// 1 when it could not start or not stop cleanly.
func commander(args []string) int {
	// The run with administrator rights that switches one Windows service
	// (service.go) comes before everything: it reads no settings, opens no
	// log and no device, shows nothing, and ends with its exit code.
	if hasService(args) {
		return runService(args, winsvc.Control{})
	}
	// A folder config next to the program makes Commander portable, unless
	// a folder argument names another folder.
	exe, exeErr := os.Executable()
	if exeErr != nil {
		exe = ""
	}
	// The window process (--window) comes first: it takes no lock, starts
	// no supervisor and no tray, and has a log of its own. The settings
	// are read only for a start without a folder.
	parsed, parseErr := parseStart(args, portableConfig(exe), appdata.LoadFolder)
	// The installer's switch shows no window, also when its arguments are
	// wrong, and writes only the user's settings, never portable ones.
	if errors.Is(parseErr, errBadSetup) || (parseErr == nil && parsed.setup != nil) {
		return setupMain(args, exe, parsed.setup)
	}
	if parseErr == nil && parsed.portable {
		// Settings, logs and WebView2's data stay in the portable folder.
		appdata.SetPortable(portableHome(parsed.dir))
	}
	if parseErr == nil && parsed.window {
		return windowMain()
	}
	// The tray shows no browser: undo what the WebView2 binding's init set,
	// so the programs it starts get the environment Commander got.
	envErr := startenv.Restore()

	logw, logErr := appdata.OpenLog()
	out := io.Discard
	if logErr == nil {
		defer logw.Close()
		out = logw
		boxLogOK.Store(true)
	}
	// The log writer puts the date and time in front of every line.
	logf := log.New(out, "", 0).Printf
	// A panic on one of Commander's goroutines is written here before the
	// process ends.
	panics.SetLog(logf)
	logf("Commander %s starts", version)
	if parseErr == nil && parsed.portable {
		logf("portable: using %s", parsed.dir)
	}
	if envErr != nil {
		logf("cannot put the WEBVIEW2_* environment variables back: %v", envErr)
	}

	c := &commanderRun{args: args, exe: exe, exeErr: exeErr, parsed: parsed, parseErr: parseErr, logErr: logErr, logf: logf}
	switching := func() bool {
		on, err := switchMarked(switchMark)
		if err != nil {
			c.logf("cannot tell whether another Commander is changing its configuration folder: %v", err)
		}
		return on
	}
	if !c.parsed.restarted && switching() {
		c.logf("not started: %v", errSwitching)
		return 0
	}

	err := c.parseErr
	c.dir = c.parsed.dir
	if errors.Is(err, errBadArgs) {
		c.logf("unusable arguments: %q", c.args)
		messageBox(tooManyArgsText, windows.MB_ICONINFORMATION)
		return 1
	}
	if errors.Is(err, errNoFolder) {
		c.logf("no usable configuration folder in the arguments %q or the settings", c.args)
		messageBox(usageText, windows.MB_ICONINFORMATION)
		return 1
	}
	if err != nil {
		c.logf("cannot read the settings: %v", err)
		messageBox(errorBoxText("Commander can't read its settings.", err), windows.MB_ICONWARNING)
		return 1
	}
	startLogSettings(c.logf)

	// crash ends Commander after a panic: it logs it with the stack, takes
	// the tray icon away if it can and exits with 1. It is for panics on the
	// goroutine that runs Serve, where the process cannot go on; OnState
	// handles its own panics.
	crash := func(v any) {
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
	c.prev = supervisor.State{Phase: supervisor.Starting, Run: run.Status{Profile: -1}}
	board, err := pcinfo.Board()
	if err != nil {
		c.logf("motherboard: not offered: %v", err)
	}
	c.reg, err = newRegistry(module.PC{Board: board}, c.logf)
	if err != nil {
		c.logf("not started: %v", err)
		messageBox(errorBoxText("Commander can't start.", err), windows.MB_ICONWARNING)
		return 1
	}
	lead, err := appdata.LoadFollow()
	if err != nil {
		c.logf("Follow the profile of is None: %v", err)
		lead = gameswitch.LeadNone
	}
	c.sw = gameswitch.New(lead)
	opts := supervisor.Options{
		Logf:    c.logf,
		Version: version,
		Plugin:  func(p, a string) error { return c.plugins.Action(p, a) },
		Signals: func() map[string]bool { return c.plugins.Signals() },
		Switch:  c.sw,
		// With the KB7 switched off in Settings nothing is loaded for it
		// and nothing opens it, from the start.
		Off:    !kb7On(c.reg),
		Naming: kb7Naming(c.reg),
		// A reload Commander makes by itself, once a folder that could not
		// be loaded loads again, has the other devices read it too, as
		// Reload configuration in the tray does.
		Reloaded: c.reg.ReloadAll,
		OnState: func(st supervisor.State) {
			defer func() {
				if v := recover(); v != nil {
					// OnState can run on the loop goroutine, so ending the
					// process here would skip the clean stop. Drop the update.
					c.logf("tray state update dropped after a panic: %v\n%s", v, debug.Stack())
				}
			}()
			// SetTip, SetFailed and Balloon only post to the tray's thread.
			// The tooltip carries the batteries as well. A KB7 that is
			// switched off or was never seen shows nowhere in the tray: no
			// status in the tooltip, no error icon, no blinking antenna and
			// no balloons.
			shown := c.svc.KB7Listed(st)
			c.bat.setState(st, shown)
			c.tr.SetFailed(shown && st.Phase == supervisor.Failed)
			c.tr.SetAlert(shown && notAnswering(st))
			n := c.reg.DeviceName(kb7.ID)
			bs := balloonsShown(n, c.prev, st, shown)
			if open := c.windowOpen.Load(); open != nil && (*open)() {
				// The window shows a save itself.
				bs = withoutSaved(n, bs)
			}
			bs = append(bs, c.refusal.next(n, st, shown)...)
			for _, b := range bs {
				c.tr.Balloon(b.title, b.text)
			}
			c.prev = st
			// SetState returns at once; the window gets the state as an
			// event, or reads it when it connects.
			c.svc.SetState(st)
		},
	}
	// After an update the old Commander may still be giving back the locks.
	c.sup, err = startUnlessSwitching(c.parsed.restarted, switching, func() (*supervisor.Supervisor, error) {
		return newWithRetry(context.Background(), func() (*supervisor.Supervisor, error) {
			return supervisor.New(c.dir, opts)
		}, lockWait, c.parsed.updatedFrom != "" || c.parsed.restarted)
	})
	if errors.Is(err, errSwitching) {
		c.logf("not started: %v", err)
		return 0
	}
	if err != nil {
		c.logf("not started: %v", err)
		if msg, ok := heldMessage(err); ok {
			messageBox(msg, windows.MB_ICONINFORMATION)
		} else {
			messageBox(errorBoxText("Commander can't start.", err), windows.MB_ICONWARNING)
		}
		return 1
	}
	c.dir = c.sup.Dir()
	c.logf("configuration folder: %s", c.dir)
	c.plugins = plugin.New(plugin.Options{
		Dir: c.dir, Version: version, Logf: c.logf,
		// The yes of the user is kept with Commander's own settings, sealed
		// for this Windows user, not in the configuration folder.
		Consent: appdata.PluginConsentStore{},
		// Started below, once the modules and svc are there. Only the
		// DisplayPad draws plugin values; the KB7 shows none.
		OnChange: func() {
			c.reg.Values()
			c.svc.PluginsChanged()
		},
	})

	if c.exeErr != nil {
		c.logf("cannot find commander.exe itself, so Start with Windows cannot be changed and updates cannot be installed: %v", c.exeErr)
	}
	if c.exe != "" {
		// Files left by an update. After a restart the old program may still
		// be ending, so its .old is left to the retry once the tray is up.
		for _, err := range cleanLeftovers(c.exe, c.parsed.updatedFrom != "") {
			c.logf("leftover of an update not removed: %v", err)
		}
	}
	c.record = startRecord{
		exe: c.exe, dir: c.dir,
		fromArg: c.parsed.fromArg, portable: c.parsed.portable, restarted: c.parsed.restarted,
		forget:     folderLeftovers.forget,
		saveFolder: appdata.SaveFolder,
		enabled:    autostart.Enabled,
		enable:     autostart.Enable,
		logf:       c.logf,
	}
	c.record.atStart()

	// The tray has its own drawing of the helmet, without the tile; the
	// window and the program file keep the tile.
	c.normal, err = icon.TrayICO(icon.Sizes, icon.MarkNone)
	if err == nil {
		c.failed, err = icon.TrayICO(icon.Sizes, icon.MarkFailed)
	}
	if err == nil {
		c.lamp, err = icon.TrayICO(icon.Sizes, icon.MarkLamp)
	}
	if err != nil {
		c.sup.Close()
		c.logf("cannot draw the icon: %v", err)
		messageBox(errorBoxText("Commander can't draw its icon.", err), windows.MB_ICONWARNING)
		return 1
	}

	c.served = make(chan struct{})
	c.ctx, c.cancel = context.WithCancel(context.Background())
	defer c.cancel()
	c.updCtx, c.updCancel = context.WithCancel(context.Background())
	defer c.updCancel()
	c.trayUp = make(chan struct{})
	c.upd = newUpdater(c.exe, c.dir, func(title, text string, onClick func()) {
		<-c.trayUp
		c.tr.BalloonAction(title, text, onClick)
	}, c.sup.Stop, c.logf)
	choice, err := appdata.LoadBatteryTray()
	if err != nil {
		c.logf("the battery icon stays off: %v", err)
		choice = ""
	}
	own, err := appdata.LoadBatteryOwnIcon()
	if err != nil {
		c.logf("the battery shows in Commander's icon: %v", err)
		own = false
	}
	c.bat = newBatteryTray(nil, choice, own, c.prev, func(id string) module.DeviceName { return c.reg.DeviceName(module.ID(id)) }, c.logf)
	// The window: a listener on the user's pipe, served one window at a
	// time. Without the listener the tray works as before.
	// The device modules that are on start now; the DisplayPad has a loop
	// of its own, apart from the KB7's, and the G703 none: its module
	// makes the one owner that the window's calls and the reads of its
	// battery share, so they never overlap. They end with Commander.
	deps := controlDeps(c.updCtx, c.exe, c.dir, c.upd, c.sup, c.served, c.reg, c.plugins, c.sw, c.bat, c.logf)
	deps.Updated = c.parsed.updatedFrom != ""
	deps.LogErr = c.logErr
	c.svc = control.New(deps)
	// An update found by any check, the automatic ones included, reaches
	// the window as the "update" event.
	c.upd.setOnOffer(c.svc.UpdateFound)
	// The KB7's module only passes its switch on to the supervisor, which
	// was made on or off above as that switch says.
	c.reg.Start(context.Background(), hostFor(c.dir, c.plugins, c.sw, c.logf, c.svc.SetModuleState, c.sup))
	// kb7Shown: the tray shows the KB7 for the state the supervisor is in.
	kb7Shown := func() (supervisor.State, bool) {
		st := c.sup.State()
		return st, c.svc.KB7Listed(st)
	}
	c.bat.setState(kb7Shown())
	// The batteries read are those of the modules that are on; a switch in
	// Settings brings the list up to date.
	c.reader = &battery.Reader{Devices: c.reg.Batteries(), OnChange: c.bat.setLevels, Logf: c.logf}
	c.bat.setLevels(c.reader.States())
	c.reg.OnSwitch(func() { c.reader.SetDevices(c.reg.Batteries()) })
	// A rename shows in the tooltips at once, not with the next state.
	c.reg.OnRename(c.bat.renamed)
	// The plugins that are on start now; they end with Commander.
	c.plugins.Start()
	defer c.plugins.Close()
	c.win = newWindowServer(c.svc, c.exe, c.logf)
	isOpen := c.win.conn.connected
	c.windowOpen.Store(&isOpen)
	c.tr, err = tray.Run(c.ctx, tray.Options{
		Icon:       c.normal,
		FailedIcon: c.failed,
		AlertIcon:  c.lamp,
		Tip:        tipShown(c.prev, kb7Naming(c.reg)(), c.svc.KB7Listed(c.prev), ""),
		Items:      menu(c.sup, func() (save, restore bool) { return kb7Items(kb7Shown()) }, func() module.DeviceName { return c.reg.DeviceName(kb7.ID) }, c.reg.ReloadAll, c.dir, c.exe, c.logf, c.win.ctl.open, updateItems(c.updCtx, c.upd, c.logf)),
		OnClick:    c.win.ctl.open,
		// A device that came may be one with a battery: read it.
		OnDeviceChange: func() {
			c.reader.Changed()
			c.reg.DevicesChanged()
			c.svc.DevicesChanged()
		},
		OnResume: c.reg.Resumed,
		OnEndSession: func() {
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
		},
	})
	if err != nil {
		c.win.stop()
		// The supervisor never served: closed first, so that the KB7's
		// module does not wait for an answer to its switch.
		c.sup.Close()
		c.reg.Stop(module.StopWait)
		c.logf("cannot show the tray icon: %v", err)
		messageBox(errorBoxText("Commander can't show its icon in the system tray.", err), windows.MB_ICONWARNING)
		return 1
	}
	close(c.trayUp)
	if c.parsed.restarted {
		c.record.atReady(func() bool { return reportReady(c.logf) })
		go func() { defer panics.Log(); c.win.ctl.open() }()
	}
	// The tooltip and the battery icon follow the batteries from now on;
	// the first read is made at once, the next every 5 minutes. The reads
	// end with the loop.
	c.bat.attach(c.tr)
	go func() { defer panics.Log(); c.reader.Run(c.updCtx) }()
	if c.logErr != nil {
		c.tr.Balloon(appTitle, control.LogFailedText(c.logErr))
	}
	if c.parsed.updatedFrom != "" {
		c.logf("updated from %s to %s", c.parsed.updatedFrom, version)
		if c.exe != "" {
			go func() { defer panics.Log(); removeOld(c.updCtx, c.exe+".old", c.logf) }()
		}
		c.tr.Balloon(appTitle, control.UpdatedText(version))
	}
	go func() { defer panics.Log(); scheduleChecks(c.updCtx, c.upd, c.logf) }()

	go func() {
		defer panics.Log()
		// Serve has stopped the loop and given back the locks before a
		// panic gets here.
		defer func() {
			if v := recover(); v != nil {
				crash(v)
			}
		}()
		defer close(c.served)
		c.serveErr = c.sup.Serve(context.Background())
	}()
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

// setupMain is commander.exe --setup, which the installer runs hidden and
// waits for: it writes the settings and the Run value as sa says, logs what
// it did and returns the exit code, 0 when every step worked. sa is nil when
// the arguments were not usable. It shows nothing.
func setupMain(args []string, exe string, sa *setupArgs) int {
	logw, err := appdata.OpenLog()
	out := io.Discard
	if err == nil {
		defer logw.Close()
		out = logw
	}
	logf := log.New(out, "", 0).Printf
	logf("Commander %s setup", version)
	if sa == nil {
		logf("setup: unusable arguments: %q", args)
		return 1
	}
	err = runSetup(*sa, setupDeps{
		exe:              exe,
		saveFolder:       appdata.SaveFolder,
		saveCheckUpdates: appdata.SaveCheckUpdates,
		enabled:          autostart.Enabled,
		enable:           autostart.Enable,
		disable:          autostart.Disable,
		logf:             logf,
	})
	if err != nil {
		logf("setup not finished: %v", err)
		return 1
	}
	logf("setup done")
	return 0
}

// menu builds the tray menu; kb7 says which of the two items of the KB7
// show now (kb7Items), kb7Name is the KB7's name as the user reads it, asked
// each time the menu opens, reloadModules has the device modules that run read
// the configuration again, openWindow is what Open Commander runs, and
// updates are the items for updates, put after Start with Windows.
func menu(sup *supervisor.Supervisor, kb7 func() (save, restore bool), kb7Name func() module.DeviceName, reloadModules func(), dir, exe string, logf func(string, ...any), openWindow func(), updates []tray.Item) []tray.Item {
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
			// Not shown while the KB7 is switched off or was never seen.
			LabelFunc: func() string { return saveLabel(kb7Name()) },
			Visible:   func() bool { save, _ := kb7(); return save },
			OnClick: func() {
				logf("Save to the KB7 chosen")
				sup.Apply()
			},
		},
		{
			// Shown only at rest, and only with the KB7: it ends the rest
			// and puts the whole layout back, every picture included.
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
				on, err := autostart.Enabled(exe)
				if err != nil {
					logf("Start with Windows: %v", err)
				}
				return on
			},
			OnClick: func() { toggleAutostart(exe, dir, logf) },
		},
	}
	items = append(items, updates...)
	return append(items, []tray.Item{
		{Label: "Open configuration folder", OnClick: func() { openPath(dir, logf) }},
		{Label: "Open log", OnClick: func() { openPath(appdata.LogPath(), logf) }},
		// The same address and the same opening as the window's Help row.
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

// toggleAutostart switches starting with Windows on or off.
func toggleAutostart(exe, dir string, logf func(string, ...any)) {
	if exe == "" {
		messageBox("Start with Windows can't be changed: Commander can't find its own program file.", windows.MB_ICONWARNING)
		return
	}
	on, err := autostart.Enabled(exe)
	if err != nil {
		logf("Start with Windows not changed: %v", err)
	} else {
		err = setAutostart(exe, dir, !on, logf)
	}
	if err != nil {
		messageBox(errorBoxText("Start with Windows was not changed.", err), windows.MB_ICONWARNING)
	}
}

// setAutostart switches starting with Windows on, with dir, or off. The menu
// and the window both use it; the menu's tick reads the registry each time.
func setAutostart(exe, dir string, on bool, logf func(string, ...any)) error {
	if exe == "" {
		return errNoExe
	}
	var err error
	if on {
		err = autostart.Enable(exe, dir)
	} else {
		err = autostart.Disable()
	}
	if err != nil {
		logf("Start with Windows not changed: %v", err)
		return err
	}
	if on {
		logf("Start with Windows switched on: %s", autostart.Command(exe, dir))
	} else {
		logf("Start with Windows switched off")
	}
	return nil
}

// openPath opens a folder or file the way Explorer does, or one of
// Commander's own web addresses in the browser; a failure is shown.
func openPath(path string, logf func(string, ...any)) {
	if err := shellOpen(path); err != nil {
		logf("cannot open %s: %v", path, err)
		messageBox(openFailureText(path, err), windows.MB_ICONWARNING)
	}
}

// shellOpen runs the shell's "open" verb on path. The shell may use COM for
// it, so the call is made from a thread of its own with COM set up.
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

// messageBox shows text in a message box titled Commander, with an OK
// button and the icon in style (MB_ICONINFORMATION or MB_ICONWARNING), and
// waits for it to be closed.
func messageBox(text string, style uint32) {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString(appTitle)
	windows.MessageBox(0, t, title, windows.MB_OK|style)
}
