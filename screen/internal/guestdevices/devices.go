// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

const (
	StopWait = 8 * time.Second

	answerWait = 5 * time.Second
)

type Options struct {
	Program  func() (path, sum string, ok bool)
	Version  string
	Args     []string
	Units    func() ([]layout.Unit, []error)
	Registry interface {
		Add(module.Module) error
		On(module.ID) bool
	}
	Remember func(layout.Unit) error
	Plugged  func(vendors []uint16) ([]device.Plugged, error)
	Changed  func()
	Logf     func(string, ...any)
}

type instance interface {
	Apply(ctx context.Context, w guest.Wanted) error
	Stop(wait time.Duration) bool
}

type program interface {
	Start()
	Again()
	DevicesChanged()
	Skip(numbers []string)
	Stop(why guest.Why, wait time.Duration) bool
	Close() bool
	Sleep() error
	Wake() error
	Now() guest.Now
	Use(at guest.Place, report func(guest.Status)) (instance, error)
}

type realProgram struct{ *guest.Program }

func (p realProgram) Use(at guest.Place, report func(guest.Status)) (instance, error) {
	i, err := p.Program.Use(at, report)
	if err != nil {
		return nil, err
	}
	return i, nil
}

type Devices struct {
	o     Options
	p     program
	units *unit.Devices
	c     *core

	mu     sync.Mutex
	waits  []happened
	ids    map[string]bool
	rings  chan struct{}
	files  []chan struct{}
	timer  <-chan time.Time
	noTick func()

	gate   sync.Mutex
	barred bool
	over   chan struct{}

	missing atomic.Pointer[string]
	needs   atomic.Bool
	looked  chan struct{}
	isSeen  bool
}

func New(o Options) *Devices {
	return newDevices(o, func(o guest.Options) program { return realProgram{guest.New(o)} })
}

func newDevices(o Options, makes func(guest.Options) program) *Devices {
	d := &Devices{o: o, ids: map[string]bool{}, rings: make(chan struct{}, 1), over: make(chan struct{}), looked: make(chan struct{}), noTick: func() {}}
	path, sum, ok := o.Program()
	if !ok {
		return d
	}
	d.c = newCore(filepath.Base(path))
	d.units = unit.New(unit.Host{Add: o.Registry.Add, Remember: o.Remember, Logf: o.Logf})
	d.p = makes(guest.Options{
		Path: path, Args: o.Args, SHA256: sum, Version: o.Version, Families: families(), Logf: o.Logf,
		Changed: func(n guest.Now) { d.add(became{n}) },
		Listed:  func(run int, err error) { d.add(listed{run, err}) },
		Blamed:  func(usb string) { d.add(blamed{usb}) },
		Event:   d.event,
	})
	return d
}

func (d *Devices) event(e guest.Event) {
	switch data := e.Data.(type) {
	case guest.Found:
		d.add(found{e.Place(), data})
	case guest.Nothing:
		d.add(gone{e.Place()})
	}
}

func (d *Devices) Begin() {
	if d.p != nil {
		panics.Go(d.live)
	}
}

func (d *Devices) Switched() {
	d.addNow(func() happened {
		on := map[string]bool{}
		for id := range d.ids {
			on[id] = d.o.Registry.On(module.ID(id))
		}
		return switched{on}
	})
}

func (d *Devices) PluggedChanged() { d.add(pluggedChanged{}) }

func (d *Devices) Sleep() {
	if d.p == nil {
		return
	}
	if err := d.p.Sleep(); err != nil && d.p.Now().Phase == module.Running {
		d.o.Logf("devices: the PC sleeps before the devices are let go: %v", err)
	}
}

func (d *Devices) Wake() {
	if d.p == nil {
		return
	}
	panics.Go(func() {
		if err := d.p.Wake(); err != nil && d.p.Now().Phase == module.Running {
			d.o.Logf("devices: the wake wasn't taken: %v", err)
		}
	})
	d.PluggedChanged()
}

func (d *Devices) Pause(wait time.Duration) bool {
	if d.p == nil {
		return true
	}
	d.bars(true)
	d.add(pauseAsked{})
	return d.p.Stop(guest.WhyQuit, wait)
}

func (d *Devices) Resume() {
	if d.p != nil {
		d.bars(false)
		d.add(resumed{})
	}
}

func (d *Devices) Stop(why guest.Why, wait time.Duration) bool {
	if d.p == nil {
		return true
	}
	d.ends()
	if !d.p.Stop(why, wait) {
		return false
	}
	panics.Go(func() { d.p.Close() })
	return true
}

func (d *Devices) Missing() string {
	if name := d.missing.Load(); name != nil {
		return *name
	}
	return ""
}

func (d *Devices) FileIsThere(ctx context.Context) {
	if d.p == nil {
		return
	}
	there := make(chan struct{})
	d.mu.Lock()
	d.files = append(d.files, there)
	d.mu.Unlock()
	d.add(fileThere{})
	d.waitsFor(ctx, there)
}

func (d *Devices) NeedsFile(ctx context.Context) bool {
	if d.p == nil {
		return false
	}
	d.waitsFor(ctx, d.looked)
	return d.needs.Load()
}

func (d *Devices) waitsFor(ctx context.Context, what <-chan struct{}) {
	limit := time.NewTimer(answerWait)
	defer limit.Stop()
	select {
	case <-what:
	case <-ctx.Done():
	case <-d.over:
	case <-limit.C:
	}
}
