// SPDX-License-Identifier: GPL-2.0-or-later

package gigabyte

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

var (
	ErrBusy            = errors.New("gigabyte: the controller is still busy")
	ErrStopped         = errors.New("gigabyte: the lighting is no longer controlled")
	ErrHeld            = errors.New("gigabyte: RGB Fusion is running")
	ErrUnknownPrograms = errors.New("gigabyte: the running programs can't be listed")
)

type Deps struct {
	Open    func() (Device, error)
	Present func() (bool, error)
	Load    func() ([]ZoneLook, error)
	Running func([]string) (map[string]bool, error)
	Shown   func([]string) (map[string]bool, error)
	Status  func(Status)
	Logf    func(string, ...any)
	Poll    time.Duration
	Settle  time.Duration
	Retry   []time.Duration
}

type Status struct {
	Present   bool
	Connected bool
	Held      bool
	Refusal   device.Refusal
}

type Outcome struct {
	Sent   bool
	Status Status
}

const (
	defaultPoll   = 2 * time.Second
	defaultSettle = time.Second
	sendWait      = 10 * time.Second
)

var defaultRetry = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute}

type events struct {
	started bool
	changed bool
	resumed bool
	reload  bool
	saves   []chan Outcome
	looks   []chan Outcome
}

type place int

const (
	placeUnknown place = iota
	placeHere
	placeGone
)

type fusionState int

const (
	fusionEnded fusionState = iota
	fusionHidden
	fusionInUse
)

type Owner struct {
	d       Deps
	wait    time.Duration
	sleep   func(time.Duration)
	stopped func() bool
	wake    chan struct{}
	done    chan struct{}

	mu      sync.Mutex
	pending events

	owed      bool
	resetOwed bool
	sent      []ZoneLook
	place     place
	failed    bool
	broken    device.Refusal
	held      bool
	seen      fusionState
	clearAt   time.Time
	pollAt    time.Time
	settleAt  time.Time
	again     bool
	retryAt   time.Time
	tries     int
	reported  bool
	last      Status
	programs  string
	windows   string
	trouble   string
	listError string

	now     time.Time
	judge   device.Judge
	refusal device.Refusal
}

func NewOwner(d Deps) *Owner {
	if d.Running == nil {
		d.Running = procs.Running
	}
	if d.Shown == nil {
		d.Shown = procs.Shown
	}
	if d.Logf == nil {
		d.Logf = func(string, ...any) {}
	}
	if d.Status == nil {
		d.Status = func(Status) {}
	}
	if d.Poll <= 0 {
		d.Poll = defaultPoll
	}
	if d.Settle <= 0 {
		d.Settle = defaultSettle
	}
	if len(d.Retry) == 0 {
		d.Retry = defaultRetry
	}
	o := &Owner{d: d, wait: sendWait, sleep: time.Sleep, stopped: func() bool { return false }, wake: make(chan struct{}, 1), done: make(chan struct{})}
	o.judge.Now, o.judge.Logf = func() time.Time { return o.now }, d.Logf
	return o
}

func (o *Owner) signal(set func(*events)) {
	o.mu.Lock()
	set(&o.pending)
	o.mu.Unlock()
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

func (o *Owner) DevicesChanged() { o.signal(func(e *events) { e.changed = true }) }

func (o *Owner) Resumed() { o.signal(func(e *events) { e.resumed = true }) }

func (o *Owner) Reload() { o.signal(func(e *events) { e.reload = true }) }

func (o *Owner) Free() error {
	held, _, _, err := o.fusion()
	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", ErrUnknownPrograms, err)
	case held:
		return ErrHeld
	}
	return nil
}

func (o *Owner) Send(ctx context.Context) (Outcome, error) {
	return o.ask(ctx, func(e *events, reply chan Outcome) { e.saves = append(e.saves, reply) })
}

func (o *Owner) Look(ctx context.Context) (Outcome, error) {
	return o.ask(ctx, func(e *events, reply chan Outcome) { e.looks = append(e.looks, reply) })
}

func (o *Owner) ask(ctx context.Context, what func(*events, chan Outcome)) (Outcome, error) {
	reply := make(chan Outcome, 1)
	o.signal(func(e *events) { what(e, reply) })
	t := time.NewTimer(o.wait)
	defer t.Stop()
	select {
	case out := <-reply:
		return out, nil
	case <-ctx.Done():
		return Outcome{}, ctx.Err()
	case <-o.done:
		return Outcome{}, ErrStopped
	case <-t.C:
		return Outcome{}, ErrBusy
	}
}

func (o *Owner) Run(ctx context.Context) error {
	defer close(o.done)
	if o.d.Open == nil || o.d.Present == nil || o.d.Load == nil {
		return errors.New("gigabyte: the loop needs a way to open, find and load")
	}
	o.stopped = func() bool { return ctx.Err() != nil }
	next := time.Now()
	started := true
	for {
		t := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
		case <-o.wake:
		case <-t.C:
		}
		t.Stop()
		if ctx.Err() != nil {
			return nil
		}
		o.mu.Lock()
		ev := o.pending
		o.pending = events{}
		o.mu.Unlock()
		ev.started = started
		started = false
		next = o.step(time.Now(), ev)
	}
}

func (o *Owner) step(now time.Time, ev events) time.Time {
	o.now = now
	saving := len(ev.saves) > 0
	if ev.started || ev.resumed || saving {
		o.owe(now)
	}
	if ev.started || ev.resumed {
		o.resetOwed = true
	}
	if ev.reload && o.differs() {
		o.owe(now)
	}
	if len(ev.looks) > 0 {
		o.pollAt = now
	}
	o.watch(now, saving)
	if o.held {
		o.refusal = o.judge.See(nil)
	}
	o.find(now, ev)
	if o.owed && o.present() && !o.held && !now.Before(o.retryAt) {
		o.try(now)
	}
	o.report()
	for _, reply := range append(ev.saves, ev.looks...) {
		reply <- Outcome{Sent: !o.owed, Status: o.status()}
	}
	return o.next()
}

func (o *Owner) next() time.Time {
	next := o.pollAt
	if !o.settleAt.IsZero() && o.settleAt.Before(next) {
		next = o.settleAt
	}
	if (!o.present() || o.owed && !o.held) && o.retryAt.Before(next) {
		next = o.retryAt
	}
	return next
}

func (o *Owner) owe(now time.Time) {
	o.owed = true
	o.tries = 0
	o.retryAt = now
}

func (o *Owner) later(now time.Time) {
	o.retryAt = now.Add(o.d.Retry[min(o.tries, len(o.d.Retry)-1)])
	o.tries++
}

func (o *Owner) differs() bool {
	looks, err := o.d.Load()
	return err != nil || !slices.Equal(looks, o.sent)
}

func (o *Owner) fusion() (held, hidden bool, unseen, err error) {
	running, err := o.d.Running(procs.RGBFusion)
	if err != nil {
		return false, false, nil, err
	}
	for _, name := range procs.RGBFusion {
		if running[name] && name != procs.RGBFusionApp {
			return true, false, nil, nil
		}
	}
	if !running[procs.RGBFusionApp] {
		return false, false, nil, nil
	}
	shown, err := o.d.Shown([]string{procs.RGBFusionApp})
	if err != nil {
		return true, false, err, nil
	}
	held = shown[procs.RGBFusionApp]
	return held, !held, nil, nil
}

func (o *Owner) look() (held, known bool) {
	held, hidden, unseen, err := o.fusion()
	if err != nil {
		o.clearAt = time.Time{}
		o.logOnce(&o.programs, fmt.Sprintf("motherboard: checking the running programs: %v", err))
		return false, false
	}
	o.programs = ""
	if unseen != nil {
		o.logOnce(&o.windows, fmt.Sprintf("motherboard: looking for the window of RGB Fusion, which counts as in use until that works: %v", unseen))
	} else {
		o.windows = ""
		o.saw(held, hidden)
	}
	if held {
		o.clearAt = time.Time{}
		if !o.held {
			o.held = true
			o.d.Logf("motherboard: RGB Fusion is running; leaving the lighting to it until it closes")
		}
	}
	return held, true
}

func (o *Owner) saw(held, hidden bool) {
	before := o.seen
	o.seen = fusionEnded
	switch {
	case held:
		o.seen = fusionInUse
	case hidden:
		o.seen = fusionHidden
	}
	if hidden && before != fusionHidden {
		o.d.Logf("motherboard: RGB Fusion is running without a window, which doesn't count as in use")
	}
	if o.place != placeGone && (held || hidden && before == fusionEnded) {
		o.resetOwed = false
	}
}

func (o *Owner) present() bool { return o.place == placeHere }

func (o *Owner) missing(refused bool) {
	if refused {
		o.place = placeUnknown
		return
	}
	o.place = placeGone
	o.resetOwed = true
}

func (o *Owner) watch(now time.Time, saving bool) {
	if now.Before(o.pollAt) && !saving {
		return
	}
	o.pollAt = now.Add(o.d.Poll)
	held, known := o.look()
	if held || !known || !o.held {
		return
	}
	if !saving {
		if o.clearAt.IsZero() {
			o.clearAt = now
			return
		}
		if now.Sub(o.clearAt) < o.d.Poll {
			return
		}
	}
	o.held = false
	o.clearAt = time.Time{}
	o.d.Logf("motherboard: RGB Fusion has closed")
	o.owe(now)
}

func (o *Owner) find(now time.Time, ev events) {
	settled := !o.settleAt.IsZero() && !now.Before(o.settleAt)
	if settled {
		o.settleAt = time.Time{}
		if o.again {
			o.again = false
			o.settleAt = now.Add(o.d.Settle)
		}
	}
	list := settled || ev.started || ev.resumed || len(ev.saves) > 0
	if ev.changed {
		if o.settleAt.IsZero() {
			o.settleAt = now.Add(o.d.Settle)
			list = true
		} else {
			o.again = true
		}
	}
	if !list && (o.present() || now.Before(o.retryAt)) {
		return
	}
	was := o.present()
	is, err := o.d.Present()
	if !o.held {
		switch {
		case err != nil:
			o.refusal = o.judge.Weigh(err, ErrNotFound)
		case !is:
			o.refusal = o.judge.Weigh(ErrNotFound, ErrNotFound)
		default:
			o.refusal = o.judge.See(nil)
		}
	}
	var refused *device.LayoutError
	if errors.As(err, &refused) {
		is, err = false, nil
	}
	if err != nil {
		o.logOnce(&o.listError, fmt.Sprintf("motherboard: looking for the lighting controller: %v", err))
		if !o.present() {
			o.later(now)
		}
		return
	}
	o.listError = ""
	switch {
	case !is:
		o.missing(refused != nil)
		if was && refused == nil {
			o.d.Logf("motherboard: the lighting controller is gone")
			o.tries = 0
		}
		o.failed = false
		if o.judge.Undecided() {
			o.tries, o.retryAt = 0, now.Add(o.d.Poll)
		} else {
			o.later(now)
		}
	case !was:
		o.place = placeHere
		o.owe(now)
	case o.owed && (ev.changed || settled):
		o.retryAt = now
	}
}

type untilStopped struct {
	Device
	stopped func() bool
}

func (d untilStopped) SetFeature(report []byte) error {
	if d.stopped() {
		return ErrStopped
	}
	return d.Device.SetFeature(report)
}

func (d untilStopped) GetFeature(report []byte) error {
	if d.stopped() {
		return ErrStopped
	}
	return d.Device.GetFeature(report)
}

func (o *Owner) try(now time.Time) {
	looks, err := o.send()
	switch {
	case err == nil:
		o.owed, o.failed, o.tries, o.trouble = false, false, 0, ""
		o.sent = looks
		if len(looks) > 0 {
			o.d.Logf("motherboard: lighting of %d part(s) sent", len(looks))
		}
	case errors.Is(err, ErrHeld), errors.Is(err, ErrStopped):
	case errors.Is(err, ErrUnknownPrograms):
		o.retryAt = now.Add(o.d.Poll)
	default:
		var unread *loadError
		if !errors.As(err, &unread) {
			o.failed, o.broken = true, o.judge.Weigh(err, ErrNotFound)
		}
		if errors.Is(err, ErrNotFound) {
			var refused *device.LayoutError
			o.missing(errors.As(err, &refused))
		}
		o.logOnce(&o.trouble, fmt.Sprintf("motherboard: lighting not sent: %v", err))
		o.later(now)
	}
}

type loadError struct{ err error }

func (e *loadError) Error() string { return e.err.Error() }
func (e *loadError) Unwrap() error { return e.err }

func (o *Owner) send() (looks []ZoneLook, err error) {
	looks, err = o.d.Load()
	if err != nil {
		return nil, &loadError{err}
	}
	if len(looks) == 0 {
		return nil, nil
	}
	if err := o.clear(); err != nil {
		return nil, err
	}
	d, err := o.d.Open()
	if err != nil {
		return nil, err
	}
	gate := &untilStopped{Device: d, stopped: o.stopped}
	b := New(gate, nil)
	b.sleep = o.sleep
	defer func() {
		if cerr := b.Close(); cerr != nil {
			o.d.Logf("motherboard: closing the lighting controller: %v", cerr)
		}
	}()
	if _, err := b.ReadInfo(); err != nil {
		return nil, err
	}
	o.judge.Answered()
	if err := o.clear(); err != nil {
		return nil, err
	}
	if o.resetOwed && slices.ContainsFunc(looks, ZoneLook.moves) {
		gate.stopped = func() bool { return false }
		if err := b.ShowAfterReset(looks); err != nil {
			return nil, err
		}
		o.resetOwed = false
		o.d.Logf("motherboard: lighting sent after a reset of the controller")
	} else if err := b.Show(looks); err != nil {
		return nil, err
	}
	return looks, o.clear()
}

func (o *Owner) clear() error {
	if o.stopped() {
		return ErrStopped
	}
	held, known := o.look()
	switch {
	case !known:
		return ErrUnknownPrograms
	case held:
		return ErrHeld
	}
	return nil
}

func (o *Owner) status() Status {
	s := Status{Present: o.present(), Connected: o.present() && !o.failed && !o.held, Held: o.held, Refusal: o.refusal}
	switch {
	case s.Connected:
		s.Refusal = device.Refusal{}
	case o.failed && s.Present && !o.held:
		s.Refusal = o.broken
	}
	return s
}

func (o *Owner) report() {
	s := o.status()
	if o.stopped() || o.reported && s == o.last {
		return
	}
	o.reported, o.last = true, s
	o.d.Status(s)
}

func (o *Owner) logOnce(last *string, line string) {
	if *last != line {
		*last = line
		o.d.Logf("%s", line)
	}
}
