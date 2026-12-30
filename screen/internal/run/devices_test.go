// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"errors"
	"fmt"
	"sync/atomic"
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
		keys := action.NewKeys(pc)
		defer keys.Close()
		s := StartSteps(&action.Executor{Keys: keys, L: pc}, t.Logf)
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

type deafPC struct {
	*timedPC
	refuses func(k action.Key, down bool) bool
	tries   atomic.Int32
}

func (d *deafPC) Down(k action.Key) error {
	if d.refuses(k, true) {
		return errGone
	}
	return d.timedPC.Down(k)
}

func (d *deafPC) Up(k action.Key) error {
	d.tries.Add(1)
	if d.refuses(k, false) {
		return errGone
	}
	return d.timedPC.Up(k)
}

func locked(t *testing.T, f func(p *deafPC, s *Steps, lock func(bool))) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		var on atomic.Bool
		p := &deafPC{timedPC: &timedPC{start: time.Now(), down: map[action.Key]bool{}}}
		p.refuses = func(action.Key, bool) bool { return on.Load() }
		keys := action.NewKeys(p)
		s := StartSteps(&action.Executor{Keys: keys, L: p}, t.Logf)
		f(p, s, on.Store)
		s.Stop(time.Minute)
		keys.Close()
	})
}

func TestAKeyThatWindowsRefusesComesUpLater(t *testing.T) {
	for name, do := range map[string]func(s *Steps, lock func(bool)){
		"a button let go": func(s *Steps, lock func(bool)) {
			s.holdAs("a", action.N)
			lock(true)
			s.letGoAs("a")
		},
		"a macro": func(s *Steps, lock func(bool)) {
			s.tap(chord(action.N))
			time.Sleep(10 * time.Millisecond)
			lock(true)
		},
		"everything let go": func(s *Steps, lock func(bool)) {
			s.holdAs("a", action.N)
			lock(true)
			s.Release("unplugged")
		},
	} {
		t.Run(name, func(t *testing.T) {
			locked(t, func(p *deafPC, s *Steps, lock func(bool)) {
				do(s, lock)
				time.Sleep(time.Hour)
				p.wantDown(t, "while Windows refuses it", action.N)
				if n := p.tries.Load(); n > 4000 {
					t.Errorf("%d tries in an hour", n)
				}
				lock(false)
				time.Sleep(2 * time.Second)
				p.wantDown(t, "once Windows takes keys again")
			})
		})
	}
}

func TestAKeyOfAFailedPressComesUpLater(t *testing.T) {
	locked(t, func(p *deafPC, s *Steps, lock func(bool)) {
		var refused atomic.Bool
		refused.Store(true)
		p.refuses = func(k action.Key, down bool) bool { return refused.Load() && (k == action.N || !down) }
		s.holdAs("a", action.LCtrl, action.N)
		p.wantDown(t, "after the press that failed", action.LCtrl)
		refused.Store(false)
		time.Sleep(2 * time.Second)
		p.wantDown(t, "a moment later")
	})
}

func TestAKeyThatIsHeldAgainIsNotTriedAgain(t *testing.T) {
	locked(t, func(p *deafPC, s *Steps, lock func(bool)) {
		s.holdAs("a", action.N)
		lock(true)
		s.letGoAs("a")
		lock(false)
		s.holdAs("b", action.N)
		time.Sleep(time.Minute)
		p.wantDown(t, "while another button holds it", action.N)
		s.letGoAs("b")
		p.wantDown(t, "in the end")
	})
}

func TestAStartThatWindowsNeverAnswersIsLeftBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &timedPC{start: time.Now(), down: map[action.Key]bool{}, stuck: make(chan struct{})}
		exec := &action.Executor{Keys: action.NewKeys(p), L: action.Limited(p)}
		var got []error
		for i := range action.MaxStarts + 3 {
			s := StartSteps(exec, t.Logf)
			s.Tap(macro(action.Run{Program: fmt.Sprint(i)}, chord(action.A)), action.Press{Report: func(err error) { got = append(got, err) }}, "a button")
			synctest.Wait()
			if !s.Stop(time.Second) {
				t.Fatal("the runner waits for a start that Windows never answers")
			}
		}
		if n := len(p.log); n != action.MaxStarts {
			t.Errorf("%d starts wait for Windows, want at most %d", n, action.MaxStarts)
		}
		for i, err := range got {
			if want := i >= action.MaxStarts; errors.Is(err, action.ErrStarts) != want || errors.Is(err, action.ErrStopped) == want {
				t.Errorf("start %d reported %v", i, err)
			}
		}
		close(p.stuck)
		time.Sleep(time.Minute)
		if len(got) != action.MaxStarts+3 || len(p.log) != action.MaxStarts {
			t.Errorf("a late answer reported again or ran a later step: %d reports, %q", len(got), p.log)
		}
		p.stuck = nil
		s := StartSteps(exec, t.Logf)
		s.tap(action.Run{Program: "again"})
		synctest.Wait()
		if n := len(p.log); n != action.MaxStarts+1 {
			t.Errorf("a start after Windows answered did not run: %q", p.log)
		}
		s.Stop(time.Minute)
	})
}
