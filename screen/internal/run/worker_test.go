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
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type timedPC struct {
	mu    sync.Mutex
	start time.Time
	log   []string
	down  map[action.Key]bool
	stuck chan struct{}
}

func (p *timedPC) add(what string) {
	p.log = append(p.log, fmt.Sprintf("%v %s", time.Since(p.start), what))
}

func (p *timedPC) Down(k action.Key) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down[k] = true
	p.add("down " + keyName(k))
	return nil
}

func (p *timedPC) Up(k action.Key) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.down, k)
	p.add("up " + keyName(k))
	return nil
}

func (p *timedPC) Run(program string, _ []string) error {
	p.mu.Lock()
	p.add("run " + program)
	p.mu.Unlock()
	if p.stuck != nil {
		<-p.stuck
	}
	return nil
}

func (p *timedPC) Open(string) error { return nil }

func (p *timedPC) want(t *testing.T, want ...string) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.Equal(p.log, want) {
		t.Errorf("happened\n got %q\nwant %q", p.log, want)
	}
}

func (p *timedPC) wantDown(t *testing.T, when string, want ...action.Key) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.down) != len(want) {
		t.Errorf("%s: %v down, want %v", when, p.down, want)
	}
	for _, k := range want {
		if !p.down[k] {
			t.Errorf("%s: %s is not down", when, keyName(k))
		}
	}
}

func timed(t *testing.T, f func(t *testing.T, p *timedPC, s *Steps)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		p := &timedPC{start: time.Now(), down: map[action.Key]bool{}}
		s := StartSteps(&action.Executor{Keys: action.NewKeys(p), L: p}, t.Logf)
		f(t, p, s)
		if !s.Stop(time.Minute) {
			t.Error("the runner did not stop")
		}
		p.wantDown(t, "after the stop")
	})
}

func macro(steps ...action.Step) []action.Step { return steps }

func wait(d time.Duration) action.Wait { return action.Wait{D: d} }

func (s *Steps) hold(k action.Key)  { s.HoldDown(chord(k), action.Press{}, "hold "+keyName(k)) }
func (s *Steps) letGo(k action.Key) { s.HoldUp(action.Press{}, "hold "+keyName(k)) }

func (s *Steps) tap(steps ...action.Step) { s.Tap(steps, action.Press{}, "macro") }

func TestAHeldButtonDoesNotWaitForAMacro(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, s *Steps) {
		s.tap(chord(action.A), wait(10*time.Second), chord(action.B))
		time.Sleep(time.Second)
		s.hold(action.N)
		time.Sleep(time.Second)
		s.letGo(action.N)
		time.Sleep(20 * time.Second)
		p.want(t, "0s down A", "40ms up A", "1s down N", "2s up N", "10.08s down B", "10.12s up B")
	})
}

func TestLettingEverythingGoDoesNotWaitForAMacro(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, s *Steps) {
		s.hold(action.N)
		s.tap(wait(10*time.Second), chord(action.B))
		time.Sleep(time.Second)
		s.Release("let go")
		time.Sleep(20 * time.Second)
		p.want(t, "0s down N", "1s up N", "10.02s down B", "10.06s up B")
	})
}

func TestHeldButtonsKeepTheirOrder(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, s *Steps) {
		s.tap(wait(time.Minute))
		var want []string
		for range 20 {
			s.hold(action.A)
			s.hold(action.B)
			s.letGo(action.A)
			s.letGo(action.B)
			want = append(want, "0s down A", "0s down B", "0s up A", "0s up B")
		}
		synctest.Wait()
		p.want(t, want...)
	})
}

func TestMacrosRunOneAfterTheOther(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, s *Steps) {
		s.tap(chord(action.A), wait(time.Second), chord(action.A))
		s.tap(chord(action.B), chord(action.B))
		s.tap(chord(action.C))
		time.Sleep(time.Minute)
		p.want(t, "0s down A", "40ms up A", "1.08s down A", "1.12s up A",
			"1.12s down B", "1.16s up B", "1.18s down B", "1.22s up B", "1.22s down C", "1.26s up C")
	})
}

func TestAStopEndsAMacroThatWaits(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, s *Steps) {
		var got error
		s.Tap(macro(chord(action.A), wait(time.Minute), chord(action.B)), action.Press{Report: func(err error) { got = err }}, "macro")
		synctest.Wait()
		s.tap(chord(action.C))
		s.hold(action.N)
		time.Sleep(time.Second)
		began := time.Now()
		if !s.Stop(5 * time.Second) {
			t.Error("the runner did not stop")
		}
		if d := time.Since(began); d != 0 {
			t.Errorf("the stop took %v", d)
		}
		if !errors.Is(got, action.ErrStopped) {
			t.Errorf("the macro reported %v, want %v", got, action.ErrStopped)
		}
		time.Sleep(2 * time.Minute)
		p.want(t, "0s down A", "0s down N", "40ms up A", "1s up N")
	})
}

func TestAMacroStoppedDuringAKeyLetsItGo(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, s *Steps) {
		s.tap(chord(action.LCtrl, action.A), chord(action.B))
		time.Sleep(10 * time.Millisecond)
		p.wantDown(t, "during the key", action.LCtrl, action.A)
		if !s.Stop(5 * time.Second) {
			t.Error("the runner did not stop")
		}
		p.want(t, "0s down LCtrl", "0s down A", "10ms up A", "10ms up LCtrl")
	})
}

func TestAStuckStepDoesNotHoldUpTheStop(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, s *Steps) {
		p.stuck = make(chan struct{})
		s.hold(action.N)
		synctest.Wait()
		s.tap(action.Run{Program: "slow"}, chord(action.B))
		time.Sleep(time.Second)
		if s.Stop(5 * time.Second) {
			t.Error("the runner says it stopped while a step still runs")
		}
		p.wantDown(t, "after the stop")
		close(p.stuck)
		if !s.Stop(5 * time.Second) {
			t.Error("the runner did not stop once the step was done")
		}
		time.Sleep(time.Minute)
		p.want(t, "0s down N", "0s run slow", "1s up N")
	})
}

func TestNothingRunsAfterTheStop(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, s *Steps) {
		s.Stop(0)
		s.hold(action.N)
		s.tap(chord(action.A))
		time.Sleep(time.Minute)
		p.want(t)
	})
}

func TestAKeyThatIsHeldAndPressedByAMacro(t *testing.T) {
	const a = action.A
	for name, tt := range map[string]struct {
		do   func(s *Steps)
		want []string
	}{
		"the macro ends first": {func(s *Steps) {
			s.hold(a)
			synctest.Wait()
			s.tap(chord(a))
			time.Sleep(time.Second)
			s.letGo(a)
		}, []string{"0s down A", "0s down A", "1s up A"}},
		"the button is let go first": {func(s *Steps) {
			s.hold(a)
			synctest.Wait()
			s.tap(chord(a))
			time.Sleep(10 * time.Millisecond)
			s.letGo(a)
		}, []string{"0s down A", "0s down A", "40ms up A"}},
		"held during the macro": {func(s *Steps) {
			s.tap(chord(a))
			time.Sleep(10 * time.Millisecond)
			s.hold(a)
			time.Sleep(time.Second)
			s.letGo(a)
		}, []string{"0s down A", "10ms down A", "1.01s up A"}},
		"held and let go during the macro": {func(s *Steps) {
			s.tap(chord(a))
			time.Sleep(10 * time.Millisecond)
			s.hold(a)
			s.letGo(a)
		}, []string{"0s down A", "10ms down A", "40ms up A"}},
		"everything let go during the macro": {func(s *Steps) {
			s.hold(a)
			synctest.Wait()
			s.tap(chord(a))
			time.Sleep(10 * time.Millisecond)
			s.Release("let go")
		}, []string{"0s down A", "0s down A", "40ms up A"}},
		"two buttons": {func(s *Steps) {
			s.holdAs("one", a)
			s.holdAs("two", a)
			time.Sleep(time.Second)
			s.letGoAs("one")
			time.Sleep(time.Second)
			s.letGoAs("two")
		}, []string{"0s down A", "0s down A", "2s up A"}},
	} {
		t.Run(name, func(t *testing.T) {
			timed(t, func(t *testing.T, p *timedPC, s *Steps) {
				tt.do(s)
				time.Sleep(time.Minute)
				p.wantDown(t, "in the end")
				p.want(t, tt.want...)
			})
		})
	}
}

func TestHoldingDuringAMacroOnTheKB7(t *testing.T) {
	test(t, func(h *harness) {
		h.scripts = [][]item{{touch(8, true), idleFor(500 * time.Millisecond), touch(5, true), idleFor(500 * time.Millisecond), touch(5, false)}}
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0", "down A", "up A", "down LCtrl", "down A", "up A", "up LCtrl",
			"poll", "down B", "up B", "poll", "poll", "close")
	})
}

func TestAProfileSwitchDoesNotWaitForAMacro(t *testing.T) {
	test(t, func(h *harness) {
		h.scripts = [][]item{{touch(8, true), idleFor(10 * time.Millisecond), touch(5, true),
			event(proto.ProfileChanged{Profile: 0}), idleFor(100 * time.Millisecond), touch(3, true)}}
		h.onPoll[1] = func() { h.running[game] = true }
		h.onPoll[3] = h.cancel
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0", "down A", "down LCtrl", "down A", "up LCtrl", "up A",
			"poll", "switch 2", "down B", "up B", "down A", "up A", "poll", "poll", "close")
	})
}

func TestAMacroThatSwitchesTheGameProfileGoesOn(t *testing.T) {
	test(t, func(h *harness) {
		h.sw = gameswitch.New(gameswitch.LeadNone)
		cfg := testConfig()
		for i := range cfg.Profiles {
			if cfg.Profiles[i].Number == 0 {
				cfg.Profiles[i].Buttons = append(cfg.Profiles[i].Buttons,
					tapButton(9, action.SwitchGame{Name: game}, wait(3*time.Second), chord(action.N)))
			}
		}
		h.scripts = [][]item{tap(9)}
		h.onPoll[3] = h.cancel
		h.run(cfg)
		h.want("poll", "open", "notify", "fresh 0", "switch 2", "poll", "down N", "up N", "poll", "poll", "close")
	})
}
