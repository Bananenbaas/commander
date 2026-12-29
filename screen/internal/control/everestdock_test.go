// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/everest"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	mountain "github.com/Bananenbaas/commander/screen/internal/modules/everest"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

type fakeDial struct {
	mu       sync.Mutex
	state    [65]byte
	queue    [][]byte
	settings int
}

func (f *fakeDial) Write(b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b[1] != 0x11 || b[2] != 0x14 {
		return nil
	}
	if b[4] == 0 {
		f.queue = append(f.queue, bytes.Clone(f.state[:]))
		return nil
	}
	f.settings++
	copy(f.state[:], b)
	f.queue = append(f.queue, bytes.Clone(b))
	f.state[4] = 0
	return nil
}

func (f *fakeDial) Read(d time.Duration) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queue) == 0 {
		return nil, everest.ErrTimeout
	}
	b := f.queue[0]
	f.queue = f.queue[1:]
	return b, nil
}

func (f *fakeDial) Close() error { return nil }

func (f *fakeDial) attach(side byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state[5] = side
}

func (f *fakeDial) written() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.settings
}

func dockPage(t *testing.T, s *Service, ready func(map[string]any) bool) map[string]any {
	t.Helper()
	var page map[string]any
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		page, _ = call(t, s, "state", "")["everest"].(map[string]any)
		if page != nil && ready(page) {
			return page
		}
	}
	t.Fatalf("the state stays %v", page)
	return nil
}

func dockArgs(t *testing.T, d layout.EverestDock) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"settings": d})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEverestDockSettings(t *testing.T) {
	d := (&fake{}).deps(writeFolder(t))
	d.IsFolder = func(string) bool { return false }
	d.Logf = t.Logf
	f := &fakeDial{}
	copy(f.state[1:], []byte{0x11, 0x14, 0, 0, 2, 0xbf, 0, 0xf0, 0xcc, 0x20, 0x01, 30, 0, 30, 0, 1, 2})
	var held atomic.Bool
	reg, err := module.NewRegistry([]module.Module{mountain.Module{Open: func() (everest.Transport, error) { return f, nil }}}, module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.Modules = reg
	s := newService(t, d)
	reg.Start(context.Background(), func(in module.Info) module.Host {
		return module.Host{
			Dir: d.Dir, Logf: t.Logf,
			Report:  func(v any) { s.SetModuleState(in.ID, v) },
			Running: func([]string) (map[string]bool, error) { return map[string]bool{procs.BaseCamp[0]: held.Load()}, nil },
		}
	})
	t.Cleanup(func() { reg.Stop(5 * time.Second) })

	page := dockPage(t, s, func(p map[string]any) bool { return p["dock"] == "left" })
	dock := page["dockSettings"].(map[string]any)
	if dock["saved"] != false || dock["menuColor"] != "#F0CC20" || dock["clock"] != "digital" || dock["screensaverShows"] != "picture" || dock["menus"].(map[string]any)["pcInfo"] != true {
		t.Fatal(dock)
	}
	choices := page["dockChoices"].(map[string]any)
	if len(choices["shows"].([]any)) != 11 || len(choices["clocks"].([]any)) != 2 || choices["minSeconds"] != 5.0 || choices["maxSeconds"] != 3600.0 {
		t.Fatal(choices)
	}

	want := layout.EverestDockDefault()
	want.MenuColor, want.Clock, want.Menus.Profile = "#00aaff", "analog", false
	held.Store(true)
	if got := call(t, s, "saveEverestDock", dockArgs(t, want)); got["refused"] != "held" {
		t.Fatal(got)
	}
	if got, err := layout.LoadEverestDock(d.Dir); got != nil || err != nil {
		t.Fatal(got, err)
	}
	held.Store(false)
	if got := call(t, s, "saveEverestDock", dockArgs(t, want)); got["ok"] != true || got["sent"] != true || got["connected"] != true || f.written() != 1 {
		t.Fatal(got, f.written())
	}
	page = dockPage(t, s, func(map[string]any) bool { return true })
	dock = page["dockSettings"].(map[string]any)
	if dock["saved"] != true || dock["menuColor"] != "#00AAFF" || dock["clock"] != "analog" || dock["menus"].(map[string]any)["profile"] != false {
		t.Fatal(dock)
	}
	if got := call(t, s, "saveEverestDock", dockArgs(t, want)); got["sent"] != true || f.written() != 1 {
		t.Fatal(got, f.written())
	}

	f.attach(0)
	want.ScreenOff = true
	if got := call(t, s, "saveEverestDock", dockArgs(t, want)); got["ok"] != true || got["sent"] != false || got["connected"] != true || f.written() != 1 {
		t.Fatal(got, f.written())
	}
	f.attach(1)
	dockPage(t, s, func(p map[string]any) bool { return p["dock"] == "right" })
	for end := time.Now().Add(3 * time.Second); f.written() != 2 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if f.written() != 2 {
		t.Fatal(f.written())
	}

	want.ScreenOffAfter = 4
	for _, args := range []string{
		dockArgs(t, want), `{}`, `{"settings":null}`, `{"settings":{}}`, `{"settings":{"round":true}}`, `{"other":1}`, dockArgs(t, layout.EverestDockDefault()) + "{}",
	} {
		if _, err := s.Handle(context.Background(), "saveEverestDock", []byte(args)); err == nil {
			t.Errorf("accepted %s", args)
		}
	}
	path := folder.Path(d.Dir, layout.EverestSettingsFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[dock]\nclock = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := call(t, s, "saveEverestDock", dockArgs(t, layout.EverestDockDefault())); got["ok"] != false || got["error"] == "" {
		t.Fatal(got)
	}
	if page := call(t, s, "state", "")["everest"].(map[string]any); page["loadError"] == "" {
		t.Fatal(page)
	}
}
