// SPDX-License-Identifier: GPL-2.0-or-later

package unit

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	cometID = "acme-comet"
	desktop = "desktop.toml"
	sc      = "sc.toml"
)

func dataDevice(id, kind string, zones ...string) layout.Unit {
	part := layout.UnitPart{Part: "lighting", V: 1, Scope: "profile", Effects: []layout.UnitEffect{{ID: "color", Colors: 1, Brightness: true}, {ID: "off"}}}
	for _, z := range zones {
		part.Zones = append(part.Zones, layout.UnitZone{ID: z, Label: "Part " + z})
	}
	maker, name, _ := strings.Cut(id, "-")
	return layout.Unit{ID: id, Maker: strings.ToUpper(maker), Name: strings.ToUpper(name), Kind: kind, Access: "write", Software: "Acme Studio", Parts: []layout.UnitPart{part}}
}

func comet(zones ...string) layout.Unit { return dataDevice(cometID, "mouse", zones...) }

func onlyReads(u layout.Unit) layout.Unit { u.Access = "read"; return u }

func lit(id, color string) layout.UnitLight {
	return layout.UnitLight{ID: id, Effect: "color", Colors: []string{color}, Brightness: 80}
}

func dark(id string) layout.UnitLight { return layout.UnitLight{ID: id, Effect: "off"} }

type sending struct {
	rev   int64
	looks string
	at    time.Time
}

type pretend struct {
	name  string
	trace func(string)

	mu       sync.Mutex
	first    Status
	see      func(Status)
	useErr   error
	applyErr error
	takes    time.Duration
	keeps    bool
	quiet    bool
	sent     []sending
}

func (p *pretend) Use(_ context.Context, see func(Status)) error {
	p.trace("use " + p.name)
	p.mu.Lock()
	err, first := p.useErr, p.first
	p.see = see
	p.mu.Unlock()
	see(first)
	return err
}

func (p *pretend) Apply(ctx context.Context, rev int64, looks []layout.UnitLight) error {
	p.mu.Lock()
	p.sent = append(p.sent, sending{rev, written(looks), time.Now()})
	takes, err, see, quiet := p.takes, p.applyErr, p.see, p.quiet
	p.mu.Unlock()
	if takes > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(takes):
		}
	}
	if err == nil && !quiet {
		see(Status{Connected: true, Rev: rev})
	}
	return err
}

func (p *pretend) Release(wait time.Duration) bool {
	p.mu.Lock()
	keeps := p.keeps
	p.mu.Unlock()
	if keeps {
		time.Sleep(wait)
		return false
	}
	p.trace("release " + p.name)
	return true
}

func (p *pretend) set(f func()) { p.mu.Lock(); f(); p.mu.Unlock() }

func (p *pretend) says(st Status) {
	p.mu.Lock()
	see := p.see
	p.mu.Unlock()
	see(st)
	synctest.Wait()
}

func (p *pretend) got() string {
	synctest.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for _, s := range p.sent {
		out = append(out, s.looks)
	}
	return strings.Join(out, " | ")
}

func (p *pretend) last() sending {
	synctest.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.sent) == 0 {
		return sending{}
	}
	return p.sent[len(p.sent)-1]
}

func (p *pretend) times() int {
	synctest.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.sent)
}

func written(looks []layout.UnitLight) string {
	var out []string
	for _, l := range looks {
		text := l.ID + "=" + l.Effect
		if len(l.Colors) > 0 || l.Brightness != 0 {
			text += fmt.Sprintf("%v@%d", l.Colors, l.Brightness)
		}
		out = append(out, text)
	}
	return strings.Join(out, " ")
}

type rig struct {
	t    *testing.T
	dir  string
	reg  *module.Registry
	devs *Devices
	sw   *gameswitch.Switch

	mu            sync.Mutex
	remembered    []layout.Unit
	rememberErr   error
	rememberTakes time.Duration
	running       map[string]bool
	runErr        error
	reports       []any
	lines         []string
	trace         []string
}

func (r *rig) logf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, fmt.Sprintf(format, args...))
}

func (r *rig) logged(part string) int {
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Count(strings.Join(r.lines, "\n"), part)
}

func (r *rig) set(f func()) { r.mu.Lock(); f(); r.mu.Unlock() }

func (r *rig) traced() string {
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.trace, ", ")
}

func (r *rig) put(rel, data string) {
	r.t.Helper()
	path := folder.Path(r.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) light(id, file string, zones ...layout.UnitLight) {
	r.t.Helper()
	for i := range zones {
		zones[i].Brightness = max(zones[i].Brightness, 1)
	}
	data, err := layout.UnitFile{Zones: zones}.Encode()
	if err != nil {
		r.t.Fatal(err)
	}
	r.put(folder.Device(id).Profiles()+"/"+file, string(data))
}

func (r *rig) remove(id, file string) {
	r.t.Helper()
	if err := os.Remove(folder.Path(r.dir, folder.Device(id).Profiles()+"/"+file)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) link(name string) *pretend {
	return &pretend{name: name, first: Status{Connected: true}, trace: func(what string) { r.set(func() { r.trace = append(r.trace, what) }) }}
}

func (r *rig) found(u layout.Unit, l Link) {
	r.t.Helper()
	if err := r.devs.Found(u, l); err != nil {
		r.t.Fatal(err)
	}
	synctest.Wait()
}

func (r *rig) instance(id string) *Instance {
	r.t.Helper()
	synctest.Wait()
	i, ok := r.reg.Instance(module.ID(id)).(*Instance)
	if !ok {
		r.t.Fatalf("%s doesn't run", id)
	}
	return i
}

func (r *rig) send(id, file string) (bool, Status) {
	r.t.Helper()
	sent, st, err := r.instance(id).Send(context.Background(), file)
	if err != nil {
		r.t.Fatal(err)
	}
	return sent, st
}

func (r *rig) rows() string {
	var ids []string
	for _, in := range r.reg.Modules() {
		ids = append(ids, string(in.ID))
	}
	return strings.Join(ids, " ")
}

func (r *rig) connect(reg *module.Registry) {
	r.reg = reg
	r.devs = New(Host{
		Add: reg.Add,
		Remember: func(u layout.Unit) error {
			reg.Modules()
			r.mu.Lock()
			takes := r.rememberTakes
			r.mu.Unlock()
			time.Sleep(takes)
			r.mu.Lock()
			defer r.mu.Unlock()
			r.remembered = append(r.remembered, u)
			return r.rememberErr
		},
		Logf: r.logf,
	})
	reg.OnSwitch(func() { reg.Modules() })
	reg.Start(context.Background(), func(module.Info) module.Host {
		return module.Host{
			Dir: r.dir, Logf: r.logf, Switch: r.sw,
			Report: func(st any) { r.set(func() { r.reports = append(r.reports, st) }) },
			Running: func([]string) (map[string]bool, error) {
				r.mu.Lock()
				defer r.mu.Unlock()
				return maps.Clone(r.running), r.runErr
			},
		}
	})
}

func withRig(t *testing.T, set module.Settings, f func(r *rig)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		r := &rig{t: t, dir: t.TempDir(), sw: gameswitch.New(gameswitch.LeadNone), running: map[string]bool{}}
		r.put("profiles/desktop.toml", "[devices]\nkb7 = 0\n")
		r.put("profiles/sc.toml", "name = \"SC\"\nprogram = \"sc.exe\"\n")
		reg, err := module.NewRegistry(nil, set, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.connect(reg)
		f(r)
		if !r.reg.Stop(module.StopWait) {
			t.Error("not everything stopped")
		}
	})
}

var errNo = errors.New("no")
