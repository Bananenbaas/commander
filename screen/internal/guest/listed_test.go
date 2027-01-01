// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

func (p *play) startsAgain() {
	p.Helper()
	p.dies()
	p.happens(processFreed{inRun{p.run}})
	p.passes(time.Second)
	p.happens(fileChecked{inRun{p.run}})
	p.runs()
}

func TestAUseOfAnEarlierProgramIsRefused(t *testing.T) {
	p := inPlay(t)
	old := Place{int(p.run), "u4"}
	p.startsAgain()
	p.says(foundLine("u4", "another device"))
	sent := len(p.lines)
	who := make(caller, 1)
	p.happens(useAsked{who, old, &Instance{}})
	p.wantAnswer(who, string(CodeNotConnected))
	if len(p.lines) != sent {
		t.Errorf("it was written: %s", p.lastLine())
	}
	if p.c.run.usedBy("u4", 0) != nil {
		t.Error("the other device is in use")
	}
}

func TestSettingsForAnEarlierUseAreNeverWritten(t *testing.T) {
	p := inPlay(t)
	p.startsAgain()
	p.says(foundLine("u4", "another device"))
	p.asksUse("u4")
	p.reply("use", done)
	p.did = nil
	p.wantAnswer(p.asksCall("apply", u4, Wanted{Rev: 1}, 0), string(CodeNotConnected))
	p.want("the settings of the first one")
}

func TestAnEventSaysWhichProgramItIsFrom(t *testing.T) {
	onBench(t, func(b *bench) {
		var places []Place
		o := b.o
		o.Event = func(e Event) {
			if e.Name == EventFound {
				places = append(places, e.Place())
			}
		}
		b.again(o)
		b.p.Start()
		r := b.nextReady()
		r.says(foundLine("u4", "a"))
		synctest.Wait()
		r.dies()
		time.Sleep(time.Second)
		r = b.nextReady()
		r.says(foundLine("u4", "b"))
		synctest.Wait()
		if want := []Place{{1, "u4"}, {2, "u4"}}; !slices.Equal(places, want) {
			t.Errorf("%v, want %v", places, want)
		}
		r.dies()
	})
}

func TestApplyEndsWithItsContext(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, d *usedDevice) {
		ctx, cancel := context.WithCancel(context.Background())
		ended := make(chan error, 1)
		go func() { ended <- d.i.Apply(ctx, Wanted{Rev: 1}) }()
		if got := r.answers(t, "apply", ""); got.of != (Use{"u4", 1}) {
			t.Errorf("%+v", got)
		}
		began := time.Now()
		cancel()
		if err := <-ended; !errors.Is(err, context.Canceled) || time.Since(began) != 0 {
			t.Errorf("%v after %v", err, time.Since(began))
		}
		go func() { ended <- d.i.Apply(context.Background(), Wanted{Rev: 2}) }()
		r.answers(t, "apply", done)
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
}

func (b *bench) listing(event func(Event), changed func(Now)) *[]string {
	told := &[]string{}
	o := b.o
	o.Event = func(e Event) { event(e); *told = append(*told, fmt.Sprintf("%s %s", e.Name, e.Unit)) }
	o.Listed = func(run int, err error) { *told = append(*told, fmt.Sprintf("listed in %d: %v", run, err)) }
	o.Changed = changed
	b.again(o)
	return told
}

func TestTheListIsToldAfterWhatItFound(t *testing.T) {
	onBench(t, func(b *bench) {
		told := b.listing(func(Event) { time.Sleep(time.Second) }, nil)
		b.p.Start()
		r := b.nextReady()
		b.p.DevicesChanged()
		id := r.answers(t, "devices_changed", "").id
		r.says(foundLine("u4", "a"))
		r.says(foundLine("u5", "b"))
		r.says(eventLine("gone", "u4", 0, 2, "{}"))
		r.says(fmt.Sprintf(`{"id":%d,%s}`, id, done))
		time.Sleep(4 * time.Second)
		synctest.Wait()
		if want := []string{"found u4", "found u5", "gone u4", "listed in 1: <nil>"}; !slices.Equal(*told, want) {
			t.Errorf("%q, want %q", *told, want)
		}
		r.dies()
	})
}

func TestListedComesWithAnErrorWhenTheProgramEnds(t *testing.T) {
	p := inPlay(t)
	p.happens(listAsked{})
	p.did = nil
	p.breaks()
	p.has("the program ended", fmt.Sprintf("listed in %d: %v", p.run, fmt.Errorf("devices_changed: %w", errEnded)))
	p.happens(listAsked{})
	p.want("nothing runs", fmt.Sprintf("listed in %d: %v", p.run, fmt.Errorf("devices_changed: %w", errEnded)))
}

func TestAThousandLinesLeaveTheNameOfABadDeviceIn(t *testing.T) {
	s := newShell(nil, Options{})
	s.addNews(tellBlamed{"1532:ff02"})
	for range 2 * maxNews {
		s.addNews(note{"a line"})
	}
	if first := s.news.waiting[0]; first != (tellBlamed{"1532:ff02"}) || s.lost == 0 {
		t.Errorf("%+v is first, and %d were left out", first, s.lost)
	}
}

func TestAThousandEventsLeaveListedIn(t *testing.T) {
	onBench(t, func(b *bench) {
		goOn := make(chan struct{})
		told := b.listing(func(Event) { <-goOn }, func(n Now) {
			if n.Phase == module.Running {
				<-goOn
			}
		})
		b.p.Start()
		r := b.nextUsed()
		b.p.DevicesChanged()
		r.answers(t, "devices_changed", done)
		for n := range 2 * maxNews {
			r.says(statusLine("u4", 1, 3+n, StateReady))
		}
		synctest.Wait()
		close(goOn)
		synctest.Wait()
		listed := 0
		for _, line := range *told {
			if line == "listed in 1: <nil>" {
				listed++
			}
		}
		if listed != 1 {
			t.Errorf("listed %d times in %d lines", listed, len(*told))
		}
		r.dies()
	})
}
