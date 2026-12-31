// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync/atomic"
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

func TestTheReleaseComesBeforeWhatFollowsIt(t *testing.T) {
	for _, crashes := range []bool{false, true} {
		onBench(t, func(b *bench) {
			o := b.o
			o.Press = func(Use, Press) { time.Sleep(100 * time.Millisecond); b.note("press") }
			b.again(o)
			b.p.Start()
			r := b.nextUsed()
			r.says(pressLine("u4", 1, 3, 5, true))
			synctest.Wait()
			if crashes {
				r.dies()
				time.Sleep(500 * time.Millisecond)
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
		for range maxQueue + 1 {
			go b.p.ask("devices_changed", Use{}, Nothing{}, 3*time.Minute)
		}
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
			i, err := b.p.Use(b.at("u4"), func(s Status) {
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
		o := b.o
		slept := make(chan error, 100)
		o.Logf = func(string, ...any) {
			if b.p.Now().Phase == "running" {
				slept <- b.p.Sleep()
			}
		}
		b.again(o)
		b.p.Start()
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

func TestAStopAndAgainAtTheSameMoment(t *testing.T) {
	for range 50 {
		onBench(t, func(b *bench) {
			b.breaks(errors.New("not enough memory"))
			o := b.o
			o.Changed = func(n Now) {
				if n.Cause == CauseNotStarted && n.Phase == "stopped" {
					b.p.Stop(WhyQuit, 0)
					b.p.Again()
				}
			}
			b.again(o)
			b.p.Start()
			time.Sleep(time.Minute)
			if got := b.starting(); got != "[0s]" {
				t.Errorf("started at %s", got)
			}
		})
	}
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

func TestAfterCloseNoCallbackComes(t *testing.T) {
	for range 20 {
		synctest.Test(t, func(t *testing.T) {
			var closed atomic.Bool
			slowly := func(what string) {
				time.Sleep(50 * time.Millisecond)
				if closed.Load() {
					t.Errorf("%s after the close", what)
				}
			}
			p := New(Options{
				Path: filepath.Join(t.TempDir(), "gone"), Version: devVersion,
				Logf:    func(string, ...any) { slowly("a line of the log") },
				Changed: func(Now) { slowly("a change") },
			})
			p.Start()
			if !p.Stop(WhyQuit, time.Minute) || !p.Close() {
				t.Error("it didn't close")
			}
			closed.Store(true)
			time.Sleep(time.Second)
		})
	}
}

func TestCloseWaitsForTheLastPieceAndTheLastReport(t *testing.T) {
	var ended logged
	keep := func(ctx context.Context, _ Use, _ Piece) error {
		<-ctx.Done()
		time.Sleep(time.Second)
		ended.logf("piece")
		return nil
	}
	keeping(t, keep, func(b *bench, r *fakeRun) {
		r.says(foundLine("u3", "a"))
		synctest.Wait()
		b.usingWith(r, "u3", func(s Status) {
			if s.State == StateClosed || s.State == StateSilent {
				time.Sleep(1500 * time.Millisecond)
				ended.logf("report")
			}
		})
		r.says(fmt.Sprintf(keepLine, 1))
		synctest.Wait()
		r.dies()
		if !b.p.Stop(WhyQuit, time.Minute) || !b.p.Close() {
			t.Error("it didn't close")
		}
		if !slices.Equal(ended.text, []string{"piece", "report"}) {
			t.Errorf("ended before the close: %q", ended.text)
		}
	})
}

func TestACallbackThatHangsHoldsUpCloseForTwoSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		goOn := make(chan struct{})
		answers := make(chan bool, 1)
		var p *Program
		p = New(Options{
			Path: filepath.Join(t.TempDir(), "gone"), Version: devVersion,
			Changed: func(n Now) {
				if n.Off {
					p.Stop(WhyQuit, 0)
					answers <- p.Close()
					<-goOn
				}
			},
		})
		p.Start()
		began := time.Now()
		if said := <-answers; said || time.Since(began) != 2*time.Second {
			t.Errorf("a close in a callback says %v after %v", said, time.Since(began))
		}
		close(goOn)
		if !p.Close() {
			t.Error("it still isn't closed")
		}
	})
}

func TestWhatHangsInAnotherCallbackHoldsUpNoRelease(t *testing.T) {
	onBench(t, func(b *bench) {
		goOn := make(chan struct{})
		o := b.o
		o.Logf = func(string, ...any) { <-goOn }
		o.Event = func(Event) { <-goOn }
		o.Changed = func(Now) { <-goOn }
		b.again(o)
		b.p.Start()
		r := b.next()
		r.hears()
		r.says(welcome)
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		used := make(chan error, 1)
		go func() { _, err := b.p.Use(b.at("u4"), nil); used <- err }()
		r.answers(t, "use", done)
		if err := <-used; err != nil {
			t.Fatal(err)
		}
		r.says(statusLine("u4", 1, 2, StateReady))
		r.says(pressLine("u4", 1, 3, 5, true))
		for n := range 3 * maxNews {
			r.says(statusLine("u4", 1, 4+n, StateReady))
		}
		r.says(statusLine("u4", 1, 4+3*maxNews, StateHeld))
		b.want("everything else hangs", "u4 5 true", "release u4")
		close(goOn)
		r.dies()
	})
}

func TestTheNewsThatIsLeftOutIsCountedAndNoDeviceIsMissed(t *testing.T) {
	onBench(t, func(b *bench) {
		goOn := make(chan struct{})
		found := 0
		o := b.o
		o.Event = func(e Event) {
			<-goOn
			if e.Name == EventFound {
				found++
			}
		}
		b.again(o)
		b.p.Start()
		r := b.nextUsed()
		for n := range 2 * maxNews {
			if n%100 == 0 {
				r.says(foundLine(Unit(fmt.Sprintf("u%d", n+100)), "a"))
			}
			r.says(statusLine("u4", 1, 3+n, StateReady))
		}
		synctest.Wait()
		close(goOn)
		synctest.Wait()
		if found != 21 || !b.log.has("were left out") {
			t.Errorf("%d devices found, and the log is %q", found, b.log.text)
		}
		r.dies()
	})
}

func TestWhatAPressMayCallNeverWaitsForTheProgram(t *testing.T) {
	onBench(t, func(b *bench) {
		var i *Instance
		o := b.o
		o.Press = func(Use, Press) {
			began := time.Now()
			b.p.Now()
			b.p.Start()
			b.p.Again()
			i.Status()
			if took := time.Since(began); took != 0 {
				t.Errorf("it took %v", took)
			}
			b.note("press")
		}
		b.again(o)
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		i = b.using(r, "u4", done).i
		r.says(statusLine("u4", 1, 2, StateReady))
		r.says(pressLine("u4", 1, 3, 5, true))
		time.Sleep(calls["ping"].within + time.Second)
		b.want("a program that hangs", "press", "release u4")
		r.dies()
	})
}

func TestAReportThatHangsHoldsUpNoRelease(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		goOn := make(chan struct{})
		go b.p.Use(b.at("u4"), func(Status) { <-goOn })
		r.answers(t, "use", done)
		r.says(statusLine("u4", 1, 2, StateReady))
		r.says(pressLine("u4", 1, 3, 5, true))
		r.says(statusLine("u4", 1, 4, StateHeld))
		b.want("a report hangs", "u4 5 true", "release u4")
		close(goOn)
		r.dies()
	})
}
