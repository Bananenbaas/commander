// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/everest"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	padmodule "github.com/Bananenbaas/commander/screen/internal/modules/displaypad"
	maxmodule "github.com/Bananenbaas/commander/screen/internal/modules/everest"
	boardmodule "github.com/Bananenbaas/commander/screen/internal/modules/gigabyte"
	kb7module "github.com/Bananenbaas/commander/screen/internal/modules/kb7"
	mousemodule "github.com/Bananenbaas/commander/screen/internal/modules/logitech"
	"github.com/Bananenbaas/commander/screen/internal/mouse/mousetest"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

const (
	cometID   = "acme-comet"
	slabID    = "zenith-slab"
	scProfile = "profiles/sc.toml"
	cometSC   = "devices/acme-comet/profiles/sc.toml"
)

func dataDevice(id, kind string, zones ...string) layout.Unit {
	part := layout.UnitPart{Part: "lighting", V: 1, Scope: "profile", Effects: []layout.UnitEffect{{ID: "color", Colors: 1, Brightness: true}, {ID: "off"}}}
	for _, z := range zones {
		part.Zones = append(part.Zones, layout.UnitZone{ID: z, Label: "Part " + z})
	}
	maker, name, _ := strings.Cut(id, "-")
	return layout.Unit{ID: id, Maker: strings.ToUpper(maker), Name: strings.ToUpper(name), Kind: kind, Access: "write", Software: "Acme Studio", Parts: []layout.UnitPart{part}}
}

func acmeComet() layout.Unit  { return dataDevice(cometID, "mouse", "logo", "wheel") }
func zenithSlab() layout.Unit { return dataDevice(slabID, "keyboard", "keys") }

type pretendLink struct {
	mu    sync.Mutex
	first unit.Status
	see   func(unit.Status)
	sent  []string
}

func (l *pretendLink) Use(_ context.Context, see func(unit.Status)) error {
	l.mu.Lock()
	l.see = see
	first := l.first
	l.mu.Unlock()
	see(first)
	return nil
}

func (l *pretendLink) Apply(_ context.Context, rev int64, looks []layout.UnitLight) error {
	l.mu.Lock()
	l.sent = append(l.sent, fmt.Sprint(looks))
	see, read := l.see, l.first.Read
	l.mu.Unlock()
	see(unit.Status{Connected: true, Rev: rev, Read: read})
	return nil
}

func (l *pretendLink) Release(time.Duration) bool { return true }

func (l *pretendLink) got() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.sent, " ")
}

type unitRig struct {
	t    *testing.T
	s    *Service
	reg  *module.Registry
	devs *unit.Devices

	mu      sync.Mutex
	running map[string]bool
	lines   []string
}

func (r *unitRig) logf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, fmt.Sprintf(format, args...))
}

func (r *unitRig) runs(program string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running[program] = true
}

func (r *unitRig) logged(part string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Contains(strings.Join(r.lines, "\n"), part)
}

func modernFolder(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"profiles/desktop.toml": "[devices]\nkb7 = 0\n",
		scProfile:               "name = \"Star Citizen\"\nprogram = \"StarCitizen.exe\"\n",
		"profiles/elite.toml":   "name = \"Elite\"\nprogram = \"Elite.exe\"\norder = 2\n",
	}
	maps.Copy(files, extra)
	return filesFolder(t, files)
}

func unitService(t *testing.T, dir string, built ...module.Module) *unitRig {
	t.Helper()
	r := &unitRig{t: t, running: map[string]bool{}}
	reg, err := module.NewRegistry(module.For(built, module.PC{Board: "X570 AORUS MASTER"}), module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := (&fake{}).deps(dir)
	d.Modules, d.Logf = reg, r.logf
	d.PadReload = func() {}
	r.reg, r.s = reg, newService(t, d)
	r.devs = unit.New(unit.Host{
		Add:      reg.Add,
		Remember: func(u layout.Unit) error { _, err := store.RememberUnit(dir, u); return err },
		Logf:     r.logf,
	})
	reg.OnSwitch(r.s.ModulesChanged)
	reg.Start(context.Background(), func(in module.Info) module.Host {
		return module.Host{
			Dir: dir, Logf: r.logf,
			NewSteps: func() *run.Steps { return run.StartSteps(&action.Executor{}, r.logf) },
			Report:   func(v any) { r.s.SetModuleState(in.ID, v) },
			Running: func([]string) (map[string]bool, error) {
				r.mu.Lock()
				defer r.mu.Unlock()
				return maps.Clone(r.running), nil
			},
		}
	})
	t.Cleanup(func() { reg.Stop(5 * time.Second) })
	return r
}

func (r *unitRig) found(u layout.Unit, st unit.Status) *pretendLink {
	r.t.Helper()
	l := &pretendLink{first: st}
	if err := r.devs.Found(u, l); err != nil {
		r.t.Fatal(err)
	}
	if u.Shown() && r.reg.On(module.ID(u.ID)) {
		r.until("the device runs", func() bool {
			i, ok := r.reg.Instance(module.ID(u.ID)).(*unit.Instance)
			if !ok {
				return false
			}
			v := i.View()
			v.Status.Rev = 0
			return v.Status == st && (v.File != "") == (u.Access == "write" && (st.Connected || st.Held))
		})
	}
	return l
}

func (r *unitRig) until(what string, ok func() bool) {
	r.t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			r.t.Fatalf("still not: %s", what)
		}
	}
}

func (r *unitRig) entry(id string) map[string]any {
	r.t.Helper()
	for _, d := range call(r.t, r.s, "state", "")["devices"].([]any) {
		if e := d.(map[string]any); e["id"] == id {
			return e
		}
	}
	return nil
}

func (r *unitRig) page(id string) map[string]any {
	r.t.Helper()
	units, _ := call(r.t, r.s, "state", "")["units"].(map[string]any)
	p, _ := units[id].(map[string]any)
	return p
}

func (r *unitRig) save(profile string, lighting any) map[string]any {
	r.t.Helper()
	return call(r.t, r.s, "saveUnitLighting", argsOf(r.t, map[string]any{"device": cometID, "profile": profile, "lighting": lighting}))
}

func (r *unitRig) wants(what string, got, want map[string]any) {
	r.t.Helper()
	if !reflect.DeepEqual(got, want) {
		r.t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func lookOf(effect string, brightness float64, colors ...string) map[string]any {
	list := []any{}
	for _, c := range colors {
		list = append(list, c)
	}
	return map[string]any{"effect": effect, "brightness": brightness, "colors": list}
}

func saved(sent, connected bool) map[string]any {
	return map[string]any{"ok": true, "sent": sent, "connected": connected, "held": false}
}

var ready = unit.Status{Connected: true}

const cometFile = "[[zone]]\nid = 'logo'\neffect = 'color'\ncolors = ['#aabbcc']\nbrightness = 80\n[[zone]]\nid = 'gone'\neffect = 'off'\n"

func TestUnitsInTheState(t *testing.T) {
	r := unitService(t, modernFolder(t, map[string]string{cometSC: cometFile}))
	r.found(zenithSlab(), unit.Status{})
	r.runs("StarCitizen.exe")
	r.found(acmeComet(), ready)
	m := call(t, r.s, "state", "")
	if got := idsOf(m, "devices"); got != cometID+" "+slabID || idsOf(m, "modules") != got {
		t.Errorf("devices %q, modules %q", got, idsOf(m, "modules"))
	}
	row := m["modules"].([]any)[0].(map[string]any)
	if row["name"] != "COMET" || row["product"] != "COMET" || row["lead"] != "ACME COMET · mouse" || row["on"] != true || row["buttons"] != false {
		t.Errorf("the module %v", row)
	}
	r.wants("the mouse", r.entry(cometID), map[string]any{"id": cometID, "name": "COMET", "known": true, "connected": true, "status": "connected", "tone": "ok"})
	r.wants("the keyboard", r.entry(slabID), map[string]any{"id": slabID, "name": "SLAB", "known": true, "connected": false, "status": "not connected", "tone": "warm"})
	effects := []any{map[string]any{"id": "color", "colors": float64(1), "brightness": true}, map[string]any{"id": "off", "colors": float64(0), "brightness": false}}
	r.wants("the mouse's page", r.page(cometID), map[string]any{
		"kind": "mouse", "effects": effects, "active": scProfile, "loadError": "",
		"zones": []any{map[string]any{"id": "logo", "label": "Part logo"}, map[string]any{"id": "wheel", "label": "Part wheel"}},
		"profiles": map[string]any{
			"desktop": nil, "profiles/elite.toml": nil,
			scProfile: map[string]any{"logo": lookOf("color", 80, "#AABBCC"), "wheel": lookOf("off", 75)},
		},
	})
	r.wants("the keyboard's page", r.page(slabID), map[string]any{
		"kind": "keyboard", "effects": effects, "active": "desktop", "loadError": "",
		"zones":    []any{map[string]any{"id": "keys", "label": "Part keys"}},
		"profiles": map[string]any{"desktop": nil, "profiles/elite.toml": nil, scProfile: nil},
	})
	r.wants("the active game profile", m["activeGame"].(map[string]any), map[string]any{"device": cometID, "name": "Star Citizen"})
}

func TestStateWithoutUnits(t *testing.T) {
	dir := modernFolder(t, map[string]string{"devices/my-notes/profiles/a.toml": "mine"})
	r := unitService(t, dir,
		kb7module.Module{},
		mousemodule.Module{Open: func() (*hidpp.Device, error) { return mousetest.Measured(t, mouseTestdata).Device(), nil }},
		padmodule.Module{Open: func() (displaypad.Transport, error) { return nil, displaypad.ErrNotFound }},
		maxmodule.Module{Open: func() (everest.Transport, error) { return &fakeMax{}, nil }},
		boardmodule.Module{
			Present: func() (bool, error) { return true, nil },
			Open:    func() (gigabyte.Device, error) { return &gigabyte.Fake{Answer: gigabyte.ExampleAnswer()}, nil },
			Shown:   func([]string) (map[string]bool, error) { return nil, nil },
		})
	r.s.SetState(running)
	m := call(t, r.s, "state", "")
	if got := idsOf(m, "devices"); got != "kb7 g703 displaypad everest motherboard" {
		t.Fatalf("devices %q", got)
	}
	if text := js(t, m); strings.Contains(text, `"units"`) || strings.Contains(text, "heldLines") || strings.Contains(text, "missing") {
		t.Errorf("the state has something of a device that isn't there: %s", text)
	}
	if text := js(t, call(t, r.s, "gameProfile", `{"id":"`+scProfile+`"}`)["lighting"]); text != `[{"id":"everest","uses":"desktop-none"}]` {
		t.Errorf("a game profile's lighting: %s", text)
	}
}

func TestSaveUnitLighting(t *testing.T) {
	dir := modernFolder(t, nil)
	r := unitService(t, dir)
	l := r.found(acmeComet(), ready)
	lighting := map[string]any{"logo": lookOf("color", 80, "#ff0000"), "wheel": lookOf("off", 40, "#112233")}
	r.wants("Desktop's", r.save("desktop", lighting), saved(true, true))
	if got := l.got(); got != "[{logo color [#FF0000] 80} {wheel off [] 0}]" {
		t.Errorf("sent %s", got)
	}
	want := map[string]any{"logo": lookOf("color", 80, "#FF0000"), "wheel": lookOf("off", 40, "#112233")}
	r.wants("the page", r.page(cometID)["profiles"].(map[string]any)["desktop"].(map[string]any), want)
	before := l.got()
	r.wants("another game profile", r.save(scProfile, map[string]any{"logo": map[string]any{"effect": "off"}, "wheel": map[string]any{"effect": "off"}}), saved(false, true))
	if l.got() != before {
		t.Errorf("sent %s", l.got())
	}
	r.wants("Remove lighting", r.save(scProfile, nil), saved(false, true))
	if _, err := os.Stat(folder.Path(dir, cometSC)); !os.IsNotExist(err) {
		t.Errorf("the lighting is still there: %v", err)
	}

	r.devs.Gone(cometID)
	lighting["logo"] = lookOf("color", 80, "#00FF00")
	r.wants("away", r.save("desktop", lighting), saved(false, false))
	l = r.found(acmeComet(), ready)
	r.until("sent once it's there", func() bool { return l.got() == "[{logo color [#00FF00] 80} {wheel off [] 0}]" })
}

func TestSaveUnitLightingOfAHeldDevice(t *testing.T) {
	unnamed := acmeComet()
	unnamed.Software = ""
	for name, c := range map[string]struct {
		u    layout.Unit
		st   unit.Status
		want map[string]any
	}{
		"by a program":           {acmeComet(), unit.Status{Held: true}, map[string]any{"ok": false, "refused": "held"}},
		"by Windows":             {unnamed, unit.Status{Held: true, ByWindows: true}, map[string]any{"ok": false, "refused": "held"}},
		"by a program, no name":  {unnamed, unit.Status{Held: true}, map[string]any{"ok": false, "error": "The reason is in the log."}},
		"while it's there still": {acmeComet(), unit.Status{Connected: true, Held: true}, map[string]any{"ok": false, "refused": "held"}},
	} {
		r := unitService(t, modernFolder(t, nil))
		r.found(c.u, c.st)
		before := folderFiles(t, r.s.d.Dir)
		for _, lighting := range []any{nil, map[string]any{"logo": lookOf("off", 75), "wheel": lookOf("off", 75)}} {
			r.wants(name, r.save("desktop", lighting), c.want)
		}
		if got := folderFiles(t, r.s.d.Dir); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: something was written", name)
		}
	}
}

func TestSaveUnitLightingRefuses(t *testing.T) {
	r := unitService(t, modernFolder(t, nil), kb7module.Module{}, maxmodule.Module{Open: func() (everest.Transport, error) { return &fakeMax{}, nil }})
	r.found(acmeComet(), ready)
	r.found(zenithSlab(), ready)
	reads := dataDevice("acme-reader", "mouse", "logo", "wheel")
	r.found(reads, ready)
	reads.Access = "read"
	r.found(reads, ready)
	r.found(dataDevice("acme-off", "mouse", "logo", "wheel"), ready)
	call(t, r.s, "setDevice", `{"id":"acme-off","on":false}`)
	before := folderFiles(t, r.s.d.Dir)
	const off = `{"effect":"off"}`
	good := `{"logo":` + off + `,"wheel":` + off + `}`
	args := func(id, profile, lighting string) string {
		return `{"device":"` + id + `","profile":"` + profile + `","lighting":` + lighting + `}`
	}
	for name, text := range map[string]string{
		"a zone is missing":        args(cometID, "desktop", `{"logo":`+off+`}`),
		"an unknown zone":          args(cometID, "desktop", `{"logo":`+off+`,"wheel":`+off+`,"strip":`+off+`}`),
		"another zone":             args(cometID, "desktop", `{"logo":`+off+`,"constructor":`+off+`}`),
		"no zones":                 args(cometID, "desktop", `{}`),
		"an unknown effect":        args(cometID, "desktop", `{"logo":{"effect":"wave"},"wheel":`+off+`}`),
		"no effect":                args(cometID, "desktop", `{"logo":{},"wheel":`+off+`}`),
		"two colors":               args(cometID, "desktop", `{"logo":{"effect":"color","colors":["#112233","#445566"]},"wheel":`+off+`}`),
		"no color":                 args(cometID, "desktop", `{"logo":{"effect":"color"},"wheel":`+off+`}`),
		"a bad color":              args(cometID, "desktop", `{"logo":{"effect":"color","colors":["#FF8"]},"wheel":`+off+`}`),
		"brightness 0":             args(cometID, "desktop", `{"logo":{"effect":"color","colors":["#112233"],"brightness":0},"wheel":`+off+`}`),
		"brightness 101":           args(cometID, "desktop", `{"logo":{"effect":"off","brightness":101},"wheel":`+off+`}`),
		"an unknown game profile":  args(cometID, "profiles/none.toml", good),
		"a path":                   args(cometID, "../desktop", good),
		"no game profile":          `{"device":"` + cometID + `","lighting":` + good + `}`,
		"no lighting":              `{"device":"` + cometID + `","profile":"desktop"}`,
		"an unknown field":         `{"device":"` + cometID + `","profile":"desktop","lighting":null,"write":1}`,
		"an unknown field inside":  args(cometID, "desktop", `{"logo":{"effect":"off","speed":3},"wheel":`+off+`}`),
		"something after it":       args(cometID, "desktop", good) + `{}`,
		"a built-in device":        args("everest", "desktop", good),
		"the KB7":                  args("kb7", "desktop", good),
		"an unknown device":        args("acme-none", "desktop", good),
		"no device":                `{"profile":"desktop","lighting":null}`,
		"a device that only reads": args("acme-reader", "desktop", good),
		"a device that is off":     args("acme-off", "desktop", good),
	} {
		if out, err := r.s.Handle(context.Background(), "saveUnitLighting", []byte(text)); err == nil {
			t.Errorf("%s: answered %v", name, out)
		}
	}
	if got := folderFiles(t, r.s.d.Dir); !reflect.DeepEqual(got, before) {
		t.Error("something was written")
	}
}

func TestUnitTroubles(t *testing.T) {
	unnamed, stays := acmeComet(), acmeComet()
	unnamed.Software, stays.SoftwareStays = "", true
	lines := func(s ...any) []any { return s }
	refusal := func(kind device.RefusalKind, version string) unit.Status {
		return unit.Status{Refusal: device.Refusal{Kind: kind, Version: version}}
	}
	for name, c := range map[string]struct {
		u    layout.Unit
		st   unit.Status
		want map[string]any
	}{
		"held": {acmeComet(), unit.Status{Held: true}, map[string]any{"held": true, "status": "not connected",
			"heldLines": lines("Acme Studio is controlling the COMET.", "Close Acme Studio to use the COMET in Commander.")}},
		"held by Windows": {acmeComet(), unit.Status{Held: true, ByWindows: true}, map[string]any{"held": true, "status": "not connected",
			"heldLines": lines("Windows Dynamic Lighting is controlling the COMET.", "Turn off Dynamic Lighting in Windows Settings to use the COMET in Commander."),
			"heldHelp":  map[string]any{"name": "About Dynamic Lighting", "text": `In Windows Settings, open Personalization, then Dynamic Lighting, and turn off "Use Dynamic Lighting on my devices".`}}},
		"held by one that stays": {stays, unit.Status{Held: true}, map[string]any{"held": true, "status": "not connected",
			"heldLines": lines("Acme Studio is controlling the COMET.", "Close Acme Studio to use the COMET in Commander."),
			"heldHelp":  map[string]any{"name": "About Acme Studio", "text": "Acme Studio keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit."}}},
		"held, no name": {unnamed, unit.Status{Held: true}, map[string]any{"failed": true, "status": "error"}},
		"not connected": {acmeComet(), unit.Status{}, map[string]any{"status": "not connected"}},
		"no answer":     {acmeComet(), refusal(device.Silent, ""), map[string]any{"unanswered": true, "status": "not responding"}},
		"failed":        {acmeComet(), refusal(device.Failed, ""), map[string]any{"failed": true, "status": "error"}},
		"firmware": {acmeComet(), refusal(device.Firmware, "2.0"), map[string]any{"status": "not in use", "refused": lines(
			"The COMET is connected, but Commander doesn't support its firmware (version 2.0) yet.", "Check for a Commander update.", "If there's no update, select Help to report the problem.")}},
		"not complete": {acmeComet(), refusal(device.Incomplete, ""), map[string]any{"unanswered": true, "status": "not responding", "refused": lines(
			"The COMET isn't responding.", "Unplug the COMET and plug it back in.")}},
	} {
		r := unitService(t, modernFolder(t, nil))
		r.found(c.u, c.st)
		maps.Copy(c.want, map[string]any{"id": cometID, "name": "COMET", "known": true, "connected": false, "tone": "warm"})
		r.wants(name, r.entry(cometID), c.want)
		if c.st.Held && !r.logged("COMET: ") {
			t.Errorf("%s: the log says nothing: %q", name, r.lines)
		}
	}
}

func TestUnitsInWhatEachDeviceDoes(t *testing.T) {
	dir := modernFolder(t, map[string]string{"devices/zenith-slab/profiles/desktop.toml": "[[zone]]\nid = 'keys'\neffect = 'off'\n"})
	r := unitService(t, dir, maxmodule.Module{Open: func() (everest.Transport, error) { return &fakeMax{}, nil }})
	r.found(zenithSlab(), unit.Status{})
	r.found(acmeComet(), unit.Status{})
	uses := func(what, id string, want ...string) {
		t.Helper()
		var text []string
		list, _ := call(t, r.s, "gameProfile", argsOf(t, map[string]any{"id": id}))["lighting"].([]any)
		for _, u := range list {
			text = append(text, u.(map[string]any)["id"].(string)+" "+u.(map[string]any)["uses"].(string))
		}
		if !reflect.DeepEqual(text, want) {
			t.Errorf("%s: %q, want %q", what, text, want)
		}
	}
	uses("nothing of its own", scProfile, "everest desktop-none", "acme-comet desktop-none", "zenith-slab desktop")
	uses("a new one", "", "everest desktop-none", "acme-comet desktop-none", "zenith-slab desktop")
	uses("the default one", "desktop", "everest own", "acme-comet own", "zenith-slab own")
	r.save(scProfile, map[string]any{"logo": lookOf("off", 75), "wheel": lookOf("off", 75)})
	uses("its own", scProfile, "everest desktop-none", "acme-comet own", "zenith-slab desktop")
	for _, rel := range []string{cometSC, "devices/everest/profiles/elite.toml"} {
		path := folder.Path(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("[["), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	uses("a damaged file", scProfile, "everest desktop-none", "zenith-slab desktop")
	uses("a damaged file of a built-in device", "profiles/elite.toml", "acme-comet desktop-none", "zenith-slab desktop")
	if !r.logged(cometSC) {
		t.Error("the log says nothing of the damaged file")
	}
}

func TestUnitOffAndRenamed(t *testing.T) {
	dir := modernFolder(t, map[string]string{cometSC: cometFile})
	r := unitService(t, dir)
	r.found(acmeComet(), unit.Status{Held: true})
	call(t, r.s, "renameDevice", `{"id":"`+cometID+`","name":"my mouse"}`)
	e := r.entry(cometID)
	if e["name"] != "my mouse" || e["renamed"] != true || e["heldLines"].([]any)[0] != "Acme Studio is controlling my mouse." {
		t.Errorf("with another name: %v", e)
	}
	if row := call(t, r.s, "state", "")["modules"].([]any)[0].(map[string]any); row["name"] != "my mouse" || row["product"] != "COMET" {
		t.Errorf("the module with another name: %v", row)
	}

	remove := func(what string) {
		t.Helper()
		if out := call(t, r.s, "deleteGameProfile", argsOf(t, map[string]any{"id": scProfile, "version": versionOf(t, dir, scProfile)})); out["ok"] != true {
			t.Fatal(out)
		}
		files := folderFiles(t, dir)
		if files["backup/deleted/sc/"+cometSC] != cometFile || files[cometSC] != "" {
			t.Errorf("%s: the lighting is in the wrong place", what)
		}
		if out := call(t, r.s, "loadGameProfile", `{"id":"sc"}`); out["ok"] != true || out["id"] != scProfile {
			t.Fatal(out)
		}
		if folderFiles(t, dir)[cometSC] != cometFile {
			t.Errorf("%s: the lighting didn't come back", what)
		}
	}
	remove("on")
	call(t, r.s, "setDevice", `{"id":"`+cometID+`","on":false}`)
	if r.entry(cometID) != nil || r.page(cometID) != nil {
		t.Error("a device that is off has a row or a page")
	}
	m := call(t, r.s, "state", "")
	if idsOf(m, "modules") != cometID || m["units"] != nil {
		t.Errorf("modules %q, units %v", idsOf(m, "modules"), m["units"])
	}
	if got := call(t, r.s, "gameProfile", `{"id":"`+scProfile+`"}`)["lighting"]; got != nil {
		t.Errorf("a game profile's lighting: %v", got)
	}
	remove("off")
	out := call(t, r.s, "duplicateGameProfile", `{"id":"`+scProfile+`"}`)
	if out["ok"] != true || folderFiles(t, dir)["devices/acme-comet/"+out["id"].(string)] != "" {
		t.Errorf("a duplicate has the lighting of a device that is off: %v", out)
	}
	call(t, r.s, "setDevice", `{"id":"`+cometID+`","on":true}`)
	out = call(t, r.s, "duplicateGameProfile", `{"id":"`+scProfile+`"}`)
	if out["ok"] != true || folderFiles(t, dir)["devices/acme-comet/"+out["id"].(string)] != cometFile {
		t.Errorf("a duplicate has no lighting: %v", out)
	}
}

func TestTwoDeletedGameProfilesKeepTheirOwnLighting(t *testing.T) {
	dir := modernFolder(t, nil)
	r := unitService(t, dir)
	r.found(acmeComet(), ready)
	remove := func() {
		t.Helper()
		if out := call(t, r.s, "deleteGameProfile", argsOf(t, map[string]any{"id": scProfile, "version": versionOf(t, dir, scProfile)})); out["ok"] != true {
			t.Fatal(out)
		}
	}
	remove()
	if err := os.WriteFile(folder.Path(dir, scProfile), []byte("name = \"Second\"\nprogram = \"Second.exe\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.save(scProfile, map[string]any{"logo": lookOf("color", 80, "#0000FF"), "wheel": lookOf("off", 75)})
	blue := folderFiles(t, dir)[cometSC]
	call(t, r.s, "setDevice", `{"id":"`+cometID+`","on":false}`)
	remove()
	for _, c := range []struct{ kept, file, lighting string }{{"sc", "sc.toml", ""}, {"sc-2", "sc-2.toml", blue}} {
		if out := call(t, r.s, "loadGameProfile", `{"id":"`+c.kept+`"}`); out["ok"] != true || out["id"] != "profiles/"+c.file {
			t.Fatal(out)
		}
		if got := folderFiles(t, dir)["devices/acme-comet/profiles/"+c.file]; got != c.lighting {
			t.Errorf("%s has the lighting %q, want %q", c.file, got, c.lighting)
		}
	}
}

func TestSaveUnitLightingInAFolderWithAnError(t *testing.T) {
	const old = "profiles/desktop.toml"
	dir := modernFolder(t, map[string]string{
		"settings.toml": "default = \"" + scProfile + "\"\n",
		old:             "name = \"Old\"\n",
		scProfile:       "name = \"Star Citizen\"\n[devices]\nkb7 = 0\n",
		cometSC:         cometFile,
		"devices/acme-comet/profiles/desktop.toml": cometFile,
	})
	r := unitService(t, dir)
	r.found(acmeComet(), ready)
	elite := folder.Path(dir, "profiles/elite.toml")
	good, err := os.ReadFile(elite)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(elite, []byte("name = "), 0o600); err != nil {
		t.Fatal(err)
	}
	before := folderFiles(t, dir)
	looks := map[string]any{"logo": lookOf("color", 50, "#654321"), "wheel": lookOf("off", 75)}
	for _, profile := range []string{"desktop", old, scProfile} {
		for _, lighting := range []any{looks, nil} {
			args := argsOf(t, map[string]any{"device": cometID, "profile": profile, "lighting": lighting})
			if out, err := r.s.Handle(context.Background(), "saveUnitLighting", []byte(args)); err == nil || !strings.Contains(err.Error(), "elite.toml") {
				t.Errorf("%s: %v, %v", profile, out, err)
			}
		}
	}
	if got := folderFiles(t, dir); !reflect.DeepEqual(got, before) {
		t.Error("something was written")
	}
	if err := os.WriteFile(elite, good, 0o600); err != nil {
		t.Fatal(err)
	}
	if out := r.save("desktop", looks); out["ok"] != true {
		t.Fatal(out)
	}
	after := folderFiles(t, dir)
	if after[cometSC] == before[cometSC] || after["devices/acme-comet/profiles/desktop.toml"] != cometFile {
		t.Error("once it's repaired, the default profile's lighting isn't what was saved")
	}
}

func TestUnitDamagedFile(t *testing.T) {
	dir := modernFolder(t, map[string]string{cometSC: cometFile, "devices/acme-comet/profiles/elite.toml": "[[zone]]\nid = 'logo'\neffect = 'off'\nbrightness = 0\n"})
	r := unitService(t, dir)
	r.found(acmeComet(), ready)
	p := r.page(cometID)
	if text, _ := p["loadError"].(string); !strings.HasPrefix(text, "devices/acme-comet/profiles/elite.toml: line 4: ") {
		t.Errorf("the error %q", text)
	}
	profiles := p["profiles"].(map[string]any)
	if profiles["profiles/elite.toml"] != nil || profiles[scProfile] == nil {
		t.Errorf("%v", profiles)
	}
	const damaged = `{"device":"acme-comet","profile":"profiles/elite.toml","lighting":null}`
	if out := call(t, r.s, "saveUnitLighting", damaged); out["ok"] != false || !strings.Contains(out["error"].(string), "elite.toml") {
		t.Errorf("a save: %v", out)
	}
}

func TestUnitLightingInAnOlderFolder(t *testing.T) {
	dir := filesFolder(t, map[string]string{
		"kb7-0.toml": "profile = 0\n",
		"kb7-1.toml": "profile = 1\nswitch_when_running = 'Elite.exe'\n",
	})
	r := unitService(t, dir)
	r.runs("Elite.exe")
	r.found(acmeComet(), ready)
	game := func() string {
		return call(t, r.s, "state", "")["games"].([]any)[0].(map[string]any)["id"].(string)
	}
	r.wants("a save", r.save(game(), map[string]any{"logo": lookOf("off", 75), "wheel": lookOf("off", 75)}), saved(true, true))
	id, p := game(), r.page(cometID)
	if p["active"] != id || p["profiles"].(map[string]any)[id] == nil {
		t.Errorf("game %s: %v", id, p)
	}
}
