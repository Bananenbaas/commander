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
	// it is installed or a folder argument names another folder.
	exe, exeErr := os.Executable()
	if exeErr != nil {
		exe = ""
	}
	// The window process (--window) comes first: it takes no lock, starts
	// no supervisor and no tray, and has a log of its own. The settings
	// are read only for a start without a folder.
	portable, installedErr := portableStart(exe)
	parsed, parseErr := parseStart(args, portable, appdata.LoadFolder)
	// The installer's switch shows no window, also when its arguments are
	// wrong, and writes only the user's settings, never portable ones.
	if errors.Is(parseErr, errBadSetup) || (parseErr == nil && parsed.setup != nil) {
		return setupMain(args, exe, portable, installedErr, parsed.setup)
	}
	if parseErr == nil && parsed.portable {
		// Settings, logs and WebView2's data stay in the portable folder.
		appdata.SetPortable(portableHome(parsed.dir))
	}
	if parseErr == nil && parsed.window {
		return windowMain(installedErr)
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
	logInstalled(logf, installedErr)
	if envErr != nil {
		logf("cannot put the WEBVIEW2_* environment variables back: %v", envErr)
	}

	switching := func() bool {
		on, err := switchMarked(switchMark)
		if err != nil {
			logf("cannot tell whether another Commander is changing its configuration folder: %v", err)
		}
		return on
	}
	if !parsed.restarted && switching() {
		logf("not started: %v", errSwitching)
		return 0
	}

	err := parseErr
	dir, fromArg := parsed.dir, parsed.fromArg
	if errors.Is(err, errBadArgs) {
		logf("unusable arguments: %q", args)
		messageBox(tooManyArgsText, windows.MB_ICONINFORMATION)
		return 1
	}
	if errors.Is(err, errNoFolder) {
		logf("no usable configuration folder in the arguments %q or the settings", args)
		messageBox(usageText, windows.MB_ICONINFORMATION)
		return 1
	}
	if err != nil {
		logf("cannot read the settings: %v", err)
		messageBox(errorBoxText("Commander can't read its settings.", err), windows.MB_ICONWARNING)
		return 1
	}
	takeOverSettings(exe, portable, logf, dir)
	startLogSettings(logf)

	// The tray exists before Serve starts, and OnState is only called by
	// Serve. Its calls never overlap, so prev needs no lock.
	var tr *tray.Tray
	var cancel context.CancelFunc
	var crashOnce sync.Once
	// svc is set before Serve starts, so OnState sees it.
	var svc *control.Service
	// crash ends Commander after a panic: it logs it with the stack, takes
	// the tray icon away if it can and exits with 1. It is for panics on the
	// goroutine that runs Serve, where the process cannot go on; OnState
	// handles its own panics.
	crash := func(v any) {
		crashOnce.Do(func() {
			logf("Commander failed: %v\n%s", v, debug.Stack())
			if cancel != nil {
				cancel()
			}
			if tr != nil {
				select {
				case <-tr.Done():
				case <-time.After(crashWait):
				}
			}
			os.Exit(1)
		})
	}
	prev := supervisor.State{Phase: supervisor.Starting, Run: run.Status{Profile: -1}}
	var refusal refusalBalloon
	// The plugins are made once the folder is known, and the device
	// modules start then; the supervisor only calls them from Serve on.
	var plugins *plugin.Manager
	board, err := pcinfo.Board()
	if err != nil {
		logf("motherboard: not offered: %v", err)
	}
	reg, err := newRegistry(module.PC{Board: board}, logf)
	if err != nil {
		logf("not started: %v", err)
		messageBox(errorBoxText("Commander can't start.", err), windows.MB_ICONWARNING)
		return 1
	}
	// bat keeps the tooltip and the battery icon; made below, before Serve.
	var bat *batteryTray
	// The game profile switched to by hand, which the KB7's loop and the
	// DisplayPad's share, led by the device the settings follow.
	lead, err := appdata.LoadFollow()
	if err != nil {
		logf("Follow the profile of is None: %v", err)
		lead = gameswitch.LeadNone
	}
	sw := gameswitch.New(lead)
	// windowOpen says whether the window is open; set once its server
	// exists.
	var windowOpen atomic.Pointer[func() bool]
	opts := supervisor.Options{
		Logf:    logf,
		Version: version,
		Plugin:  func(p, a string) error { return plugins.Action(p, a) },
		Signals: func() map[string]bool { return plugins.Signals() },
		Switch:  sw,
		// With the KB7 switched off in Settings nothing is loaded for it
		// and nothing opens it, from the start.
		Off:    !kb7On(reg),
		Naming: kb7Naming(reg),
		// A reload Commander makes by itself, once a folder that could not
		// be loaded loads again, has the other devices read it too, as
		// Reload configuration in the tray does.
		Reloaded: reg.ReloadAll,
		OnState: func(st supervisor.State) {
			defer func() {
				if v := recover(); v != nil {
					// OnState can run on the loop goroutine, so ending the
					// process here would skip the clean stop. Drop the update.
					logf("tray state update dropped after a panic: %v\n%s", v, debug.Stack())
				}
			}()
			// SetTip, SetFailed and Balloon only post to the tray's thread.
			// The tooltip carries the batteries as well. A KB7 that is
			// switched off or was never seen shows nowhere in the tray: no
			// status in the tooltip, no error icon, no blinking antenna and
			// no balloons.
			shown := svc.KB7Listed(st)
			bat.setState(st, shown)
			tr.SetFailed(shown && st.Phase == supervisor.Failed)
			tr.SetAlert(shown && notAnswering(st))
			n := reg.DeviceName(kb7.ID)
			bs := balloonsShown(n, prev, st, shown)
			if open := windowOpen.Load(); open != nil && (*open)() {
				// The window shows a save itself.
				bs = withoutSaved(n, bs)
			}
			bs = append(bs, refusal.next(n, st, shown)...)
			for _, b := range bs {
				tr.Balloon(b.title, b.text)
			}
			prev = st
			// SetState returns at once; the window gets the state as an
			// event, or reads it when it connects.
			svc.SetState(st)
		},
	}
	// After an update the old Commander may still be giving back the locks.
	sup, err := startUnlessSwitching(parsed.restarted, switching, func() (*supervisor.Supervisor, error) {
		return newWithRetry(context.Background(), func() (*supervisor.Supervisor, error) {
			return supervisor.New(dir, opts)
		}, lockWait, parsed.updatedFrom != "" || parsed.restarted)
	})
	if errors.Is(err, errSwitching) {
		logf("not started: %v", err)
		return 0
	}
	if err != nil {
		logf("not started: %v", err)
		if msg, ok := heldMessage(err); ok {
			messageBox(msg, windows.MB_ICONINFORMATION)
		} else {
			messageBox(errorBoxText("Commander can't start.", err), windows.MB_ICONWARNING)
		}
		return 1
	}
	dir = sup.Dir()
	logf("configuration folder: %s", dir)
	plugins = plugin.New(plugin.Options{
		Dir: dir, Version: version, Logf: logf,
		// The yes of the user is kept with Commander's own settings, sealed
		// for this Windows user, not in the configuration folder.
		Consent: appdata.PluginConsentStore{},
		// Started below, once the modules and svc are there. Only the
		// DisplayPad draws plugin values; the KB7 shows none.
		OnChange: func() {
			reg.Values()
			svc.PluginsChanged()
		},
	})

	if exeErr != nil {
		logf("cannot find commander.exe itself, so Start with Windows cannot be changed and updates cannot be installed: %v", exeErr)
	}
	if exe != "" {
		// Files left by an update. After a restart the old program may still
		// be ending, so its .old is left to the retry once the tray is up.
		for _, err := range cleanLeftovers(exe, parsed.updatedFrom != "") {
			logf("leftover of an update not removed: %v", err)
		}
	}
	record := startRecord{
		exe: exe, dir: dir,
		fromArg: fromArg, portable: parsed.portable, restarted: parsed.restarted,
		forget:     folderLeftovers.forget,
		saveFolder: appdata.SaveFolder,
		enabled:    autostart.Enabled,
		enable:     autostart.Enable,
		logf:       logf,
	}
	record.atStart()

	// The tray has its own drawing of the helmet, without the tile; the
	// window and the program file keep the tile.
	normal, err := icon.TrayICO(icon.Sizes, icon.MarkNone)
	var failed, lamp []byte
	if err == nil {
		failed, err = icon.TrayICO(icon.Sizes, icon.MarkFailed)
	}
	if err == nil {
		lamp, err = icon.TrayICO(icon.Sizes, icon.MarkLamp)
	}
	if err != nil {
		sup.Close()
		logf("cannot draw the icon: %v", err)
		messageBox(errorBoxText("Commander can't draw its icon.", err), windows.MB_ICONWARNING)
		return 1
	}

	served := make(chan struct{}) // closed when Serve has returned
	var serveErr error
	var sessionEnd atomic.Bool
	var ctx context.Context
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	// updCtx ends checks and downloads once the loop has stopped.
	updCtx, updCancel := context.WithCancel(context.Background())
	defer updCancel()
	// trayUp is closed once tr is set; a menu click could come before.
	trayUp := make(chan struct{})
	upd := newUpdater(exe, dir, func(title, text string, onClick func()) {
		<-trayUp
		tr.BalloonAction(title, text, onClick)
	}, sup.Stop, logf)
	choice, err := appdata.LoadBatteryTray()
	if err != nil {
		logf("the battery icon stays off: %v", err)
		choice = ""
	}
	own, err := appdata.LoadBatteryOwnIcon()
	if err != nil {
		logf("the battery shows in Commander's icon: %v", err)
		own = false
	}
	bat = newBatteryTray(nil, choice, own, prev, func(id string) module.DeviceName { return reg.DeviceName(module.ID(id)) }, logf)
	// The window: a listener on the user's pipe, served one window at a
	// time. Without the listener the tray works as before.
	// The device modules that are on start now; the DisplayPad has a loop
	// of its own, apart from the KB7's, and the G703 none: its module
	// makes the one owner that the window's calls and the reads of its
	// battery share, so they never overlap. They end with Commander.
	deps := controlDeps(updCtx, exe, dir, upd, sup, served, reg, plugins, sw, bat, logf)
	deps.Updated = parsed.updatedFrom != ""
	deps.LogErr = logErr
	svc = control.New(deps)
	// An update found by any check, the automatic ones included, reaches
	// the window as the "update" event.
	upd.setOnOffer(svc.UpdateFound)
	// The KB7's module only passes its switch on to the supervisor, which
	// was made on or off above as that switch says.
	reg.Start(context.Background(), hostFor(dir, plugins, sw, logf, svc.SetModuleState, sup))
	// kb7Shown: the tray shows the KB7 for the state the supervisor is in.
	kb7Shown := func() (supervisor.State, bool) {
		st := sup.State()
		return st, svc.KB7Listed(st)
	}
	bat.setState(kb7Shown())
	// The batteries read are those of the modules that are on; a switch in
	// Settings brings the list up to date.
	reader := &battery.Reader{Devices: reg.Batteries(), OnChange: bat.setLevels, Logf: logf}
	bat.setLevels(reader.States())
	reg.OnSwitch(func() { reader.SetDevices(reg.Batteries()) })
	// A rename shows in the tooltips at once, not with the next state.
	reg.OnRename(bat.renamed)
	// The plugins that are on start now; they end with Commander.
	plugins.Start()
	defer plugins.Close()
	win := newWindowServer(svc, exe, logf)
	isOpen := win.conn.connected
	windowOpen.Store(&isOpen)
	tr, err = tray.Run(ctx, tray.Options{
		Icon:       normal,
		FailedIcon: failed,
		AlertIcon:  lamp,
		Tip:        tipShown(prev, kb7Naming(reg)(), svc.KB7Listed(prev), ""),
		Items:      menu(sup, func() (save, restore bool) { return kb7Items(kb7Shown()) }, func() module.DeviceName { return reg.DeviceName(kb7.ID) }, reg.ReloadAll, dir, exe, logf, win.ctl.open, updateItems(updCtx, upd, logf)),
		OnClick:    win.ctl.open,
		// A device that came may be one with a battery: read it.
		OnDeviceChange: func() {
			reader.Changed()
			reg.DevicesChanged()
			svc.DevicesChanged()
		},
		OnResume: reg.Resumed,
		OnEndSession: func() {
			// The Windows session ends: stop cleanly, but not longer than
			// Windows waits. An upload in progress is not cut short; when
			// the session goes on after all, Commander has stopped.
			sessionEnd.Store(true)
			// The window is not stopped here: its pipe breaks when
			// Commander ends, and the window process gets its own end of
			// the session.
			logf("the Windows session ends: stopping")
			sup.Stop()
			select {
			case <-served:
			case <-time.After(endSessionWait):
				logf("not stopped within %v", endSessionWait)
			}
		},
	})
	if err != nil {
		win.stop()
		// The supervisor never served: closed first, so that the KB7's
		// module does not wait for an answer to its switch.
		sup.Close()
		reg.Stop(module.StopWait)
		logf("cannot show the tray icon: %v", err)
		messageBox(errorBoxText("Commander can't show its icon in the system tray.", err), windows.MB_ICONWARNING)
		return 1
	}
	close(trayUp)
	if parsed.restarted {
		record.atReady(func() bool { return reportReady(logf) })
		go func() { defer panics.Log(); win.ctl.open() }()
	}
	// The tooltip and the battery icon follow the batteries from now on;
	// the first read is made at once, the next every 5 minutes. The reads
	// end with the loop.
	bat.attach(tr)
	go func() { defer panics.Log(); reader.Run(updCtx) }()
	if logErr != nil {
		tr.Balloon(appTitle, control.LogFailedText(logErr))
	}
	if parsed.updatedFrom != "" {
		logf("updated from %s to %s", parsed.updatedFrom, version)
		if exe != "" {
			go func() { defer panics.Log(); removeOld(updCtx, exe+".old", logf) }()
		}
		tr.Balloon(appTitle, control.UpdatedText(version))
	}
	go func() { defer panics.Log(); scheduleChecks(updCtx, upd, logf) }()

	go func() {
		defer panics.Log()
		// Serve has stopped the loop and given back the locks before a
		// panic gets here.
		defer func() {
			if v := recover(); v != nil {
				crash(v)
			}
		}()
		defer close(served)
		serveErr = sup.Serve(context.Background())
	}()
	select {
	case <-served:
	case <-tr.Done():
		// The tray's window has ended without ctx: the Windows session
		// ended (OnEndSession has asked for the stop, and Windows may end
		// the process before it is done), or the window was closed from
		// outside. Either way Commander stops.
		if !sessionEnd.Load() {
			logf("the tray window was closed: stopping")
		}
		sup.Stop()
		<-served
	}
	// The window process sees its connection end and closes. This does not
	// wait for a window call that is still running.
	win.stop()
	// The device modules stop: the DisplayPad is closed and its buttons
	// let go of their keys.
	reg.Stop(module.StopWait)
	// The plugins get their input closed, and are killed when they do not
	// end within plugin.Grace.
	plugins.Close()
	// Serve has given back the locks by now, so for a moment another
	// Commander or kb7screen run can take the keyboard while this icon is
	// still in the notification area. That is harmless: this one no longer
	// touches the keyboard and only removes its icon.
	updCancel()
	upd.waitSwap()
	cancel()
	<-tr.Done()

	// An installed update starts the new Commander now that the locks are
	// free and the icon is gone.
	if restart := upd.pendingRestart(); restart != nil {
		logf("starting the new Commander")
		if err := restart(); err != nil {
			logf("restart after the update: %v", err)
		}
	}

	if sessionEnd.Load() {
		logf("stopped for the end of the Windows session; if the session went on, start Commander again")
	}
	if serveErr != nil {
		logf("Commander ends: %v", serveErr)
		return 1
	}
	logf("Commander ends")
	return 0
}

// setupMain is commander.exe --setup, which the installer runs hidden and
// waits for: it writes the settings and the Run value as sa says, logs what
// it did and returns the exit code, 0 when every step worked. sa is nil when
// the arguments were not usable. It shows nothing.
func setupMain(args []string, exe, portable string, installedErr error, sa *setupArgs) int {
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
	takeOverAtSetup(*sa, exe, portable, logf)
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
