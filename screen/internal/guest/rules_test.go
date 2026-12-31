// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

func (p *play) waitsForAPing() {
	p.Helper()
	for n := p.sent("ping"); p.sent("ping") == n && !p.wake.IsZero(); {
		p.passes(p.wake.Sub(p.now))
	}
}

func TestAnAnswerToAPingResetsTheCountOfLateOnes(t *testing.T) {
	p := inPlay(t)
	for range 3 {
		p.waitsForAPing()
		p.waitsForAPing()
		if late := p.c.run.ping.late; late != 1 {
			t.Errorf("%d late pings, want 1", late)
		}
		p.reply("ping", alive(0))
	}
	p.wantAnswer(p.saves(time.Minute), "nothing yet")
}
func TestASaveInTheQueueGetsBusyAtTheSecondLatePing(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	p.asksCall("read", u4, Nothing{}, time.Minute)
	save := p.saves(time.Minute)
	p.passes(6 * time.Second)
	p.wantAnswer(save, "nothing yet")
	p.passes(5*time.Second - 1)
	p.wantAnswer(save, "nothing yet")
	p.passes(1)
	p.wantAnswer(save, string(CodeBusy))
	p.blocked = false
	p.happens(tick{})
	p.passes(time.Minute)
	if p.sent("save") != 0 {
		t.Error("the save was sent after all")
	}
}

func TestAProgramThatDoesNotEndIsAskedAgainAndAgain(t *testing.T) {
	p := inPlay(t)
	p.stops(0)
	var at []time.Duration
	for range 4 {
		at = append(at, p.endedAt(2*time.Hour))
	}
	for i, want := range []time.Duration{6 * time.Second, 8 * time.Second, time.Hour + 8*time.Second, 2*time.Hour + 8*time.Second} {
		if at[i] != want {
			t.Errorf("asked at %v, want time %d at %v", at, i, want)
		}
	}
	p.did = nil
	p.dies()
	p.happens(processFreed{inRun{p.run}})
	p.passes(3 * time.Hour)
	p.want("after its end", "device closed", "free", "now stopped")
}

type stuckClock struct {
	*handClock
	stuck atomic.Pointer[chan struct{}]
}

func (c *stuckClock) Now() time.Time {
	if goOn := c.stuck.Load(); goOn != nil {
		<-*goOn
	}
	return c.handClock.Now()
}

func TestAnAnswerInTheChannelGoesBeforeTheTimer(t *testing.T) {
	for range 5 {
		onBench(t, func(b *bench) {
			clock := &stuckClock{handClock: newHandClock()}
			o := b.o
			o.Clock = clock
			b.again(o)
			b.p.Start()
			r := b.nextUsed()
			answered := make(chan error, 1)
			go func() { _, err := b.p.ask("down", u4, Key{ControlKey, 1}, 0); answered <- err }()
			id := r.hearsCall().id
			synctest.Wait()
			goOn := make(chan struct{})
			clock.stuck.Store(&goOn)
			for n := range 20 {
				r.says(statusLine("u4", 1, 3+n, StateReady))
			}
			r.says(fmt.Sprintf(`{"id":%d,"result":{"down":true}}`, id))
			synctest.Wait()
			clock.stuck.Store(nil)
			clock.advance(time.Second)
			close(goOn)
			if err := <-answered; err != nil {
				t.Error(err)
			}
			r.dies()
		})
	}
}

func TestADeviceThatWentAndTheStateOfTheProgramAreNeverLeftOut(t *testing.T) {
	onBench(t, func(b *bench) {
		goOn := make(chan struct{})
		var phases []module.Phase
		var went []Unit
		o := b.o
		o.Changed = func(n Now) { <-goOn; phases = append(phases, n.Phase) }
		o.Event = func(e Event) {
			if e.Name == EventGone {
				went = append(went, e.Unit)
			}
		}
		b.again(o)
		b.p.Start()
		r := b.nextUsed()
		r.says(foundLine("u5", "b"))
		r.says(eventLine("gone", "u5", 0, 2, "{}"))
		for n := range 2 * maxNews {
			r.says(statusLine("u4", 1, 3+n, StateReady))
		}
		synctest.Wait()
		close(goOn)
		synctest.Wait()
		if !slices.Equal(phases, []module.Phase{module.Starting, module.Running}) || !slices.Equal(went, []Unit{"u5"}) {
			t.Errorf("%v, and %v went", phases, went)
		}
		r.dies()
	})
}

func TestAStartDoesNothingUntilTheOldProgramHasStopped(t *testing.T) {
	p := newPlay(t)
	p.checks()
	p.happens(startFailed{inRun{p.run}, &notStarted{CauseNotStarted, errors.New("no memory")}})
	p.did = nil
	p.happens(startAsked{})
	p.want("while it waits for the next try")
	p.passes(time.Second)
	p.want("the next try", "now starting", "check")
	p.happens(fileChecked{inRun{p.run}})
	p.runs()
	stopped := p.stops(time.Hour)
	p.did = nil
	p.happens(startAsked{})
	p.want("while it stops")
	p.dies()
	p.happens(processFreed{inRun{p.run}})
	p.wantAnswer(stopped, "yes")
	p.did = nil
	p.happens(startAsked{})
	p.want("after the stop", "now starting", "check")
}

func TestAProgramThatRunsCannotBeClosed(t *testing.T) {
	p := inPlay(t)
	closes := func() caller {
		who := make(caller, 1)
		p.happens(closeAsked{who})
		return who
	}
	p.wantAnswer(closes(), errStillThere.Error())
	p.says(pressLine("u4", 1, 3, 5, true))
	p.want("it still works", "u4 5 true")
	p.stops(0)
	p.wantAnswer(closes(), errStillThere.Error())
	p.dies()
	p.happens(processFreed{inRun{p.run}})
	p.wantAnswer(closes(), "yes")
	p.did = nil
	p.happens(startAsked{})
	p.want("after the close")
}

func TestAfterAnotherErrorTheNextStopAsksForTheReleaseAgain(t *testing.T) {
	p := inPlay(t)
	first := p.letsGo(u4, time.Hour)
	p.reply("release", fail(CodeFailed))
	p.goesOn(time.Minute, always(0))
	if n := p.sent("release"); n != 1 {
		t.Errorf("asked %d times by itself", n)
	}
	p.wantAnswer(first, "nothing yet")
	second := p.letsGo(u4, time.Hour)
	if n := p.sent("release"); n != 2 {
		t.Errorf("asked %d times after the second stop", n)
	}
	p.reply("release", done)
	p.wantAnswer(first, "yes")
	p.wantAnswer(second, "yes")
}

func TestOneLatePingIsNoHangOnABusyPC(t *testing.T) {
	p := inPlay(t)
	for _, at := range []time.Duration{9900 * time.Millisecond, 15100 * time.Millisecond} {
		p.now = p.began.Add(at)
		p.happens(tick{})
	}
	if late := p.c.run.ping.late; late != 1 {
		t.Fatalf("%d late pings", late)
	}
	p.wantNo("15 s of silence and one late ping", "end")
	p.passes(time.Second)
	p.has("two late pings", "end")
}

func TestAUseThatWasNeverWrittenFails(t *testing.T) {
	p := inPlay(t)
	p.says(foundLine("u5", "b"))
	p.blocked = true
	p.asksCall("read", u4, Nothing{}, time.Minute)
	used := p.asksUse("u5")
	p.did = nil
	p.passes(calls["use"].within)
	p.wantReply(used, nil, errUnsent)
	p.has("nothing is open", "device closed")
	if p.c.run.usedBy("u5", 0) != nil {
		t.Error("it is still in use")
	}
}

func TestAnEndThatHasToWaitSaysThatItStillStops(t *testing.T) {
	p := inPlay(t)
	p.saves(time.Minute)
	p.did = nil
	p.breaks()
	p.want("a write", "release u4", "now stopping", "now still stopping", "device still_stopping")

	p = inPlay(t)
	p.slowKeys = true
	p.dies()
	p.passes(2*time.Second - 1)
	p.wantNo("keys that are slow", "now still stopping", "free")
	p.passes(1)
	p.want("after 2 s", "now still stopping")
	p.slowKeys = false
	p.happens(tick{})
	p.want("after the last release", "free")
}
