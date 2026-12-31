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
	hangs module.ID
}

func (f *five) isHung(id module.ID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hangs == id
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
	for until := time.Now().Add(wait); b.f.isHung(b.id); time.Sleep(slowly) {
		if !time.Now().Before(until) {
			return false
		}
	}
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
	IsRunning() bool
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
func (noProgram) IsRunning() bool                    { return false }

type story struct {
	*testing.T
	f     *five
	reg   *module.Registry
	d     besides
	host  func(module.Info) module.Host
	pause time.Duration
	n     int
	inUse func()
	hangs module.ID
}

type atTheEnd struct {
	all, hadProgram bool
	asked           int
	took            time.Duration
}

func (s *story) then(what string, do func()) {
	s.n++
	time.Sleep(time.Until(s.f.began.Add(time.Duration(s.n) * s.pause)))
	began := time.Now()
	do()
	s.f.note("%s took %v", what, time.Since(began))
}

func (s *story) both(devices func(time.Duration) bool, program func() bool) (e atTheEnd) {
	began := time.Now()
	e.hadProgram = s.d.IsRunning()
	e.all = StopTogether(func(wait time.Duration) bool {
		stopped := devices(wait)
		if e.asked++; e.asked == 1 {
			s.f.note("the devices say %v", stopped)
		}
		return stopped
	}, program, e.hadProgram)
	e.took = time.Since(began)
	return e
}

func (s *story) runs() atTheEnd {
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
	s.both(s.reg.Pause, func() bool { return s.d.Pause(StopWait) })
	s.then("the resume", func() { s.d.Resume(); s.reg.Resume() })
	s.then("another reload", s.reg.ReloadAll)
	s.n++
	time.Sleep(time.Until(s.f.began.Add(time.Duration(s.n) * s.pause)))
	s.f.mu.Lock()
	s.f.hangs = s.hangs
	s.f.mu.Unlock()
	return s.both(s.reg.Stop, func() bool { return s.d.Stop(guest.WhyQuit, StopWait) })
}

const (
	slowly = 100 * time.Millisecond
	never  = -1
)

func told(t *testing.T, hangs module.ID, fault func(*pretend), later func(*pretend)) (trace []string, end atTheEnd, r *rig) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		f := &five{began: time.Now()}
		r = newRig(t, f.modules(slowly)...)
		s := &story{T: t, f: f, reg: r.reg, d: noProgram{}, host: r.host, pause: 20 * time.Second, inUse: func() {}, hangs: hangs}
		if fault != nil {
			s.d, s.inUse = r.d, func() { later(r.p) }
			r.light(keyboardID, desktop, "#FF0000")
			r.remembers(theKeyboard)
			r.p.plugsIn(theKeyboard)
			r.p.plugsIn(theMouse)
			fault(r.p)
		}
		end = s.runs()
		synctest.Wait()
		trace = f.trace()
		f.mu.Lock()
		f.hangs = ""
		f.mu.Unlock()
		time.Sleep(time.Minute)
		r.p.set(func() { r.p.hangs = false; r.p.isFlooding = false })
		r.quits()
		time.Sleep(2 * time.Hour)
	})
	return trace, end, r
}

func TestTheOtherDevicesNoticeNothing(t *testing.T) {
	alone := map[module.ID][]string{}
	for hangs, want := range map[module.ID]atTheEnd{"": {all: true, asked: 1, took: 500 * time.Millisecond}, "g703": {asked: 1, took: module.StopWait}} {
		trace, end, _ := told(t, hangs, nil, nil)
		if len(trace) < 40 || end != want {
			t.Fatalf("%q hangs: %+v, want %+v, and the story: %q", hangs, end, want, trace)
		}
		alone[hangs] = trace
	}
	seen := map[bool]bool{}
	nothing := func(*pretend) {}
	unplugged := func(p *pretend) { p.unplugs(theKeyboard); p.unplugs(theMouse) }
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
		starts       int
	}{
		"all well":                   {nothing, nothing, false, 0},
		"missing":                    {func(p *pretend) { p.noFile = true }, nothing, false, 0},
		"another file":               {func(p *pretend) { p.refuses = guest.CauseChanged }, nothing, false, 0},
		"not run by Windows":         {func(p *pretend) { p.refuses = guest.CauseRefused }, nothing, false, 0},
		"never answers hello":        {func(p *pretend) { p.deaf = 15 * time.Second }, nothing, false, 0},
		"ends at once each time":     {func(p *pretend) { p.deaf = time.Millisecond }, nothing, false, 0},
		"ends at one device":         {func(p *pretend) { p.bad = keyboardID }, nothing, false, 0},
		"ends in a list":             {func(p *pretend) { p.bad = keyboardUSB }, nothing, false, 0},
		"ends in the middle":         {nothing, func(p *pretend) { p.dies(guest.CauseEnded, false) }, false, 0},
		"stops answering":            {func(p *pretend) { p.slow = 1500 * time.Millisecond }, inUse(func(u *used) { u.says(says("silent", "")) }), false, 0},
		"never lets go of a device":  {nothing, inUse(func(u *used) { u.isStuck = true }), false, 0},
		"can't be ended":             {nothing, func(p *pretend) { p.set(func() { p.hangs = true }) }, true, 0},
		"sends lines without an end": {nothing, func(p *pretend) { p.set(func() { p.isFlooding = true }); go p.floods() }, false, 0},
		"nothing is plugged in":      {unplugged, nothing, false, never},
		"the last one is unplugged":  {nothing, unplugged, false, 1},
	} {
		for hangs, alone := range alone {
			trace, end, r := told(t, hangs, c.fault, c.later)
			if !slices.Equal(trace, alone) {
				t.Errorf("%s, %q hangs: the others notice it\n%s\nand alone\n%s", name, hangs, strings.Join(trace, "\n"), strings.Join(alone, "\n"))
			}
			want := atTheEnd{all: hangs == "" && !c.cantEnd, hadProgram: end.hadProgram, asked: 1, took: 500 * time.Millisecond}
			switch {
			case c.cantEnd:
				want.took = StopWait
			case hangs != "" && end.hadProgram:
				want.took, want.asked = module.StopWait+onceMoreWait, 2
			case hangs != "":
				want.took = module.StopWait
			}
			if end != want {
				t.Errorf("%s, %q hangs: %+v, want %+v", name, hangs, end, want)
			}
			if n := r.p.started(); (n == 0) != (c.starts == never) || c.starts > 0 && n != c.starts {
				t.Errorf("%s: the program was started %d times", name, n)
			}
			if c.starts != 0 && end.hadProgram {
				t.Errorf("%s: the program runs at the end", name)
			}
			seen[end.hadProgram] = true
		}
	}
	if len(seen) != 2 {
		t.Errorf("a stop with and one without a program: %v", seen)
	}
}
