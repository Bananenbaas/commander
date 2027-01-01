// SPDX-License-Identifier: GPL-2.0-or-later

package unit

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

const (
	listOrder  = 50
	answerWait = 5 * time.Second
	keepWait   = time.Second
)

var errStopped = errors.New("unit: the device was turned off")

type Device struct {
	info   module.Info
	hidden atomic.Bool
	wake   chan struct{}

	remember func(layout.Unit) error
	logf     func(string, ...any)

	mu       sync.Mutex
	kept     layout.Unit
	isUnkept bool
	keeping  chan struct{}

	unit     layout.Unit
	link     Link
	lost     device.Refusal
	linkNo   int
	uses     int
	hears    int
	status   Status
	statuses int
	wasApart bool
	rev      int64
	drop     context.CancelFunc
	runs     bool
	report   func(any)
}

func newDevice(u layout.Unit, remember func(layout.Unit) error, logf func(string, ...any)) *Device {
	return &Device{
		info:     module.Info{ID: module.ID(u.ID), Name: u.Name, Lead: leadOf(u), Order: listOrder},
		wake:     make(chan struct{}, 1),
		unit:     u,
		remember: remember,
		logf:     logf,
		kept:     u,
	}
}

func (d *Device) isBehind() bool { return d.isUnkept || !reflect.DeepEqual(d.unit, d.kept) }

func (d *Device) startKeeping(isFound bool) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.isUnkept = d.isUnkept || isFound
	if d.keeping != nil || !d.isBehind() {
		return false
	}
	d.keeping = make(chan struct{})
	return true
}

func (d *Device) keep() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.isBehind() {
		d.isUnkept, d.kept = false, d.unit
		d.write(d.unit)
	}
	close(d.keeping)
	d.keeping = nil
}

func (d *Device) waitKept(wait time.Duration) {
	d.mu.Lock()
	keeping := d.keeping
	d.mu.Unlock()
	if keeping == nil {
		return
	}
	select {
	case <-keeping:
	case <-time.After(wait):
	}
}

func (d *Device) write(u layout.Unit) {
	d.mu.Unlock()
	defer d.mu.Lock()
	if err := d.remember(u); err != nil {
		d.logf("%s: not remembered: %v", u.ID, err)
	}
}

func withEmpty(u layout.Unit, isEmpty func(layout.UnitZone) bool) layout.Unit {
	u.Parts = slices.Clone(u.Parts)
	for i := range u.Parts {
		zones := slices.Clone(u.Parts[i].Zones)
		for j := range zones {
			zones[j].Empty = isEmpty(zones[j])
		}
		u.Parts[i].Zones = zones
	}
	return u
}

func withLightsOf(u layout.Unit, l Lights) layout.Unit {
	return withEmpty(u, func(z layout.UnitZone) bool { return !slices.Contains(l.Zones, z.ID) })
}

func withEmptyOf(u, was layout.Unit) layout.Unit {
	part, _ := was.Lighting()
	return withEmpty(u, func(z layout.UnitZone) bool {
		return slices.ContainsFunc(part.Zones, func(o layout.UnitZone) bool { return o.ID == z.ID && o.Empty })
	})
}

func leadOf(u layout.Unit) string {
	kind := strings.ReplaceAll(u.Kind, "_", " ")
	if u.Wireless {
		kind = "wireless " + kind
	}
	return u.Maker + " " + u.Name + " · " + kind
}

func (d *Device) Info() module.Info { return d.info }

func (d *Device) Hidden() bool { return d.hidden.Load() }

func (d *Device) Identify([]device.HIDCollection) []module.Model { return nil }

func (d *Device) Start(ctx context.Context, h module.Host) (module.Instance, error) {
	if h.Logf == nil {
		h.Logf = func(string, ...any) {}
	}
	if h.Report == nil {
		h.Report = func(any) {}
	}
	if h.Running == nil {
		h.Running = procs.Running
	}
	ctx, cancel := context.WithCancel(ctx)
	i := &Instance{d: d, cancel: cancel, done: make(chan struct{}), requests: make(chan request), ending: make(chan struct{}, 1)}
	d.mu.Lock()
	d.runs, d.report = true, h.Report
	d.mu.Unlock()
	l := &loop{i: i, d: d, h: h, ctx: ctx, isStale: true}
	panics.Go(l.run)
	return i, nil
}

func (d *Device) replace(u layout.Unit, l Link) {
	if !u.Shown() {
		l = nil
	}
	d.hidden.Store(!u.Shown())
	d.relink(func() { d.unit, d.link, d.lost = withEmptyOf(u, d.unit), l, device.Refusal{} })
}

func (d *Device) gone() { d.relink(func() { d.link, d.lost = nil, device.Refusal{} }) }

func (d *Device) isLost(why device.Refusal) {
	d.mu.Lock()
	same := d.link == nil && d.lost == why
	d.mu.Unlock()
	if !same {
		d.relink(func() { d.link, d.lost = nil, why })
	}
}

func (d *Device) statusNow() Status {
	if d.link == nil {
		return Status{Refusal: d.lost}
	}
	return d.status
}

func (d *Device) relink(change func()) {
	d.mu.Lock()
	change()
	d.linkNo++
	d.hears, d.status, d.wasApart = 0, Status{}, true
	drop, report, status := d.drop, d.report, d.statusNow()
	if d.runs {
		report = nil
	}
	d.drop = nil
	d.mu.Unlock()
	if drop != nil {
		drop()
	}
	d.ring()
	if report != nil {
		report(status)
	}
}

func (d *Device) ring() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *Device) hear(linkNo int, drop context.CancelFunc) (use int, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.linkNo != linkNo {
		return 0, false
	}
	d.uses++
	d.hears, d.status, d.drop = d.uses, Status{}, drop
	return d.uses, true
}

func (d *Device) deafen(use int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hears == use {
		d.hears, d.status, d.drop = 0, Status{}, nil
	}
}

func (d *Device) see(use int, st Status) {
	d.mu.Lock()
	heard := d.hears == use
	if heard {
		d.status = st
		if st.Ready() && st.Read.Lights != nil {
			d.unit = withLightsOf(d.unit, *st.Read.Lights)
		}
		d.statuses++
		d.wasApart = d.wasApart || !st.Ready() || st.OnlyReads
	}
	d.mu.Unlock()
	if heard {
		d.ring()
	}
}

func (d *Device) leave() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hears, d.status, d.drop, d.runs = 0, Status{}, nil, false
}

func (d *Device) nextRev() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rev++
	return d.rev
}

type now struct {
	unit     layout.Unit
	link     Link
	linkNo   int
	status   Status
	statuses int
}

func (d *Device) now() now {
	d.mu.Lock()
	defer d.mu.Unlock()
	return now{d.unit, d.link, d.linkNo, d.statusNow(), d.statuses}
}

func (d *Device) apart() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	was := d.wasApart
	d.wasApart = false
	return was
}

func (n now) hasProfile() bool { return !n.unit.ReadOnly() && n.status.hasProfile() }

type request struct {
	file  string
	reply chan bool
}

type Instance struct {
	d        *Device
	cancel   context.CancelFunc
	done     chan struct{}
	requests chan request
	reload   atomic.Bool
	ending   chan struct{}
	used     Link

	game, file string
}

func (i *Instance) View() View {
	i.d.mu.Lock()
	defer i.d.mu.Unlock()
	v := View{Unit: i.d.unit, Status: i.d.statusNow(), Game: i.game, File: i.file}
	if v.Status.OnlyReads {
		v.Unit.Access = layout.UnitReads
	}
	return v
}

func (i *Instance) Reload() {
	i.reload.Store(true)
	i.d.ring()
}

func (i *Instance) Send(ctx context.Context, file string) (sent bool, st Status, err error) {
	wait, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	r := request{file, make(chan bool, 1)}
	select {
	case i.requests <- r:
	case <-i.done:
		return false, Status{}, errStopped
	case <-wait.Done():
		i.Reload()
		return false, i.View().Status, ctx.Err()
	}
	select {
	case sent = <-r.reply:
		return sent, i.View().Status, nil
	case <-i.done:
		return false, Status{}, errStopped
	case <-wait.Done():
		return false, i.View().Status, ctx.Err()
	}
}

func (i *Instance) Stop(wait time.Duration) bool {
	i.cancel()
	until := time.Now().Add(wait)
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-i.done:
	case <-t.C:
		return false
	}
	select {
	case i.ending <- struct{}{}:
	case <-t.C:
		return false
	}
	defer func() { <-i.ending }()
	if i.used != nil && !i.used.Release(max(0, time.Until(until))) {
		return false
	}
	i.used = nil
	i.d.waitKept(min(keepWait, max(0, time.Until(until))))
	return true
}
