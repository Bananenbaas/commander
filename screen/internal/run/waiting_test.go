// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

type presses struct {
	mu      sync.Mutex
	results map[string][]error
	lines   []string
}

func (r *presses) tap(s *Steps, button string, steps ...action.Step) {
	s.Tap(steps, action.Press{Report: func(err error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.results[button] = append(r.results[button], err)
	}}, button)
}

func (r *presses) want(t *testing.T, button string, want ...error) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !slices.EqualFunc(r.results[button], want, errors.Is) {
		t.Errorf("%s reported %v, want %v", button, r.results[button], want)
	}
}

func (r *presses) wantLines(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !slices.Equal(r.lines, want) {
		t.Errorf("logged %q, want %q", r.lines, want)
	}
}

func crowded(t *testing.T, f func(t *testing.T, p *timedPC, s *Steps, r *presses)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		p := &timedPC{start: time.Now(), down: map[action.Key]bool{}}
		r := &presses{results: map[string][]error{}}
		s := StartSteps(&action.Executor{Keys: action.NewKeys(p), L: p}, func(format string, args ...any) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.lines = append(r.lines, fmt.Sprintf(format, args...))
		})
		f(t, p, s, r)
		if !s.Stop(time.Minute) {
			t.Error("the runner did not stop")
		}
		p.wantDown(t, "after the stop")
	})
}

func program(name string) action.Step { return action.Run{Program: name} }

func fill(s *Steps, r *presses) (ran []string) {
	r.tap(s, "slow", wait(time.Minute))
	for i := range maxWaiting {
		name := fmt.Sprintf("button %d", i)
		r.tap(s, name, program(name))
		ran = append(ran, "1m0s run "+name)
	}
	return ran
}

func TestAtMostEightMacrosWait(t *testing.T) {
	crowded(t, func(t *testing.T, p *timedPC, s *Steps, r *presses) {
		ran := fill(s, r)
		r.tap(s, "one more", program("one more"))
		r.want(t, "one more", errTooMany)
		time.Sleep(2 * time.Minute)
		p.want(t, ran...)
		r.want(t, "slow", nil)
		r.want(t, "button 7", nil)
		r.tap(s, "one more", program("one more"))
		synctest.Wait()
		r.want(t, "one more", errTooMany, nil)
	})
}

func TestOneMacroOfAButtonWaits(t *testing.T) {
	crowded(t, func(t *testing.T, p *timedPC, s *Steps, r *presses) {
		for range 4 {
			r.tap(s, "a", program("a"), wait(time.Second))
		}
		r.want(t, "a", errTooMany, errTooMany)
		r.tap(s, "b", program("b"))
		time.Sleep(1500 * time.Millisecond)
		r.tap(s, "a", program("a"))
		time.Sleep(time.Minute)
		p.want(t, "0s run a", "1.02s run a", "2.04s run b", "2.04s run a")
		r.want(t, "a", errTooMany, errTooMany, nil, nil, nil)
	})
}

func TestAFullQueueHoldsUpNoHeldButton(t *testing.T) {
	crowded(t, func(t *testing.T, p *timedPC, s *Steps, r *presses) {
		fill(s, r)
		var want []string
		for range 3 * maxWaiting {
			s.hold(action.N)
			s.letGo(action.N)
			want = append(want, "0s down N", "0s up N")
		}
		s.hold(action.B)
		s.Release("let go")
		synctest.Wait()
		p.want(t, append(want, "0s down B", "0s up B")...)
	})
}

func TestABurstOfPressesIsOneLineInTheLog(t *testing.T) {
	crowded(t, func(t *testing.T, p *timedPC, s *Steps, r *presses) {
		for range 100 {
			r.tap(s, "a", wait(time.Second))
			r.tap(s, "b", wait(time.Second))
			time.Sleep(50 * time.Millisecond)
		}
		r.wantLines(t, "b: "+errTooMany.Error())
		time.Sleep(time.Minute)
		for range 5 {
			r.tap(s, "b", wait(time.Second))
		}
		r.wantLines(t, "b: "+errTooMany.Error(), "b: "+errTooMany.Error())
	})
}

func TestAPressThatIsLeftOutFlipsNoState(t *testing.T) {
	for taps, wantOn := range map[int]bool{1: false, 2: true, 3: true} {
		test(t, func(h *harness) {
			cfg := litConfig(t)
			for pi := range cfg.Profiles {
				for bi := range cfg.Profiles[pi].Buttons {
					if b := &cfg.Profiles[pi].Buttons[bi]; b.Position == 11 {
						b.Action = macro(wait(time.Minute))
					}
				}
			}
			h.lit(cfg)
			var touches []item
			for range taps {
				touches = append(touches, tap(11)...)
			}
			h.scripts = [][]item{touches}
			h.onPoll[2] = h.cancel
			h.run(cfg)
			if got := h.gearAt(3900 * time.Millisecond); got != wantOn {
				h.t.Errorf("%d taps: gear on = %v, want %v", taps, got, wantOn)
			}
		})
	}
}

func TestALogThatHangsHoldsUpNoHeldButton(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &timedPC{start: time.Now(), down: map[action.Key]bool{}}
		disk := make(chan struct{})
		s := StartSteps(&action.Executor{Keys: action.NewKeys(p), L: p}, func(string, ...any) { <-disk })
		s.hold(action.N)
		pressed := make(chan struct{})
		go func() {
			defer close(pressed)
			for range 3 {
				s.tap(wait(time.Minute))
			}
			s.letGo(action.N)
		}()
		time.Sleep(time.Second)
		p.want(t, "0s down N", "0s up N")
		close(disk)
		<-pressed
		s.Stop(time.Minute)
	})
}
