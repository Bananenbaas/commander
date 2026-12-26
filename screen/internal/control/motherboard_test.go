// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	boardmodule "github.com/Bananenbaas/commander/screen/internal/modules/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

type boardRig struct {
	mu      sync.Mutex
	absent  bool
	fail    error
	fusion  bool
	hidden  bool
	unknown error
	sent    []*gigabyte.Fake
	folder  func(string) bool
}

func (r *boardRig) set(f func()) { r.mu.Lock(); f(); r.mu.Unlock() }

func (r *boardRig) opened() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.sent) }

func boardService(t *testing.T, r *boardRig, off ...string) (*Service, *module.Registry) {
	t.Helper()
	d := (&fake{}).deps(writeFolder(t))
	reg, err := module.NewRegistry(module.For([]module.Module{boardmodule.Module{
		Present: func() (bool, error) { r.mu.Lock(); defer r.mu.Unlock(); return !r.absent, nil },
		Open: func() (gigabyte.Device, error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.fail != nil {
				return nil, r.fail
			}
			f := &gigabyte.Fake{Answer: gigabyte.ExampleAnswer()}
			r.sent = append(r.sent, f)
			return f, nil
		},
		Shown: func([]string) (map[string]bool, error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			return map[string]bool{procs.RGBFusionApp: r.fusion}, nil
		},
	}}, module.PC{Board: "X570 AORUS MASTER"}), module.Settings{Off: off}, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.Modules, d.IsFolder = reg, r.folder
	s := newService(t, d)
	reg.Start(context.Background(), func(in module.Info) module.Host {
		return module.Host{
			Dir: d.Dir, Logf: func(string, ...any) {},
			Running: func([]string) (map[string]bool, error) {
				r.mu.Lock()
				defer r.mu.Unlock()
				return map[string]bool{procs.RGBFusionApp: r.fusion || r.hidden}, r.unknown
			},
			Report: func(v any) { s.SetModuleState(in.ID, v) },
		}
	})
	t.Cleanup(func() { reg.Stop(5 * time.Second) })
	return s, reg
}

func boardOf(m map[string]any) (entry, page map[string]any) {
	for _, d := range m["devices"].([]any) {
		if e := d.(map[string]any); e["id"] == "motherboard" {
			entry = e
		}
	}
	page, _ = m["motherboard"].(map[string]any)
	return entry, page
}

func waitBoard(t *testing.T, s *Service, ok func(entry map[string]any) bool) (entry, page map[string]any) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		entry, page = boardOf(call(t, s, "state", ""))
		if entry != nil && ok(entry) {
			return entry, page
		}
		if time.Now().After(end) {
			t.Fatalf("the state stays %v, %v", entry, page)
		}
	}
}

func connected(e map[string]any) bool { return e["connected"] == true }

func held(e map[string]any) bool { return e["held"] == true }

const savePCIe = `{"zones":[{"id":"pcie","effect":"color","color":"#ff0000","brightness":80,"speed":3}]}`

func boardFile(t *testing.T, s *Service) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.d.Dir, "devices", "motherboard", "settings.toml"))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestStateWithoutTheMotherboard(t *testing.T) {
	s, _ := boardService(t, &boardRig{}, "motherboard")
	m := call(t, s, "state", "")
	if e, p := boardOf(m); e != nil || p != nil {
		t.Errorf("switched off: %v, %v", e, p)
	}
	if _, there := m["motherboard"]; there {
		t.Error("the state names the motherboard while it is off")
	}
	if _, err := s.Handle(t.Context(), "saveMotherboard", []byte(savePCIe)); err == nil || !strings.Contains(err.Error(), "the X570 AORUS MASTER is not available") {
		t.Errorf("a save while it is off: %v", err)
	}
	if boardFile(t, s) != "" {
		t.Error("a refused save wrote the file")
	}
	s = newService(t, (&fake{}).deps(writeFolder(t)))
	if _, err := s.Handle(t.Context(), "saveMotherboard", []byte(savePCIe)); err == nil {
		t.Error("a Commander without modules saved")
	}
}

func TestMotherboardStateAtFirstUse(t *testing.T) {
	r := &boardRig{}
	s, _ := boardService(t, r)
	e, p := waitBoard(t, s, connected)
	if e["name"] != "X570 AORUS MASTER" || e["known"] != true || e["status"] != "connected" || e["tone"] != "ok" || e["held"] != nil {
		t.Errorf("entry %v", e)
	}
	zones := p["zones"].([]any)
	var labels []string
	for _, z := range zones {
		m := z.(map[string]any)
		labels = append(labels, m["label"].(string))
		if m["effect"] != "" || m["color"] != "#FFFFFF" || m["brightness"] != float64(100) || m["speed"] != float64(3) {
			t.Errorf("a zone never set: %v", m)
		}
	}
	if !slices.Equal(labels, []string{"Fans and strips (D_LED1, D_LED2)", "I/O cover", "PCIe lights", "Fans and strips (LED_C1, LED_C2)"}) {
		t.Errorf("labels %q", labels)
	}
	adjusts := p["adjusts"].(map[string]any)
	for effect, want := range map[string][2]bool{"color": {true, false}, "cycle": {true, true}, "breathing": {true, true}, "off": {false, false}} {
		if a := adjusts[effect].(map[string]any); len(adjusts) != 4 || a["brightness"] != want[0] || a["speed"] != want[1] {
			t.Errorf("%s: adjusts %v", effect, a)
		}
	}
	if r.opened() != 0 {
		t.Error("the controller was opened at first use")
	}
}

func TestSaveMotherboard(t *testing.T) {
	r := &boardRig{}
	s, _ := boardService(t, r)
	waitBoard(t, s, connected)
	res := call(t, s, "saveMotherboard", savePCIe)
	if res["ok"] != true || res["sent"] != true || res["connected"] != true || res["held"] != false {
		t.Fatalf("answer %v", res)
	}
	if r.opened() != 1 || len(r.sent[0].Sent) != 3 {
		t.Errorf("opened %d times", r.opened())
	}
	_, p := boardOf(call(t, s, "state", ""))
	z := p["zones"].([]any)[2].(map[string]any)
	if z["effect"] != "color" || z["color"] != "#FF0000" || z["brightness"] != float64(80) {
		t.Errorf("the saved zone: %v", z)
	}
	if first := p["zones"].([]any)[0].(map[string]any); first["effect"] != "" || strings.Contains(boardFile(t, s), "d_led") {
		t.Errorf("a zone never set was saved: %v", first)
	}
}

func TestSaveMotherboardOverAnotherChange(t *testing.T) {
	r := &boardRig{}
	s, _ := boardService(t, r)
	waitBoard(t, s, connected)
	call(t, s, "saveMotherboard", savePCIe)
	file := filepath.Join(s.d.Dir, "devices", "motherboard", "settings.toml")
	other := strings.Replace(boardFile(t, s), "#FF0000", "#00FF00", 1)
	if err := os.WriteFile(file, []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := call(t, s, "saveMotherboard", `{"zones":[{"id":"pcie","brightness":40}]}`); res["ok"] != true {
		t.Fatalf("answer %v", res)
	}
	if got, want := boardFile(t, s), strings.Replace(other, "brightness = 80", "brightness = 40", 1); got != want || got == other {
		t.Errorf("the file holds\n%s\nwant\n%s", got, want)
	}
}

func TestSaveMotherboardRefusesBadValues(t *testing.T) {
	r := &boardRig{}
	s, _ := boardService(t, r)
	waitBoard(t, s, connected)
	for name, c := range map[string][2]string{
		"unknown zone": {`"pcie"`, `"other"`},
		"effect":       {`"color",`, `"wave",`},
		"never set":    {`"color",`, `"",`},
		"color":        {"#ff0000", "red"},
		"brightness":   {`"brightness":80`, `"brightness":0`},
		"speed":        {`"speed":3`, `"speed":6`},
		"no zones":     {savePCIe, `{"zones":[]}`},
		"not JSON":     {savePCIe, `{`},
	} {
		if _, err := s.Handle(t.Context(), "saveMotherboard", []byte(strings.Replace(savePCIe, c[0], c[1], 1))); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
	if boardFile(t, s) != "" || r.opened() != 0 {
		t.Error("a refused save wrote or sent something")
	}
}

func TestSaveMotherboardWhileRGBFusionRuns(t *testing.T) {
	r := &boardRig{fusion: true}
	s, _ := boardService(t, r)
	e, p := waitBoard(t, s, held)
	if e["known"] != true || e["connected"] != false || p["held"] != true {
		t.Errorf("first use with RGB Fusion running: %v, %v", e, p)
	}
	res := call(t, s, "saveMotherboard", savePCIe)
	if res["ok"] != false || res["refused"] != "held" || res["error"] != nil || boardFile(t, s) != "" {
		t.Errorf("answer %v, file %q", res, boardFile(t, s))
	}
	r.set(func() { r.fusion, r.unknown = false, errors.New("no list") })
	res = call(t, s, "saveMotherboard", savePCIe)
	if res["ok"] != false || res["error"] != "The reason is in the log." || boardFile(t, s) != "" {
		t.Errorf("programs unknown: %v", res)
	}
	if r.opened() != 0 {
		t.Error("the controller was opened")
	}
}

func TestTheStateSaysWhyASaveOfTheMotherboardWasRefused(t *testing.T) {
	r := &boardRig{}
	s, _ := boardService(t, r)
	waitBoard(t, s, connected)
	r.set(func() { r.fusion = true })
	if res := call(t, s, "saveMotherboard", savePCIe); res["ok"] != false || res["refused"] != "held" {
		t.Fatalf("answer %v", res)
	}
	if e, p := boardOf(call(t, s, "state", "")); !held(e) || p["held"] != true {
		t.Errorf("the state right after the refusal: %v, held %v", e, p["held"])
	}
	r.set(func() { r.fusion = false })
	if e, p := waitBoard(t, s, connected); held(e) || p["held"] == true {
		t.Errorf("after RGB Fusion closed: %v, held %v", e, p["held"])
	}
	if boardFile(t, s) != "" {
		t.Error("the refused save wrote the file")
	}
}

func TestSaveMotherboardWhileRGBFusionHasNoWindow(t *testing.T) {
	r := &boardRig{hidden: true}
	s, _ := boardService(t, r)
	if e, p := waitBoard(t, s, connected); e["held"] != nil || p["held"] == true {
		t.Errorf("RGB Fusion without a window: %v, %v", e, p)
	}
	if res := call(t, s, "saveMotherboard", savePCIe); res["ok"] != true || res["sent"] != true || r.opened() != 1 {
		t.Errorf("answer %v, opened %d times", res, r.opened())
	}
}

func TestSaveMotherboardThatDoesNotArrive(t *testing.T) {
	r := &boardRig{absent: true}
	s, _ := boardService(t, r)
	res := call(t, s, "saveMotherboard", savePCIe)
	if res["ok"] != true || res["sent"] != false || res["connected"] != false || boardFile(t, s) == "" {
		t.Errorf("not connected: %v", res)
	}
	waitBoard(t, s, func(e map[string]any) bool { return e["known"] == true && e["status"] == "not connected" })

	r = &boardRig{fail: errors.New("in use")}
	s, _ = boardService(t, r)
	waitBoard(t, s, connected)
	res = call(t, s, "saveMotherboard", savePCIe)
	if res["ok"] != true || res["sent"] != false || res["connected"] != false || boardFile(t, s) == "" {
		t.Errorf("a failed send: %v", res)
	}
}

func TestSaveMotherboardOverADamagedFile(t *testing.T) {
	const hand = "x = 1\n"
	r := &boardRig{}
	s, _ := boardService(t, r)
	file := filepath.Join(s.d.Dir, "devices", "motherboard", "settings.toml")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(hand), 0o644); err != nil {
		t.Fatal(err)
	}
	_, p := waitBoard(t, s, connected)
	if msg := p["loadError"].(string); !strings.HasPrefix(msg, "devices/motherboard/settings.toml: ") || len(p["zones"].([]any)) != 4 {
		t.Errorf("page %v", p)
	}
	res := call(t, s, "saveMotherboard", savePCIe)
	if msg, _ := res["error"].(string); res["ok"] != false || !strings.HasPrefix(msg, "devices/motherboard/settings.toml has an error, fix it first: ") {
		t.Errorf("answer %v", res)
	}
	if boardFile(t, s) != hand || r.opened() != 0 {
		t.Error("the file changed or something was sent")
	}
}

func TestSaveMotherboardThatCannotBeWritten(t *testing.T) {
	was := saveMotherboard
	t.Cleanup(func() { saveMotherboard = was })
	saveMotherboard = func(string, string, []layout.BoardZone) (store.Result, error) {
		return store.Result{}, errors.New("disk full")
	}
	r := &boardRig{}
	s, _ := boardService(t, r)
	waitBoard(t, s, connected)
	res := call(t, s, "saveMotherboard", savePCIe)
	if res["ok"] != false || res["error"] != "The reason is in the log." || r.opened() != 0 {
		t.Errorf("answer %v, opened %d times", res, r.opened())
	}
}

func TestARenamedMotherboard(t *testing.T) {
	s, _ := boardService(t, &boardRig{})
	waitBoard(t, s, connected)
	call(t, s, "renameDevice", `{"id":"motherboard","name":"My board"}`)
	if e, _ := boardOf(call(t, s, "state", "")); e["name"] != "My board" || e["renamed"] != true {
		t.Errorf("entry %v", e)
	}
	call(t, s, "setDevice", `{"id":"motherboard","on":false}`)
	if _, err := s.Handle(t.Context(), "saveMotherboard", []byte(savePCIe)); err == nil || !strings.Contains(err.Error(), "My board is not available") {
		t.Errorf("off: %v", err)
	}
}
