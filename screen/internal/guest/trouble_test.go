// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestAPressThatWasOnItsWayWhenADeviceStops(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		r.says(pressLine("u4", 1, 3, 5, true))
		b.want("down", "u4 5 true")
		stopped := stopping(d.i, 5*time.Second)
		r.says(pressLine("u4", 1, 4, 6, true))
		r.answers(t, "release", done)
		if !<-stopped {
			t.Error("not stopped")
		}
		b.want("the release is the last", "release u4")
	})
}

func (b *bench) fills() {
	b.Helper()
	for range 2 * maxQueue {
		if b.p.current().put(outgoing{line: []byte("{}\n")}) != nil {
			return
		}
	}
	b.Fatal("the queue has no end")
}

func TestTheReleaseComesBeforeWhatFollowsIt(t *testing.T) {
	for _, crashes := range []bool{false, true} {
		onBench(t, func(b *bench) {
			o := b.p.o
			o.Press = func(Use, Press) { time.Sleep(100 * time.Millisecond); b.note("press") }
			b.p = New(o)
			b.p.Start()
			r := b.nextUsed()
			r.says(pressLine("u4", 1, 3, 5, true))
			synctest.Wait()
			if crashes {
				b.p.current().fail(errEnded)
				time.Sleep(time.Second)
				b.want("a crash", "press", "release u4", "free")
				return
			}
			go b.p.Sleep()
			if got := r.hearsCall(); got.name != "sleep" {
				t.Errorf("%+v", got)
			}
			b.want("when the message came", "press", "release u4")
			r.dies()
		})
	}
}

func TestAFullQueueIsSilenceToo(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		r.says(pressLine("u4", 1, 3, 5, true))
		b.want("down", "u4 5 true")
		began := time.Now()
		b.fills()
		time.Sleep(time.Minute)
		synctest.Wait()
		r.wasEnded(t, began, 15*time.Second, 15*time.Second)
		if got := b.take(); len(got) == 0 || got[0] != "release u4" {
			t.Errorf("%q", got)
		}
	})
}

func TestAReleaseThatWasNeverWrittenIsAskedAgain(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		go b.p.ask("read", Use{"u4", 1}, Nothing{}, time.Minute)
		synctest.Wait()
		stopped := stopping(d.i, 5*time.Second)
		if <-stopped {
			t.Error("stopped, and nobody asked the program")
		}
		later := stopping(d.i, time.Minute)
		r.listens(func(_ int, c call) string {
			if c.name == "ping" {
				return alive(0)
			}
			return done
		})
		if !<-later {
			t.Error("the release never came")
		}
	})
}

func TestAReleaseThatWasNotStartedInTimeIsAskedAgain(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		stopped := stopping(d.i, 5*time.Second)
		r.answers(t, "release", fail(CodeTooLate))
		r.answers(t, "release", done)
		if !<-stopped {
			t.Error("not stopped")
		}
	})
}

func TestAReleaseThatIsAnsweredLateCloses(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		stopped := stopping(d.i, 6*time.Second)
		r.listens(func(_ int, c call) string {
			if c.name == "ping" {
				return alive(0)
			}
			time.Sleep(5500 * time.Millisecond)
			return done
		})
		if !<-stopped {
			t.Error("not stopped")
		}
	})
}

func TestAUseThatIsRefusedLateCloses(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		d := b.using(r, "u4", "")
		d.was(t, StateOpening, StateSilent)
		r.says(`{"id":2,` + fail(CodeHeld) + `}`)
		d.was(t, StateOpening, StateSilent, StateClosed)
		if again := b.using(r, "u4", done); again.err != nil {
			t.Error(again.err)
		}
		r.dies()
	})
}

func TestAReportMayStopItsOwnDevice(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		given := make(chan *Instance, 1)
		var answers []bool
		var told []State
		go func() {
			i, err := b.p.Use("u4", func(s Status) {
				told = append(told, s.State)
				switch s.State {
				case StateReady:
					i := <-given
					answers = append(answers, i.Stop(5*time.Second))
				case StateStopping, StateStillStopping, StateClosed:
					i := <-given
					answers = append(answers, i.Stop(0))
				default:
					return
				}
			})
			if err != nil {
				t.Error(err)
			}
			for range 3 {
				given <- i
			}
		}()
		r.answers(t, "use", done)
		r.says(statusLine("u4", 1, 2, StateReady))
		r.answers(t, "release", done)
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(answers) != 3 || !answers[0] || !answers[1] || !answers[2] {
			t.Errorf("told %v, the stops say %v", told, answers)
		}
		r.dies()
	})
}

func TestTheLogMayCallTheProgram(t *testing.T) {
	onBench(t, func(b *bench) {
		o := b.p.o
		var p *Program
		slept := make(chan error, 100)
		o.Logf = func(string, ...any) {
			if p.Now().Phase == "running" {
				slept <- p.Sleep()
			}
		}
		p = New(o)
		b.p = p
		p.Start()
		r := b.nextReady()
		r.deaf()
		r.says(pressLine("u9", 1, 3, 5, true))
		time.Sleep(10 * time.Second)
		if len(slept) == 0 {
			t.Error("nothing was logged")
		}
		r.dies()
	})
}

func TestAClosedDeviceNeverSaysThatItIsStillStopping(t *testing.T) {
	for range 100 {
		inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
			stopped := stopping(d.i, 5*time.Second)
			r.answers(t, "release", "")
			time.Sleep(5 * time.Second)
			r.says(statusLine("u4", 1, 3, StateClosed))
			<-stopped
			synctest.Wait()
			if last := d.told[len(d.told)-1]; last != StateClosed || d.i.Status().State != StateClosed {
				t.Errorf("told %v, and now %s", d.told, d.i.Status().State)
			}
		})
	}
}

func TestAReadyThatWasOnItsWayDoesNotHideTheStop(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		stopped := stopping(d.i, 5*time.Second)
		r.says(statusLine("u4", 1, 3, StateReady))
		d.was(t, StateOpening, StateReady, StateStopping)
		r.answers(t, "release", done)
		<-stopped
	})
}

func TestNothingStartsOnceAStopWasAsked(t *testing.T) {
	onBench(t, func(b *bench) {
		l := &life{stop: make(chan struct{}), again: make(chan struct{}, 1), done: make(chan struct{})}
		close(l.stop)
		go b.p.live(l)
		synctest.Wait()
		if got := b.starting(); got != "[]" {
			t.Errorf("started at %s", got)
		}
	})
}

func TestAStopAndAgainAtTheSameMoment(t *testing.T) {
	for range 50 {
		onBench(t, func(b *bench) {
			b.breaks(errors.New("not enough memory"))
			o := b.p.o
			o.Changed = func(n Now) {
				if n.Cause == CauseNotStarted && n.Phase == "stopped" {
					b.p.Again()
					b.p.Stop(WhyQuit, 0)
				}
			}
			b.p = New(o)
			b.p.Start()
			time.Sleep(time.Minute)
			if got := b.starting(); got != "[0s]" {
				t.Errorf("started at %s", got)
			}
		})
	}
}

func TestAnOldUseThatGoesOnAfterARestartChangesNothing(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		old, err := b.p.reserve("u4", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.dies()
		time.Sleep(time.Second)
		next := b.nextReady()
		next.says(foundLine("u4", "a"))
		synctest.Wait()
		d := b.using(next, "u4", done)
		gen := int(d.i.of.Gen)
		next.says(statusLine("u4", gen, 2, StateReady))
		next.says(pressLine("u4", gen, 3, 5, true))
		b.want("before", "release u4", "free", "u4 5 true")
		if i, err := b.p.open(old); i != nil || !errors.Is(err, errEnded) {
			t.Errorf("the old one: %v, %v", i, err)
		}
		next.says(pressLine("u4", gen, 4, 5, false))
		b.want("after", "u4 5 false")
		if again, err := b.p.Use("u4", nil); again != nil || !errors.Is(err, ErrInUse) {
			t.Errorf("the new one is still in use: %v, %v", again, err)
		}
		next.dies()
	})
}

func TestAStatusGoesOnlyToTheUseItIsAbout(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, old *usedDevice) {
		c := b.p.current()
		stopped := stopping(old.i, time.Minute)
		r.answers(t, "release", done)
		<-stopped
		d := b.using(r, "u4", done)
		b.p.toInstance(c, Event{Name: "status", Use: old.i.of, N: 3, Data: Status{State: StateClosed}})
		b.p.toInstance(nil, Event{Name: "gone", Use: Use{Unit: "u4"}, N: 3, Data: Nothing{}})
		d.was(t, StateOpening)
	})
}

func TestAStopWhileTheFileIsReadStartsNothing(t *testing.T) {
	onBench(t, func(b *bench) {
		if proc, not := b.p.o.launch(func() bool { return false }); proc != nil || not == nil {
			t.Error("started")
		}
		if got := b.starting(); got != "[]" {
			t.Errorf("started at %s", got)
		}
	})
}

func TestAfterAWakeTheKeysWorkAgain(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		slept := make(chan error, 1)
		go func() { slept <- b.p.Sleep() }()
		synctest.Wait()
		r.says(pressLine("u4", 1, 3, 5, true))
		b.want("before the answer", "release u4")
		r.answers(t, "sleep", "")
		if err := <-slept; !errors.Is(err, errLate) {
			t.Errorf("sleep: %v", err)
		}
		time.Sleep(time.Second)
		woke := make(chan error, 1)
		go func() { woke <- b.p.Wake() }()
		r.answers(t, "wake", done)
		if err := <-woke; err != nil {
			t.Error(err)
		}
		r.says(pressLine("u4", 1, 4, 5, true))
		b.want("before a new status")
		r.says(statusLine("u4", 1, 5, StateReady))
		r.says(pressLine("u4", 1, 6, 5, true))
		b.want("after it", "u4 5 true")
	})
}

func TestAReportThatHangsHoldsUpNoRelease(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		goOn := make(chan struct{})
		go b.p.Use("u4", func(Status) { <-goOn })
		r.answers(t, "use", done)
		r.says(statusLine("u4", 1, 2, StateReady))
		r.says(pressLine("u4", 1, 3, 5, true))
		r.says(statusLine("u4", 1, 4, StateHeld))
		b.want("a report hangs", "u4 5 true", "release u4")
		close(goOn)
		r.dies()
	})
}

func TestALogThatHangsHoldsUpNoRelease(t *testing.T) {
	goOn := make(chan struct{})
	var did []string
	h := newHolding(func(_ Use, p Press) { did = append(did, "press") }, func(Unit, string) { did = append(did, "release") }, func(string, ...any) { <-goOn })
	h.units["u4"] = &unitKeys{gen: 1, n: 1, ready: true, down: map[Key]bool{}}
	h.follow(nil, Event{Name: "press", Use: u4, N: 2, Data: Press{Control: ControlKey, Down: true}})
	noted := make(chan struct{})
	go func() {
		defer close(noted)
		h.event(nil, Event{Name: "press", Use: Use{"u9", 1}, N: 1, Data: Press{}})
	}()
	until(t, "the press is told", func() bool { h.mu.Lock(); defer h.mu.Unlock(); return len(h.calls) == 0 && !h.telling })
	h.sleep(nil)
	if len(did) != 2 || did[1] != "release" {
		t.Errorf("%q", did)
	}
	close(goOn)
	<-noted
}
