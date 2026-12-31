// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type five struct {
	mu    sync.Mutex
	began time.Time
	calls []string
}

func (f *five) note(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("%8v  %s", time.Since(f.began), fmt.Sprintf(format, args...)))
}

func (f *five) trace() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := slices.Clone(f.calls)
	slices.Sort(out)
	return out
}

func (f *five) modules(slow time.Duration) (out []module.Module) {
	for n, id := range []module.ID{"kb7", "g703", "displaypad", "everest", "motherboard"} {
		out = append(out, builtIn{f, id, n, slow})
	}
	return out
}

type builtIn struct {
	f    *five
	id   module.ID
	n    int
	slow time.Duration
}

func (b builtIn) Info() module.Info                              { return module.Info{ID: b.id, Name: string(b.id), Order: b.n} }
func (b builtIn) Identify([]device.HIDCollection) []module.Model { return nil }

func (b builtIn) Start(context.Context, module.Host) (module.Instance, error) {
	b.f.note("%s starts", b.id)
	time.Sleep(time.Duration(b.n+1) * b.slow)
	return b, nil
}

func (b builtIn) Reload()         { b.f.note("%s reloads", b.id) }
func (b builtIn) Resumed()        { b.f.note("%s hears of the wake", b.id) }
func (b builtIn) DevicesChanged() { b.f.note("%s hears of USB", b.id) }

func (b builtIn) Stop(wait time.Duration) bool {
	b.f.note("%s stops within %v", b.id, wait)
	time.Sleep(time.Duration(b.n+1) * b.slow)
	return true
}

type besides interface {
	Begin()
	Switched()
	PluggedChanged()
	Sleep()
	Wake()
	Pause(time.Duration) bool
	Resume()
	Stop(guest.Why, time.Duration) bool
}

type noProgram struct{}

func (noProgram) Begin()                             {}
func (noProgram) Switched()                          {}
func (noProgram) PluggedChanged()                    {}
func (noProgram) Sleep()                             {}
func (noProgram) Wake()                              {}
func (noProgram) Pause(time.Duration) bool           { return true }
func (noProgram) Resume()                            {}
func (noProgram) Stop(guest.Why, time.Duration) bool { return true }

type story struct {
	*testing.T
	f     *five
	reg   *module.Registry
	d     besides
	host  func(module.Info) module.Host
	pause time.Duration
	n     int
	inUse func()
}

func (s *story) then(what string, do func()) {
	s.n++
	time.Sleep(time.Until(s.f.began.Add(time.Duration(s.n) * s.pause)))
	began := time.Now()
	do()
	s.f.note("%s took %v", what, time.Since(began))
}

func (s *story) both(devices, program func() bool) (stopped, ended bool) {
	over := make(chan bool, 1)
	go func() { over <- program() }()
	stopped = devices()
	s.f.note("the devices say %v", stopped)
	return stopped, <-over
}

func (s *story) runs() (ended bool) {
	s.Helper()
	s.then("the start", func() {
		s.reg.Start(context.Background(), s.host)
		s.reg.OnSwitch(s.d.Switched)
		s.d.Begin()
	})
	s.then("a reload", s.reg.ReloadAll)
	s.then("a USB change", func() { s.reg.DevicesChanged(); s.d.PluggedChanged() })
	s.inUse()
	s.n++
	time.Sleep(time.Until(s.f.began.Add(time.Duration(s.n) * s.pause)))
	s.d.Sleep()
	s.then("the wake", func() { s.reg.Resumed(); s.d.Wake() })
	for _, on := range []bool{false, true} {
		s.then("one device", func() {
			if err := s.reg.SetOn("displaypad", on, module.StopWait); err != nil {
				s.Error(err)
			}
		})
	}
	s.then("a new name", func() {
		if err := s.reg.Rename("g703", "my mouse"); err != nil {
			s.Error(err)
		}
	})
	s.n++
	time.Sleep(time.Until(s.f.began.Add(time.Duration(s.n) * s.pause)))
	s.both(func() bool { return s.reg.Pause(module.StopWait) }, func() bool { return s.d.Pause(StopWait) })
	s.then("the resume", func() { s.d.Resume(); s.reg.Resume() })
	s.then("another reload", s.reg.ReloadAll)
	s.n++
	time.Sleep(time.Until(s.f.began.Add(time.Duration(s.n) * s.pause)))
	_, ended = s.both(func() bool { return s.reg.Stop(module.StopWait) }, func() bool { return s.d.Stop(guest.WhyQuit, StopWait) })
	return ended
}

const slowly = 100 * time.Millisecond

func told(t *testing.T, fault func(*pretend), later func(*pretend)) (trace []string, ended bool, r *rig) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		f := &five{began: time.Now()}
		r = newRig(t, f.modules(slowly)...)
		s := &story{T: t, f: f, reg: r.reg, d: noProgram{}, host: r.host, pause: 20 * time.Second, inUse: func() {}}
		if fault != nil {
			s.d, s.inUse = r.d, func() { later(r.p) }
			r.light(keyboardID, desktop, "#FF0000")
			r.p.plugsIn(theKeyboard)
			r.p.plugsIn(theMouse)
			fault(r.p)
		}
		ended = s.runs()
		trace = f.trace()
		r.p.set(func() { r.p.hangs = false; r.p.isFlooding = false })
		r.quits()
		time.Sleep(2 * time.Hour)
	})
	return trace, ended, r
}

func TestTheOtherDevicesNoticeNothing(t *testing.T) {
	alone, _, _ := told(t, nil, nil)
	if len(alone) < 40 {
		t.Fatalf("the story is short: %q", alone)
	}
	nothing := func(*pretend) {}
	inUse := func(what func(*used)) func(*pretend) {
		return func(p *pretend) {
			p.set(func() {
				if len(p.uses) != 2 {
					t.Errorf("%d devices are in use", len(p.uses))
				}
				for _, u := range p.uses {
					what(u)
				}
			})
		}
	}
	for name, c := range map[string]struct {
		fault, later func(*pretend)
		cantEnd      bool
	}{
		"all well":                   {nothing, nothing, false},
		"missing":                    {func(p *pretend) { p.noFile = true }, nothing, false},
		"another file":               {func(p *pretend) { p.refuses = guest.CauseChanged }, nothing, false},
		"not run by Windows":         {func(p *pretend) { p.refuses = guest.CauseRefused }, nothing, false},
		"never answers hello":        {func(p *pretend) { p.deaf = 15 * time.Second }, nothing, false},
		"ends at once each time":     {func(p *pretend) { p.deaf = time.Millisecond }, nothing, false},
		"ends in the middle":         {nothing, func(p *pretend) { p.dies(guest.CauseEnded, false) }, false},
		"stops answering":            {func(p *pretend) { p.slow = 1500 * time.Millisecond }, inUse(func(u *used) { u.says(says("silent", "")) }), false},
		"never lets go of a device":  {nothing, inUse(func(u *used) { u.isStuck = true }), false},
		"can't be ended":             {nothing, func(p *pretend) { p.set(func() { p.hangs = true }) }, true},
		"sends lines without an end": {nothing, func(p *pretend) { p.set(func() { p.isFlooding = true }); go p.floods() }, false},
	} {
		trace, ended, r := told(t, c.fault, c.later)
		if !slices.Equal(trace, alone) {
			t.Errorf("%s: the others notice it\n%s\nand alone\n%s", name, strings.Join(trace, "\n"), strings.Join(alone, "\n"))
		}
		if ended == c.cantEnd {
			t.Errorf("%s: the stop says %v", name, ended)
		}
		if r.p.started() == 0 {
			t.Errorf("%s: the program was never started", name)
		}
	}
}
