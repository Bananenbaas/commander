// SPDX-License-Identifier: GPL-2.0-or-later

package everest

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/pcinfo"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

var errHeld = errors.New("everest: Base Camp is running")

type Deps struct {
	Dir     string
	Open    func() (Transport, error)
	Running func([]string) (map[string]bool, error)
	Switch  *gameswitch.Switch
	Report  func(any)
	Changes func() Request
	Logf    func(string, ...any)
	PC      PC
	Local   func() time.Time
}

type loop struct {
	d                                 Deps
	cfg                               *layout.Config
	lights                            map[string]*layout.EverestLighting
	order                             []string
	status                            module.EverestStatus
	judge                             device.Judge
	port                              *port
	sent                              []byte
	nextLight, partsAt, askAt, openAt time.Time
	source                            string
	absent                            bool
	dockState
}

func newLoop(d Deps) *loop {
	if d.Running == nil {
		d.Running = procs.Running
	}
	if d.Logf == nil {
		d.Logf = func(string, ...any) {}
	}
	if d.Report == nil {
		d.Report = func(any) {}
	}
	if d.Local == nil {
		d.Local = pcinfo.LocalTime
	}
	if d.PC == nil {
		d.PC = &windowsPC{logf: d.Logf}
	}
	return &loop{d: d, judge: device.Judge{Logf: d.Logf}, dockState: dockState{volume: -1}}
}

func (l *loop) load() {
	l.loadDock()
	l.lights = map[string]*layout.EverestLighting{}
	cfg, err := layout.Load(l.d.Dir)
	if err != nil {
		l.d.Logf("Everest Max: loading profiles: %v", err)
		l.cfg = &layout.Config{}
		return
	}
	l.cfg = cfg
	read := func(g *layout.Game) {
		name := layout.PadFileOf(g)
		light, err := layout.LoadEverest(l.d.Dir, name)
		if err != nil {
			l.d.Logf("Everest Max: %v", err)
		}
		if err != nil || light != nil {
			l.lights[name] = light
		}
	}
	read(cfg.Desktop)
	for i := range cfg.Games {
		read(&cfg.Games[i])
	}
}

func (l *loop) selected() *layout.EverestLighting {
	g := l.d.Switch.Current(l.cfg.Games, l.cfg.Desktop, l.order)
	l.status.Game = ""
	if g != nil {
		l.status.Game = g.Name
	}
	l.source = layout.PadFileOf(g)
	if _, own := l.lights[l.source]; g == nil || !own {
		l.source = layout.PadFileOf(l.cfg.Desktop)
	}
	return l.lights[l.source]
}

func (l *loop) poll() bool {
	var programs []string
	for _, g := range l.cfg.Games {
		if g.Program != "" {
			programs = append(programs, g.Program)
		}
	}
	names := append(append([]string(nil), procs.BaseCamp...), programs...)
	running, err := l.d.Running(names)
	if err != nil {
		l.d.Logf("Everest Max: checking running programs: %v", err)
		return false
	}
	l.order = l.d.Switch.Order(l.order, running, l.cfg.Games)
	l.d.Switch.Seen(programs, running)
	l.status.Held = baseCamp(running)
	if l.status.Held {
		l.status.Unanswered = false
		l.status.Refusal = l.judge.See(nil)
	}
	return !l.status.Held
}

func (l *loop) free() bool {
	held, err := Held(l.d.Running)
	if err != nil {
		l.d.Logf("Everest Max: checking Base Camp: %v", err)
		return false
	}
	l.status.Held = held
	return !held
}

func Held(running func([]string) (map[string]bool, error)) (bool, error) {
	if running == nil {
		running = procs.Running
	}
	list, err := running(procs.BaseCamp)
	if err != nil {
		return false, err
	}
	return baseCamp(list), nil
}

func baseCamp(list map[string]bool) bool {
	return slices.ContainsFunc(procs.BaseCamp, func(p string) bool { return list[p] })
}

func (l *loop) tick(ctx context.Context) bool {
	if l.port == nil && time.Now().Before(l.openAt) {
		l.selected()
		return false
	}
	free := l.poll()
	light := l.selected()
	if !free {
		if l.status.Held {
			l.dockTried = false
		}
		l.drop()
		l.openAt = time.Time{}
		if l.absent {
			l.openAt = time.Now().Add(lookEvery)
		}
		return false
	}
	if err := l.connect(ctx); err != nil {
		l.failed(err)
		return false
	}
	if !l.partsAt.IsZero() {
		return false
	}
	sent, err := l.relight(ctx, light)
	if err == nil {
		err = l.syncDock(ctx)
	}
	if err != nil {
		l.failed(err)
	}
	return sent
}

func (l *loop) relight(ctx context.Context, light *layout.EverestLighting) (bool, error) {
	if light == nil {
		l.sent = nil
		return false, nil
	}
	r := lightingCommand(*light)
	if bytes.Equal(r, l.sent) {
		return false, nil
	}
	err := l.light(ctx, r)
	return err == nil, err
}

type Request struct {
	Resumed, Changed, Reload, Dock bool
	File                           string
	Reply                          chan Result
}

func (l *loop) take(req Request) {
	if req.Resumed {
		l.drop()
		l.dockTried = false
	}
	reload := req.File != "" || req.Resumed || req.Reload || req.Dock
	if reload {
		l.load()
	}
	if req.Changed || reload {
		l.openAt = time.Time{}
	}
	if req.Dock {
		l.dockDue, l.dockTried, l.clockDue = true, false, true
		l.askAt = time.Time{}
	}
}

type Result struct {
	Sent   bool
	Status module.EverestStatus
}

func Run(ctx context.Context, d Deps, requests <-chan Request) error {
	if d.Open == nil {
		d.Open = open
	}
	l := newLoop(d)
	defer l.drop()
	defer l.d.PC.Close()
	switched, unwatch := d.Switch.Watch()
	defer unwatch()
	var last module.EverestStatus
	req := Request{Reload: true}
	for ctx.Err() == nil {
		if d.Changes != nil {
			changes := d.Changes()
			req.Resumed = req.Resumed || changes.Resumed
			req.Changed = req.Changed || changes.Changed
			req.Reload = req.Reload || changes.Reload
			req.Dock = req.Dock || changes.Dock
		}
		l.take(req)
		sent := l.tick(ctx)
		if req.File == "" {
			sent = l.inSync()
		} else {
			sent = sent && req.File == l.source
		}
		if last != l.status {
			last = l.status
			l.d.Report(last)
		}
		if req.Reply != nil {
			req.Reply <- Result{Sent: sent, Status: l.status}
		}
		req = l.wait(ctx, requests, switched)
	}
	return nil
}

func (l *loop) wait(ctx context.Context, requests <-chan Request, switched <-chan struct{}) Request {
	next := time.Now().Add(time.Second)
	if l.port == nil && !l.openAt.IsZero() {
		next = l.openAt
	} else if l.port != nil && l.askAt.Before(next) {
		next = l.askAt
	}
	for ctx.Err() == nil {
		if !l.partsAt.IsZero() && l.partsAt.Before(next) {
			next = l.partsAt
		}
		select {
		case <-ctx.Done():
			return Request{}
		case req := <-requests:
			return req
		case <-switched:
			return Request{}
		default:
		}
		wait := time.Until(next)
		if wait <= 0 {
			break
		}
		if l.port == nil {
			select {
			case req := <-requests:
				return req
			case <-switched:
			case <-ctx.Done():
			case <-time.After(wait):
			}
			break
		}
		r, err := l.port.read(min(readStep, wait))
		if err != nil && !errors.Is(err, device.ErrTimeout) {
			l.failed(err)
			break
		}
		l.input(r)
	}
	return Request{}
}
