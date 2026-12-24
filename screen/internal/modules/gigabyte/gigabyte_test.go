// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	board "github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

const product = "X570 AORUS MASTER"

type rig struct {
	mu      sync.Mutex
	devices []*board.Fake
	fusion  bool
	hidden  bool
	last    any
	log     []string
}

func (r *rig) module() Module {
	return Module{
		Open: func() (board.Device, error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			f := &board.Fake{Answer: board.ExampleAnswer()}
			r.devices = append(r.devices, f)
			return f, nil
		},
		Present: func() (bool, error) { return true, nil },
		Shown: func([]string) (map[string]bool, error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			return map[string]bool{procs.RGBFusionApp: r.fusion}, nil
		},
	}
}

func (r *rig) host(dir string) func(module.Info) module.Host {
	return func(module.Info) module.Host {
		return module.Host{
			Dir: dir,
			Logf: func(f string, _ ...any) {
				r.mu.Lock()
				defer r.mu.Unlock()
				r.log = append(r.log, f)
			},
			Running: func([]string) (map[string]bool, error) {
				r.mu.Lock()
				defer r.mu.Unlock()
				return map[string]bool{procs.RGBFusionApp: r.fusion || r.hidden}, nil
			},
			Report: func(v any) {
				r.mu.Lock()
				defer r.mu.Unlock()
				r.last = v
			},
		}
	}
}

func (r *rig) opened() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.devices) }

func (r *rig) status() any { r.mu.Lock(); defer r.mu.Unlock(); return r.last }

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("not within 5 s: %s", what)
		}
	}
}

func start(t *testing.T, r *rig, dir string, set module.Settings) *module.Registry {
	t.Helper()
	reg, err := module.NewRegistry(module.For([]module.Module{r.module()}, module.PC{Board: product}), set, nil)
	if err != nil {
		t.Fatal(err)
	}
	reg.Start(context.Background(), r.host(dir))
	t.Cleanup(func() { reg.Stop(5 * time.Second) })
	return reg
}

func save(t *testing.T, dir string, zones ...layout.BoardZone) {
	t.Helper()
	if _, err := store.SaveMotherboard(dir, product, zones); err != nil {
		t.Fatal(err)
	}
}

var pcie = layout.BoardZone{ID: "pcie", Effect: "color", Color: "#FF0000", Brightness: 100, Speed: 3}

func TestInfoComesFromTheTable(t *testing.T) {
	m, ok := (Module{}).Here(module.PC{Board: product + " "})
	if !ok {
		t.Fatal("not there on its board")
	}
	in := m.Info()
	if in.ID != "motherboard" || in.Name != product || in.Lead != "Gigabyte X570 AORUS MASTER · motherboard" || in.Places != 0 ||
		in.Vendor.Name != "RGB Fusion" || !slices.Equal(in.Vendor.Processes, procs.RGBFusion) {
		t.Errorf("Info = %+v", in)
	}
	for _, other := range []string{"", "B550 AORUS MASTER"} {
		if _, ok := (Module{}).Here(module.PC{Board: other}); ok {
			t.Errorf("there on %q", other)
		}
	}
}

func TestIdentify(t *testing.T) {
	c := device.HIDCollection{
		Vendor: 0x048d, Product: 0x8297, UsagePage: 0xff89, Usage: 0xcc, FeatureLen: 64,
		Caps: []device.HIDCap{{Kind: device.FeatureReport, ReportID: 0xcc, Button: true}},
	}
	if got := (Module{}).Identify([]device.HIDCollection{c}); len(got) != 1 {
		t.Errorf("the controller: %+v", got)
	}
	c.Usage = 0x10
	if got := (Module{}).Identify([]device.HIDCollection{c}); len(got) != 0 {
		t.Errorf("its other collection: %+v", got)
	}
}

func TestEveryEffectOfTheFileIsKnown(t *testing.T) {
	var names []string
	for _, e := range board.Effects() {
		names = append(names, string(e))
	}
	if !slices.Equal(names, layout.MotherboardEffects) {
		t.Errorf("the controller has %v, the file %v", names, layout.MotherboardEffects)
	}
	if board.MaxSpeed != 5 || board.MaxBrightness != 100 {
		t.Error("the limits differ from the file's")
	}
}

func TestStartSendsAndStopEnds(t *testing.T) {
	r, dir := &rig{}, t.TempDir()
	save(t, dir, pcie)
	reg := start(t, r, dir, module.Settings{})
	until(t, "the lighting is sent", func() bool { return r.status() == board.Status{Present: true, Connected: true} })
	if r.opened() != 1 || len(r.devices[0].Sent) != 3 {
		t.Fatalf("opened %d times", r.opened())
	}
	reg.Resumed()
	until(t, "sent after resume", func() bool { return r.opened() == 2 })
	if err := reg.SetOn(ID, false, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if r.status() != (board.Status{}) {
		t.Errorf("reported %+v after the stop", r.status())
	}
	n := r.opened()
	reg.Resumed()
	reg.DevicesChanged()
	reg.ReloadAll()
	time.Sleep(50 * time.Millisecond)
	if r.opened() != n {
		t.Error("opened after it was switched off")
	}
	if err := reg.SetOn(ID, true, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	until(t, "sent when it is switched on", func() bool { return r.opened() == n+1 })
}

func TestOffNeverOpens(t *testing.T) {
	r, dir := &rig{}, t.TempDir()
	save(t, dir, pcie)
	reg := start(t, r, dir, module.Settings{Off: []string{"motherboard"}})
	reg.Resumed()
	time.Sleep(50 * time.Millisecond)
	if r.opened() != 0 || r.status() != nil {
		t.Errorf("off: opened %d times, reported %+v", r.opened(), r.status())
	}
}

func TestNothingAtTheStartWhileRGBFusionRuns(t *testing.T) {
	r, dir := &rig{fusion: true}, t.TempDir()
	save(t, dir, pcie)
	start(t, r, dir, module.Settings{})
	until(t, "it is left to RGB Fusion", func() bool { return r.status() == board.Status{Present: true, Held: true} })
	if r.opened() != 0 {
		t.Error("the controller was opened")
	}
}

func TestSentAtTheStartWhileRGBFusionHasNoWindow(t *testing.T) {
	r, dir := &rig{hidden: true}, t.TempDir()
	save(t, dir, pcie)
	start(t, r, dir, module.Settings{})
	until(t, "the lighting is sent", func() bool { return r.status() == board.Status{Present: true, Connected: true} })
	if r.opened() != 1 {
		t.Errorf("opened %d times", r.opened())
	}
}

func TestLoaderSkipsWhatTheBoardDoesNotHave(t *testing.T) {
	dir := t.TempDir()
	later := pcie
	later.ID = "later_zone"
	save(t, dir, later, pcie)
	if _, err := store.SaveMotherboard(dir, "Other board", []layout.BoardZone{{ID: "d_led", Effect: "off", Color: "#000000", Brightness: 1, Speed: 1}}); err != nil {
		t.Fatal(err)
	}
	m, _ := board.ModelOf(product)
	var log []string
	load := loader(dir, m, func(f string, _ ...any) { log = append(log, f) })
	for range 3 {
		looks, err := load()
		if err != nil || len(looks) != 1 || looks[0].Zone.ID != "pcie" || looks[0].Look != (board.Look{Effect: board.EffectColor, Color: board.Color{R: 255}, Brightness: 100, Speed: 3}) {
			t.Fatalf("%+v, %v", looks, err)
		}
	}
	if len(log) != 1 {
		t.Errorf("logged %d times", len(log))
	}
	file := folder.Path(dir, layout.MotherboardSettingsFile)
	if err := os.WriteFile(filepath.Clean(file), []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := load(); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Errorf("a damaged file: %v", err)
	}
}
