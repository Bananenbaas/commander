// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/tray"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const (
	wholeStartEnv = "COMMANDER_WHOLE_START"
	builtInID     = "built-in"
)

var errStandIn = errors.New("a stand-in")

type reached struct {
	mu   sync.Mutex
	what map[string]int
}

func (r *reached) note(what string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.what == nil {
		r.what = map[string]int{}
	}
	r.what[what]++
}

func (r *reached) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Sorted(maps.Keys(r.what))
}

type builtInModule struct{ r *reached }

func (m builtInModule) Info() module.Info {
	m.r.note("a built-in module is listed")
	return module.Info{ID: builtInID, Name: "Built in"}
}

func (m builtInModule) Identify([]device.HIDCollection) []module.Model { return nil }

func (m builtInModule) Start(context.Context, module.Host) (module.Instance, error) {
	m.r.note("a built-in module is started")
	return nil, errStandIn
}

type standInWeb struct{ r *reached }

func (w standInWeb) RoundTrip(req *http.Request) (*http.Response, error) {
	w.r.note("the internet: " + req.URL.Host)
	return nil, errStandIn
}

type standInTray struct {
	mu     sync.Mutex
	tip    string
	said   []string
	done   chan struct{}
	o      tray.Options
	begins chan struct{}
}

func (s *standInTray) run(ctx context.Context, o tray.Options) (trayIcon, error) {
	s.o, s.tip = o, o.Tip
	context.AfterFunc(ctx, func() { close(s.done) })
	close(s.begins)
	return s, nil
}

func (s *standInTray) SetTip(tip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tip = tip
}

func (s *standInTray) BalloonAction(title, text string, _ func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.said = append(s.said, title+": "+text)
}

func (s *standInTray) Balloon(title, text string) { s.BalloonAction(title, text, nil) }
func (s *standInTray) SetFailed(bool)             {}
func (s *standInTray) SetAlert(bool)              {}
func (s *standInTray) SetSecond([]byte, string)   {}
func (s *standInTray) SetMain([]byte)             {}
func (s *standInTray) Done() <-chan struct{}      { return s.done }

func (s *standInTray) shown() (tip string, said []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tip, slices.Clone(s.said)
}

func (s *standInTray) labels() (out []string) {
	for _, it := range s.o.Items {
		if it.Separator || it.Visible != nil && !it.Visible() {
			continue
		}
		label := it.Label
		if it.LabelFunc != nil {
			label = it.LabelFunc()
		}
		if it.Checked != nil && it.Checked() {
			label += " (on)"
		}
		out = append(out, label)
	}
	return out
}

func standIns(r *reached, icon *standInTray, prefix string) outside {
	return outside{
		tray: icon.run,
		own: func(exe string, files updateFiles, logf func(string, ...any)) *ownProgram {
			r.note("the files of an update")
			return newOwnProgram(exe, files, logf)
		},
		appsList: func(string, string) (bool, error) { r.note("the apps list"); return false, errStandIn },
		startup: startup{
			enabled: func(string) (bool, error) { r.note("Start with Windows is read"); return true, nil },
			enable:  func(string, string) error { r.note("Start with Windows is switched on"); return nil },
			disable: func() error { r.note("Start with Windows is switched off"); return nil },
		},
		services: func(_ string, d *control.Deps) {
			d.ServiceState = func(string) (winsvc.State, error) {
				r.note("a service is read")
				return winsvc.State{Installed: true, Running: true, Start: winsvc.StartAuto}, nil
			}
			d.SwitchService = func(string, bool) error { r.note("a service is switched"); return errStandIn }
		},
		web:     standInWeb{r},
		board:   func() (string, error) { r.note("the motherboard"); return "", errStandIn },
		modules: []module.Module{builtInModule{r}},
		guests: func(o *guestdevices.Options) {
			o.Program = func() (string, string, bool) { return "", "", false }
			o.Plugged = func([]uint16) ([]device.Plugged, error) { r.note("USB is listed"); return nil, nil }
		},
		kb7: func(o *supervisor.Options) {
			r.note("the KB7")
			o.UserLock = func() (func() error, error) { return runlock.AcquireUserAs(prefix + "user") }
			o.Loop = func(ctx context.Context, _ *layout.Config, _ *run.Resume, _ func(run.Status)) error {
				<-ctx.Done()
				return nil
			}
			o.Apply = func(context.Context, *layout.Config, bool) (string, error) { return "", errStandIn }
			o.Defaults = func(context.Context, supervisor.DefaultsJob, bool) (string, bool, error) {
				return "", false, errStandIn
			}
			o.Positions = func(string) (int, error) { return 0, errors.Join(errStandIn, defaults.ErrNone) }
		},
		switching: prefix + "switching",
		ready:     prefix + "ready",
	}
}

type wholeStart struct {
	*testing.T
	dir, exe string
	r        *reached
	icon     *standInTray
	c        *commanderRun
	code     chan int
	boxes    *logLines
}

func portableFolderIn(t *testing.T) (dir, exe string) {
	t.Helper()
	dir = t.TempDir()
	exe = filepath.Join(dir, "commander.exe")
	write(t, exe, "MZ")
	if err := os.Mkdir(filepath.Join(dir, portableFolder), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, exe
}

func newWholeStart(t *testing.T, dir, exe string) *wholeStart {
	t.Helper()
	useSettings(t)
	useTestUninstallKey(t)
	beCommander(t, "v0.4.0-beta.2.2", "")
	w := &wholeStart{T: t, dir: dir, exe: exe, r: &reached{}, code: make(chan int, 1), boxes: &logLines{}}
	w.icon = &standInTray{done: make(chan struct{}), begins: make(chan struct{})}
	box := messageBox
	messageBox = func(text string, _ uint32) { w.boxes.logf("%s", text) }
	t.Cleanup(func() { messageBox = box; appdata.SetPortable("") })
	w.c = &commanderRun{self: func() (string, error) { return exe, nil }, out: standIns(w.r, w.icon, testObjectName(t)+"-")}
	return w
}

func beginWholeStart(t *testing.T, dir, exe string, args ...string) *wholeStart {
	t.Helper()
	w := newWholeStart(t, dir, exe)
	go func() { w.code <- commander(w.c, args) }()
	select {
	case <-w.icon.begins:
	case code := <-w.code:
		t.Fatalf("it ended with %d before its icon came: %q\n%s", code, w.boxes.with(""), w.log())
	case <-time.After(30 * time.Second):
		t.Fatalf("no icon within 30 s\n%s", w.log())
	}
	return w
}

func (w *wholeStart) log() string {
	said, _ := os.ReadFile(filepath.Join(w.dir, portableFolder, portableOwn, "commander.log"))
	return string(said)
}

func (w *wholeStart) asks(name, args string) string {
	got, err := w.c.svc.Handle(context.Background(), name, json.RawMessage(args))
	if err != nil {
		return "error: " + err.Error()
	}
	text, err := json.Marshal(got)
	if err != nil {
		w.Fatal(err)
	}
	return string(text)
}

func (w *wholeStart) clicks(label string) {
	w.Helper()
	for _, it := range w.icon.o.Items {
		if it.Label == label {
			it.OnClick()
			return
		}
	}
	w.Fatalf("the menu has no %q", label)
}

func (w *wholeStart) usesEverything() map[string]string {
	w.Helper()
	answers := map[string]string{}
	ask := func(name, args string) { answers[strings.TrimSpace(name+" "+args)] = w.asks(name, args) }
	for _, name := range []string{
		"state", "settings", "update", "checkUpdate", "installUpdate", "fetchFile", "pluginUpdates", "checkPluginUpdates", "plugins",
		"mouse", "restoreMouseDefaults", "defaults", "restoreDefaults", "putProfilesBack", "keepAsIs", "saveDefaultsAgain", "saveToKB7",
		"mixer", "checkDeviceUpdate", "keptGameProfiles",
	} {
		ask(name, "null")
	}
	ask("factoryReset", `{"device":"kb7","confirm":"RESET"}`)
	ask("installPlugin", `{"id":"weather","version":"v1.0.0"}`)
	for _, change := range []string{
		`{"startWithWindows":true}`, `{"startWithWindows":false}`, `{"checkUpdates":true}`, `{"autoPlugins":true}`,
		`{"checkDeviceUpdates":true}`, `{"follow":"kb7"}`, `{"theme":"dark"}`,
	} {
		ask("saveSettings", change)
	}
	for _, id := range []string{"kb7", "g703", "displaypad", "everest", "motherboard", builtInID} {
		ask("service", `{"device":"`+id+`"}`)
		ask("switchService", `{"device":"`+id+`","on":false}`)
		ask("setDevice", `{"id":"`+id+`","on":false}`)
		ask("setDevice", `{"id":"`+id+`","on":true}`)
		for _, save := range []string{"saveMouse", "saveDisplayPad", "saveEverest", "saveEverestDock", "saveMotherboard", "saveUnitLighting"} {
			ask(save, `{"device":"`+id+`"}`)
		}
	}
	for _, label := range []string{"Reload configuration", "Start with Windows", "Check for updates automatically", "Check for updates automatically", "Check now"} {
		w.clicks(label)
	}
	w.icon.o.OnDeviceChange()
	w.icon.o.OnSuspend()
	w.icon.o.OnResume()
	autoCheck(w.Context(), w.c.upd, w.c.logf)
	w.c.deviceUpdates.Seen(0x0141)
	answers["the updates of the KB7"] = fmt.Sprint(w.c.deviceUpdates.Check(w.Context(), true, time.Now()))
	answers["the plugins by themselves"] = fmt.Sprint(w.c.plugins.CheckPluginUpdates(w.Context()))
	return answers
}

func (w *wholeStart) quits() {
	w.Helper()
	w.clicks("Quit")
	select {
	case code := <-w.code:
		if code != 0 {
			w.Errorf("it ended with %d\n%s", code, w.log())
		}
	case <-time.After(30 * time.Second):
		w.Fatalf("it didn't end within 30 s\n%s", w.log())
	}
}

func (w *wholeStart) wroteOnlyBesideItself() {
	w.Helper()
	for _, env := range []string{"APPDATA", "LOCALAPPDATA"} {
		err := filepath.WalkDir(os.Getenv(env), func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				w.Errorf("%s has %s", env, path)
			}
			return err
		})
		if err != nil {
			w.Error(err)
		}
	}
}

func isLoaded(dll string) bool {
	name, err := windows.UTF16PtrFromString(dll)
	if err != nil {
		return false
	}
	var h windows.Handle
	return windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, name, &h) == nil && h != 0
}

func loadedLibraries() (out []string) {
	for _, dll := range []string{"hid.dll", "setupapi.dll", "mmdevapi.dll"} {
		if isLoaded(dll) {
			out = append(out, dll)
		}
	}
	return out
}

func inItsOwnProcess(t *testing.T) (isChild bool) {
	t.Helper()
	if os.Getenv(wholeStartEnv) == t.Name() {
		return true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), wholeStartEnv+"="+t.Name())
	said, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("%v\n%s", err, said)
	} else {
		t.Logf("%s", said)
	}
	return false
}
