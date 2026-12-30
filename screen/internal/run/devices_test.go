// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

type weakPC struct {
	*timedPC
	refuses action.Key
}

func (w *weakPC) Down(k action.Key) error {
	if k == w.refuses {
		return errors.New("the key did not go down")
	}
	return w.timedPC.Down(k)
}

func twoDevices(t *testing.T, f func(p *weakPC, kb7, pad *Steps)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		p := &weakPC{timedPC: &timedPC{start: time.Now(), down: map[action.Key]bool{}}}
		var both []*Steps
		keys := action.NewKeys(p)
		for range 2 {
			both = append(both, StartSteps(&action.Executor{Keys: keys, L: p}, t.Logf))
		}
		f(p, both[0], both[1])
		for _, s := range both {
			if !s.Stop(time.Minute) {
				t.Error("a runner did not stop")
			}
		}
		p.wantDown(t, "after both stopped")
	})
}

func (s *Steps) holdAs(button string, keys ...action.Key) {
	s.HoldDown(chord(keys...), action.Press{}, button)
	synctest.Wait()
}

func (s *Steps) letGoAs(button string) {
	s.HoldUp(action.Press{}, button)
	synctest.Wait()
}

func TestAnotherDeviceLeavesAHeldKeyDown(t *testing.T) {
	for name, do := range map[string]func(pad *Steps){
		"a macro on the other device": func(pad *Steps) { pad.tap(chord(action.N)); time.Sleep(time.Second) },
		"held there too, and let go":  func(pad *Steps) { pad.holdAs("pad 1", action.N); pad.letGoAs("pad 1") },
		"held there, and unplugged":   func(pad *Steps) { pad.holdAs("pad 1", action.N); pad.Release("unplugged"); synctest.Wait() },
		"held there, and turned off":  func(pad *Steps) { pad.holdAs("pad 1", action.N); pad.Stop(time.Minute) },
	} {
		t.Run(name, func(t *testing.T) {
			twoDevices(t, func(p *weakPC, kb7, pad *Steps) {
				kb7.holdAs("kb7 5", action.N)
				do(pad)
				p.wantDown(t, "while the KB7's button is held", action.N)
				kb7.letGoAs("kb7 5")
				p.wantDown(t, "once it is let go")
			})
		})
	}
}

func TestTheLastDeviceLetsTheKeyGo(t *testing.T) {
	twoDevices(t, func(p *weakPC, kb7, pad *Steps) {
		kb7.holdAs("kb7 5", action.N)
		pad.holdAs("pad 1", action.N)
		kb7.letGoAs("kb7 5")
		p.wantDown(t, "while the other device holds it", action.N)
		pad.Release("unplugged")
		synctest.Wait()
		p.wantDown(t, "in the end")
	})
}

func TestAButtonGivesBackOnlyWhatItPressed(t *testing.T) {
	for name, refused := range map[string]action.Key{"the first key fails": action.LCtrl, "the second key fails": action.N} {
		t.Run(name, func(t *testing.T) {
			twoDevices(t, func(p *weakPC, kb7, _ *Steps) {
				kb7.holdAs("a", action.N)
				p.refuses = refused
				kb7.holdAs("b", action.LCtrl, action.N)
				p.wantDown(t, "after the press that failed", action.N)
				kb7.letGoAs("b")
				p.wantDown(t, "after its button was let go", action.N)
				kb7.letGoAs("a")
				p.wantDown(t, "in the end")
			})
		})
	}
}

func TestAStuckStepOfAnEndedLoopHoldsUpNoNewOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &timedPC{start: time.Now(), down: map[action.Key]bool{}, stuck: make(chan struct{})}
		exec := &action.Executor{Keys: action.NewKeys(p), L: p}
		old := StartSteps(exec, t.Logf)
		old.tap(action.Run{Program: "slow"})
		synctest.Wait()
		if old.Stop(time.Second) {
			t.Error("the old runner says it stopped")
		}
		next := StartSteps(exec, t.Logf)
		next.tap(chord(action.A))
		time.Sleep(time.Second)
		p.want(t, "0s run slow", "1s down A", "1.04s up A")
		close(p.stuck)
		if !old.Stop(time.Minute) || !next.Stop(time.Minute) {
			t.Error("a runner did not stop")
		}
	})
}

func TestAMacroEndsWithTheLoopThatIsBusy(t *testing.T) {
	test(t, func(h *harness) {
		h.scripts = [][]item{{touch(8, true)}}
		h.onPoll[1] = func() {
			h.cancel()
			time.Sleep(4 * time.Second)
		}
		h.run(testConfig())
		h.want("poll", "open", "notify", "fresh 0", "down A", "up A", "poll", "close")
	})
}

func TestAKeyThatDoesNotComeUpIsReported(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pc := &brokenPC{}
		s := StartSteps(&action.Executor{Keys: action.NewKeys(pc), L: pc}, t.Logf)
		s.holdAs("a", action.A)
		pc.err = errGone
		var got error
		s.HoldUp(action.Press{Report: func(err error) { got = err }}, "a")
		synctest.Wait()
		if !errors.Is(got, errGone) {
			t.Errorf("reported %v, want %v", got, errGone)
		}
		s.Stop(time.Minute)
	})
}

func TestALateReleaseOfAnEndedLoopLeavesTheNewOneAlone(t *testing.T) {
	timed(t, func(t *testing.T, p *timedPC, _ *Steps) {
		exec := &action.Executor{Keys: action.NewKeys(p), L: p}
		old, next := StartSteps(exec, t.Logf), StartSteps(exec, t.Logf)
		next.holdAs("new", action.N)
		if !old.Stop(time.Minute) {
			t.Error("the old runner did not stop")
		}
		p.wantDown(t, "after the old loop let everything go", action.N)
		next.Stop(time.Minute)
	})
}
