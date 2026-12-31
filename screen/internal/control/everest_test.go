// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/everest"
	"github.com/Bananenbaas/commander/screen/internal/module"
	mountain "github.com/Bananenbaas/commander/screen/internal/modules/everest"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

type fakeMax struct {
	last   []byte
	lights atomic.Int32
}

func (f *fakeMax) Write(b []byte) error {
	f.last = b
	if b[1] == 0x14 {
		f.lights.Add(1)
	}
	return nil
}
func (f *fakeMax) Read(d time.Duration) ([]byte, error) {
	if f.last == nil {
		time.Sleep(d)
		return nil, everest.ErrTimeout
	}
	b := f.last
	f.last = nil
	if b[1] == 0x11 {
		b[5] = 2
	}
	return b, nil
}
func (f *fakeMax) Close() error { return nil }

func everestService(t *testing.T, dir, program string, held *atomic.Bool) (*Service, *module.Registry, *fakeMax) {
	t.Helper()
	d := (&fake{}).deps(dir)
	d.IsFolder = func(string) bool { return false }
	f := &fakeMax{}
	reg, err := module.NewRegistry(module.For([]module.Module{mountain.Module{Open: func() (everest.Transport, error) { return f, nil }}}, module.PC{}), module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.Logf = t.Logf
	d.Modules = reg
	s := newService(t, d)
	reg.Start(context.Background(), func(in module.Info) module.Host {
		return module.Host{
			Dir: d.Dir, Logf: t.Logf,
			Report: func(v any) { s.SetModuleState(in.ID, v) },
			Running: func([]string) (map[string]bool, error) {
				return map[string]bool{procs.BaseCamp[0]: held.Load(), program: program != ""}, nil
			},
		}
	})
	t.Cleanup(func() { reg.Stop(5 * time.Second) })
	return s, reg, f
}

func connectedEverest(t *testing.T, s *Service) map[string]any {
	t.Helper()
	var page map[string]any
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond * 10) {
		page, _ = call(t, s, "state", "")["everest"].(map[string]any)
		if page["connected"] == true {
			break
		}
	}
	return page
}

func TestEverestLegacyGame(t *testing.T) {
	dir := filesFolder(t, map[string]string{
		"kb7-0.toml": "profile = 0\n",
		"kb7-1.toml": "profile = 1\nswitch_when_running = 'Elite.exe'\n",
	})
	s, _, f := everestService(t, dir, "Elite.exe", &atomic.Bool{})
	connectedEverest(t, s)
	state := call(t, s, "state", "")
	id := state["games"].([]any)[0].(map[string]any)["id"].(string)
	args := argsOf(t, map[string]any{"profile": id, "lighting": map[string]any{"effect": "off"}})
	got := call(t, s, "saveEverest", args)
	if got["ok"] != true || got["sent"] != true || f.lights.Load() != 1 {
		t.Fatalf("%s: %v, %d reports", id, got, f.lights.Load())
	}
	state = call(t, s, "state", "")
	id = state["games"].([]any)[0].(map[string]any)["id"].(string)
	page := state["everest"].(map[string]any)
	if page["active"] != id || page["profiles"].(map[string]any)[id] == nil {
		t.Fatalf("game %s, active %v, profiles %v", id, page["active"], page["profiles"])
	}
}

func TestEverestLighting(t *testing.T) {
	var held atomic.Bool
	s, reg, f := everestService(t, writeFolder(t), "", &held)
	page := connectedEverest(t, s)
	if page["dock"] != "left" || page["numpad"] != "none" || page["active"] != "desktop" || len(page["adjusts"].(map[string]any)) != 8 || f.lights.Load() != 0 {
		t.Fatal(page)
	}
	const args = `{"profile":"desktop","lighting":{"effect":"color","color":"#12ab34","brightness":70}}`
	res := call(t, s, "saveEverest", args)
	if res["ok"] != true || res["sent"] != true || f.lights.Load() != 1 {
		t.Fatal(res)
	}
	page = call(t, s, "state", "")["everest"].(map[string]any)
	if page["profiles"].(map[string]any)["desktop"] == nil {
		t.Fatal(page)
	}
	if lead := everestLead("Mountain Everest Max", module.EverestStatus{Connected: true, Dock: "left", Numpad: "none"}); lead != "Mountain Everest Max · media dock on the left · number pad not attached" {
		t.Fatal(lead)
	}
	const inactive = `{"profile":"profiles/sc.toml","lighting":{"effect":"off"}}`
	if got := call(t, s, "saveEverest", inactive); got["sent"] != false || got["ok"] != true || f.lights.Load() != 1 {
		t.Fatal(got)
	}
	if _, err := s.Handle(context.Background(), "saveEverest", []byte(`{"profile":"desktop","lighting":{"effect":"off","write":1}}`)); err == nil {
		t.Error("accepted an unknown field")
	}
	if _, err := s.Handle(context.Background(), "saveEverest", []byte(`{"profile":"../outside","lighting":null}`)); err == nil {
		t.Error("accepted an unknown profile")
	}
	if got := call(t, s, "saveEverest", args); got["sent"] != false || f.lights.Load() != 1 {
		t.Fatalf("sent the same report twice: %v", got)
	}
	held.Store(true)
	const remove = `{"profile":"desktop","lighting":null}`
	if got := call(t, s, "saveEverest", remove); got["refused"] != "held" {
		t.Fatal(got)
	}
	held.Store(false)
	if got := call(t, s, "saveEverest", remove); got["ok"] != true || got["sent"] != false {
		t.Fatal(got)
	}
	if err := reg.SetOn("everest", false, module.StopWait); err != nil {
		t.Fatal(err)
	}
	if call(t, s, "state", "")["everest"] != nil {
		t.Fatal("still on")
	}
}
