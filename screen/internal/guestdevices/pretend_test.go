// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

const (
	desktop = "desktop.toml"
	sc      = "sc.toml"
)

type used struct {
	p       *pretend
	at      guest.Place
	report  func(guest.Status)
	isOver  bool
	isStuck bool
	last    guest.Status
}

func (u *used) says(s guest.Status) {
	u.last = s
	u.report(s)
}

type applied struct {
	at     guest.Place
	id     string
	colors string
	rev    guest.Count
}

type pretend struct {
	o guest.Options

	mu         sync.Mutex
	life       module.Phase
	off        bool
	cause      guest.Cause
	noFile     bool
	refuses    guest.Cause
	run        int
	last       int
	units      map[guest.Unit]guest.Found
	plugged    map[string]guest.Found
	uses       []*used
	sent       []applied
	firsts     map[string]guest.Status
	hangs      bool
	deafList   bool
	stopTakes  time.Duration
	slow       time.Duration
	starts     int
	stops      int
	closed     bool
	news       chan func()
	calls      []string
	deaf       time.Duration
	isFlooding bool
	skip       []string
	bad        string
	crashes    []time.Time
	checks     func(guest.Found, string)
}

func newPretend(o guest.Options) *pretend {
	p := &pretend{o: o, life: module.Stopped, units: map[guest.Unit]guest.Found{}, plugged: map[string]guest.Found{}, firsts: map[string]guest.Status{}, news: make(chan func(), 10_000)}
	go func() {
		for tell := range p.news {
			tell()
		}
	}()
	return p
}

func (p *pretend) tells(phase module.Phase, cause guest.Cause, off bool) {
	p.life, p.cause, p.off = phase, cause, off
	n := guest.Now{Phase: phase, Cause: cause, Off: off}
	p.news <- func() { p.o.Changed(n) }
}

func (p *pretend) begins() {
	p.starts++
	p.run++
	p.last = 0
	p.tells(module.Starting, "", false)
	cause := p.refuses
	if p.noFile {
		cause = guest.CauseMissing
	}
	if cause != "" {
		p.tells(module.Stopped, cause, true)
		return
	}
	if p.deaf > 0 {
		run := p.run
		time.AfterFunc(p.deaf, func() { p.isDeaf(run) })
		return
	}
	p.tells(module.Running, "", false)
	p.lists()
}

func (p *pretend) listEndsIt() bool {
	for _, f := range p.plugged {
		if run := p.run; f.USB == p.bad && !slices.Contains(p.skip, f.USB) {
			time.AfterFunc(10*time.Millisecond, func() { p.endsBy(run, f.USB) })
			return true
		}
	}
	return false
}

func (p *pretend) endsBy(run int, usb string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.run != run || p.life != module.Running || p.closed {
		return
	}
	p.crashes = append(slices.DeleteFunc(p.crashes, func(at time.Time) bool { return time.Since(at) >= 10*time.Minute }), time.Now())
	p.diesNow(guest.CauseEnded, len(p.crashes) > 3, func() { p.o.Blamed(usb) })
}

func (p *pretend) isDeaf(run int) {
	p.mu.Lock()
	still := p.run == run && p.life == module.Starting
	if still {
		p.life = module.Running
	}
	p.mu.Unlock()
	if still {
		p.dies(guest.CauseNoHello, run > 3)
	}
}

func (p *pretend) floods() {
	for n := 0; ; n++ {
		p.mu.Lock()
		if !p.isFlooding {
			p.mu.Unlock()
			return
		}
		for _, u := range p.uses {
			u.says(guest.Status{State: guest.StateReady, Rev: guest.Count(n%2 + 1)})
		}
		p.mu.Unlock()
		time.Sleep(time.Millisecond)
	}
}

func (p *pretend) Start() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, "start")
	if p.life == module.Stopped && !p.off && p.cause == "" && !p.closed {
		p.begins()
	}
}

func (p *pretend) Again() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, "again")
	p.crashes = nil
	if p.life == module.Stopped && (p.off || p.cause != "") {
		p.begins()
	}
}

func (p *pretend) lists() {
	if p.listEndsIt() {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(p.plugged)) {
		if slices.Contains(p.skip, p.plugged[name].USB) || slices.ContainsFunc(slices.Collect(maps.Values(p.units)), func(f guest.Found) bool { return f.Key == p.plugged[name].Key }) {
			continue
		}
		p.last++
		n := guest.Unit(fmt.Sprintf("u%d", p.last))
		p.units[n] = p.plugged[name]
		e := guest.Event{Name: guest.EventFound, Use: guest.Use{Unit: n}, Data: p.plugged[name], Run: p.run}
		p.news <- func() { p.o.Event(e) }
	}
	for _, n := range slices.Sorted(maps.Keys(p.units)) {
		if _, there := p.plugged[p.units[n].Name]; there && !slices.Contains(p.skip, p.units[n].USB) {
			continue
		}
		delete(p.units, n)
		p.closes(func(u *used) bool { return u.at.Unit == n }, guest.StateClosed)
		e := guest.Event{Name: guest.EventGone, Use: guest.Use{Unit: n}, Data: guest.Nothing{}, Run: p.run}
		p.news <- func() { p.o.Event(e) }
	}
}

func (p *pretend) Skip(numbers []string) { p.mu.Lock(); p.skip = numbers; p.mu.Unlock() }

func (p *pretend) DevicesChanged() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, "list")
	run, err := p.run, error(nil)
	if p.life != module.Running {
		err = errNo
	} else if !p.deafList {
		p.lists()
	}
	p.news <- func() { p.o.Listed(run, err) }
}

func (p *pretend) closes(which func(*used) bool, state guest.State) {
	for _, u := range p.uses {
		if !u.isOver && which(u) {
			u.isOver = true
			u.says(guest.Status{State: state})
		}
	}
	p.uses = slices.DeleteFunc(p.uses, func(u *used) bool { return u.isOver })
}

func (p *pretend) ends(state guest.State) {
	p.closes(func(*used) bool { return true }, state)
	clear(p.units)
}

func (p *pretend) dies(cause guest.Cause, off bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.life != module.Running && p.cause == "" {
		return
	}
	p.diesNow(cause, off, func() {})
}

func (p *pretend) diesNow(cause guest.Cause, off bool, blames func()) {
	p.ends(guest.StateSilent)
	p.news <- blames
	p.tells(module.Stopped, cause, off)
	if !off {
		run := p.run
		time.AfterFunc(time.Second, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.run == run && p.life == module.Stopped && p.cause != "" && !p.closed {
				p.begins()
			}
		})
	}
}

func (p *pretend) Stop(why guest.Why, wait time.Duration) bool {
	p.mu.Lock()
	p.stops++
	p.calls = append(p.calls, "stop "+string(why))
	takes, hangs := p.stopTakes, p.hangs
	p.mu.Unlock()
	if takes > wait || hangs {
		time.Sleep(wait)
		return false
	}
	time.Sleep(takes)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ends(guest.StateClosed)
	p.crashes = nil
	if p.life != module.Stopped || p.cause != "" {
		p.tells(module.Stopped, "", false)
	}
	return true
}

func (p *pretend) Close() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		close(p.news)
	}
	return true
}

func (p *pretend) Now() guest.Now {
	p.mu.Lock()
	defer p.mu.Unlock()
	return guest.Now{Phase: p.life, Cause: p.cause, Off: p.off}
}

func (p *pretend) answersCall(name string) error {
	p.mu.Lock()
	p.calls = append(p.calls, name)
	runs, slow := p.life == module.Running, p.slow
	p.mu.Unlock()
	if !runs {
		return errNo
	}
	time.Sleep(slow)
	return nil
}

func (p *pretend) Sleep() error { return p.answersCall("sleep") }
func (p *pretend) Wake() error  { return p.answersCall("wake") }

func (p *pretend) Use(at guest.Place, report func(guest.Status)) (instance, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f, there := p.units[at.Unit]
	if p.life != module.Running || at.Run != p.run || !there {
		return nil, errors.New("not connected")
	}
	if slices.ContainsFunc(p.uses, func(u *used) bool { return u.at == at }) {
		return nil, guest.ErrInUse
	}
	u := &used{p: p, at: at, report: report}
	p.uses = append(p.uses, u)
	u.says(guest.Status{State: guest.StateOpening})
	if f.Key == p.bad {
		time.AfterFunc(10*time.Millisecond, func() { p.endsBy(at.Run, f.USB) })
		return u, nil
	}
	first, set := p.firsts[f.Key]
	if !set {
		first = guest.Status{State: guest.StateReady}
	}
	u.says(first)
	return u, nil
}

func (u *used) Apply(_ context.Context, w guest.Wanted) error {
	u.p.mu.Lock()
	defer u.p.mu.Unlock()
	f, there := u.p.units[u.at.Unit]
	if u.isOver || !there || u.at.Run != u.p.run {
		return errors.New("not connected")
	}
	var colors []string
	for _, z := range w.Parts[0].(guest.LightingWanted).Zones {
		colors = append(colors, fmt.Sprintf("%s=%s%v", z.ID, z.Effect, z.Colors))
	}
	if u.p.checks != nil {
		u.p.checks(f, strings.Join(colors, " "))
	}
	u.p.sent = append(u.p.sent, applied{u.at, f.Key, strings.Join(colors, " "), w.Rev})
	u.says(guest.Status{State: guest.StateReady, Rev: w.Rev})
	return nil
}

func (u *used) Stop(wait time.Duration) bool {
	for until := time.Now().Add(wait); ; time.Sleep(100 * time.Millisecond) {
		u.p.mu.Lock()
		stuck := u.isStuck && !u.isOver
		if !stuck {
			u.p.closes(func(other *used) bool { return other == u }, guest.StateClosed)
		}
		u.p.mu.Unlock()
		if !stuck || !time.Now().Before(until) {
			return !stuck
		}
	}
}

func (p *pretend) plugsIn(f guest.Found) { p.mu.Lock(); p.plugged[f.Name] = f; p.mu.Unlock() }
func (p *pretend) unplugs(f guest.Found) { p.mu.Lock(); delete(p.plugged, f.Name); p.mu.Unlock() }
func (p *pretend) set(f func())          { p.mu.Lock(); defer p.mu.Unlock(); f() }

func (p *pretend) started() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.starts
}

func (p *pretend) called() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := strings.Join(p.calls, ", ")
	p.calls = nil
	return out
}

func (p *pretend) got(id string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for _, a := range p.sent {
		if a.id == id {
			out = append(out, a.colors)
		}
	}
	return out
}

type rig struct {
	*testing.T
	dir     string
	reg     *module.Registry
	sw      *gameswitch.Switch
	p       *pretend
	d       *Devices
	began   time.Time
	running map[string]bool

	mu         sync.Mutex
	lines      []string
	remembered []layout.Unit
	slowDisk   time.Duration
	slowUSB    time.Duration
	changed    int
	looks      int
	lookFails  bool
}

func (r *rig) logf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, fmt.Sprintf(format, args...))
}

func (r *rig) logged(part string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Count(strings.Join(r.lines, "\n"), part)
}

func (r *rig) put(rel, data string) {
	r.Helper()
	path := folder.Path(r.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		r.Fatal(err)
	}
}

func (r *rig) light(id, file, color string) {
	r.Helper()
	zones := []layout.UnitLight{{ID: "keys", Effect: "color", Colors: []string{color}, Brightness: 80}}
	if id == mouseID {
		zones = []layout.UnitLight{{ID: "logo", Effect: "color", Colors: []string{color}, Brightness: 80}, {ID: "wheel", Effect: "off", Brightness: 1}}
	}
	data, err := layout.UnitFile{Zones: zones}.Encode()
	if err != nil {
		r.Fatal(err)
	}
	r.put(folder.Device(id).Profiles()+"/"+file, string(data))
}

func (r *rig) remembers(f guest.Found) {
	r.Helper()
	if _, err := store.RememberUnit(r.dir, unitOf(f)); err != nil {
		r.Fatal(err)
	}
}

func (r *rig) looksAtUSB([]uint16) ([]device.Plugged, error) {
	r.mu.Lock()
	r.looks++
	fails, slow := r.lookFails, r.slowUSB
	r.mu.Unlock()
	time.Sleep(slow)
	if fails {
		return nil, errNo
	}
	r.p.mu.Lock()
	defer r.p.mu.Unlock()
	var out []device.Plugged
	for _, name := range slices.Sorted(maps.Keys(r.p.plugged)) {
		var p device.Plugged
		if _, err := fmt.Sscanf(r.p.plugged[name].USB, "%x:%x", &p.Vendor, &p.Product); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (r *rig) host(module.Info) module.Host {
	return module.Host{Dir: r.dir, Logf: r.logf, Switch: r.sw, Running: func([]string) (map[string]bool, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		return maps.Clone(r.running), nil
	}}
}

func (r *rig) options() Options {
	return Options{
		Program: func() (string, string, bool) { return filepath.Join(r.dir, "devices.exe"), "", true },
		Version: "dev", Registry: r.reg, Plugged: r.looksAtUSB, Logf: r.logf,
		Units: func() ([]layout.Unit, []error) { return layout.LoadUnits(r.dir) },
		Remember: func(u layout.Unit) error {
			r.mu.Lock()
			slow := r.slowDisk
			r.remembered = append(r.remembered, u)
			r.mu.Unlock()
			time.Sleep(slow)
			return nil
		},
		Changed: func() { r.mu.Lock(); r.changed++; r.mu.Unlock() },
	}
}

func newRig(t *testing.T, mods ...module.Module) *rig {
	t.Helper()
	r := &rig{T: t, dir: t.TempDir(), sw: gameswitch.New(gameswitch.LeadNone), running: map[string]bool{}, began: time.Now()}
	r.put("profiles/desktop.toml", "[devices]\nkb7 = 0\n")
	r.put("profiles/sc.toml", "name = \"SC\"\nprogram = \"sc.exe\"\n")
	reg, err := module.NewRegistry(mods, module.Settings{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.reg = reg
	r.d = newDevices(r.options(), func(o guest.Options) program { r.p = newPretend(o); return r.p })
	return r
}

func (r *rig) begins() {
	r.reg.Start(context.Background(), r.host)
	r.reg.OnSwitch(r.d.Switched)
	r.d.Begin()
	synctest.Wait()
}

func (r *rig) plugs(changes func()) {
	changes()
	r.d.PluggedChanged()
	time.Sleep(changeWait)
	synctest.Wait()
}

func (r *rig) quits() {
	r.Helper()
	if !r.d.Stop(guest.WhyQuit, 8*time.Second) || !r.reg.Stop(module.StopWait) {
		r.Error("not everything stopped")
	}
	synctest.Wait()
}

func (r *rig) status(id string) unit.Status {
	r.Helper()
	synctest.Wait()
	i, ok := r.reg.Instance(module.ID(id)).(*unit.Instance)
	if !ok {
		return unit.Status{}
	}
	return i.View().Status
}

func (r *rig) wants(what, id string, want ...string) {
	r.Helper()
	synctest.Wait()
	if got := r.p.got(id); !slices.Equal(got, want) {
		r.Errorf("%s: %s got %q, want %q", what, id, got, want)
	}
}

func onRig(t *testing.T, f func(r *rig)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		f(r)
		r.p.set(func() { r.p.hangs, r.p.stopTakes = false, 0 })
		r.quits()
	})
}
