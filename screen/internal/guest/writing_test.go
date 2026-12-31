// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/module"
)

func (p *play) goesOn(d time.Duration, left func(at time.Duration) time.Duration) (ended time.Duration) {
	p.Helper()
	answered := Count(0)
	p.did = nil
	for end := p.now.Add(d); p.now.Before(end); {
		if p.sent("ping") > 0 && p.last("ping") > answered {
			answered = p.last("ping")
			p.reply("ping", alive(left(p.at())))
			continue
		}
		next := end
		if !p.wake.IsZero() && p.wake.Before(end) {
			next = p.wake
		}
		p.passes(max(next.Sub(p.now), 0))
		for _, what := range p.did {
			if what == "end" {
				return p.at()
			}
		}
	}
	return 0
}

func (p *play) stopsAndCloses() {
	p.Helper()
	p.stops(time.Hour)
	p.reply("release", done)
}

func always(left time.Duration) func(time.Duration) time.Duration {
	return func(time.Duration) time.Duration { return left }
}

func TestAWriteThatTakesLongerThanWasSaidIsNotCut(t *testing.T) {
	const takes = 40 * time.Second
	for name, c := range map[string]struct{ guess, wait, stop time.Duration }{
		"the maker said too little":         {10 * time.Second, 3 * time.Minute, 7 * time.Second},
		"the save got too little time":      {takes, 2 * time.Second, 3 * time.Second},
		"the save got no time at all":       {takes, time.Millisecond, 500 * time.Millisecond},
		"the maker said that it takes none": {0, 3 * time.Minute, 0},
	} {
		p := inPlay(t)
		p.saves(c.wait)
		left := func(at time.Duration) time.Duration {
			if at >= takes {
				return 0
			}
			return max(c.guess-at, time.Millisecond)
		}
		if at := p.goesOn(c.stop, left); at != 0 {
			t.Errorf("%s: ended at %v, before the stop", name, at)
		}
		p.stops(time.Hour)
		p.wantNo(name, "send stop", "close", "end")
		if at := p.goesOn(takes-c.stop-time.Millisecond, left); at != 0 || p.sent("stop") > 0 {
			t.Errorf("%s: ended at %v, with %d stops", name, at, p.sent("stop"))
		}
		if at := p.goesOn(time.Minute, left); at < takes+6*time.Second || at > takes+7*time.Second {
			t.Errorf("%s: ended at %v, want 6 s after the write", name, at)
		}
	}
}

func TestGoAsksEverySecondWhileAWriteMayRun(t *testing.T) {
	p := inPlay(t)
	p.goesOn(5500*time.Millisecond, always(0))
	before := p.sent("ping")
	p.saves(time.Millisecond)
	p.goesOn(10*time.Second-1, always(time.Millisecond))
	if n := p.sent("ping") - before; n != 10 {
		t.Errorf("%d pings in 10 s", n)
	}
	p.reply("save", `"result":{"outcome":"stored"}`)
	p.goesOn(2*time.Second, always(0))
	before = p.sent("ping")
	p.goesOn(10*time.Second-1, always(0))
	if n := p.sent("ping") - before; n != 2 {
		t.Errorf("%d pings in 10 s after the write", n)
	}
}

func TestASaveThatWaitsBehindAnotherIsCalledOffByTheStop(t *testing.T) {
	const takes = 100 * time.Second
	p := inPlay(t)
	first := p.saves(3 * time.Minute)
	p.passes(500 * time.Millisecond)
	second := p.saves(3 * time.Minute)
	p.goesOn(1500*time.Millisecond, func(at time.Duration) time.Duration { return 2*takes - at })
	p.stops(time.Hour)
	p.has("the stop", "send release")
	p.reply("save", fail(CodeStopping))
	p.wantAnswer(second, string(CodeStopping))
	if at := p.goesOn(takes-p.at(), func(at time.Duration) time.Duration { return max(takes-at, time.Second) }); at != 0 || p.sent("stop") > 0 {
		t.Errorf("ended at %v, during the first write", at)
	}
	p.says(fmt.Sprintf(`{"id":3,%s}`, `"result":{"outcome":"stored"}`))
	p.wantAnswer(first, "yes")
	p.reply("release", done)
	p.goesOn(time.Second, always(0))
	if p.sent("stop") != 1 {
		t.Error("no stop after the first write")
	}
}

func TestTheLongestTimeOfAWriteCountsFromWhenTheReleaseWasRead(t *testing.T) {
	p := inPlay(t)
	p.saves(3 * time.Minute)
	p.stops(time.Hour)
	p.goesOn(4*time.Second, always(time.Second))
	p.reply("release", fail(CodeTooLate))
	p.asksCall("ping", Use{}, Nothing{}, 0)
	p.goesOn(6*time.Second, always(time.Second))
	if n := p.sent("release"); n != 2 {
		t.Fatalf("%d releases", n)
	}
	if at := p.goesOn(time.Hour, always(time.Second)); at != 191*time.Second {
		t.Errorf("ended at %v, want 180 s after the ping at 5 s, and 6 s for the rest", at)
	}
}

func TestAReleaseThatIsRefusedLateLeavesItToTheNextOne(t *testing.T) {
	p := inPlay(t)
	p.saves(3 * time.Minute)
	p.stops(time.Hour)
	first := p.last("release")
	p.goesOn(6*time.Second, always(time.Second))
	p.letsGo(u4, 0)
	p.says(fmt.Sprintf(`{"id":%d,%s}`, first, fail(CodeTooLate)))
	if at := p.goesOn(time.Hour, always(time.Second)); p.sent("release") != 2 || at != 193*time.Second {
		t.Errorf("ended at %v after %d releases, want 180 s after the ping at 7 s, and 6 s for the rest", at, p.sent("release"))
	}
}

func TestSavesAlwaysLeaveRoomForARelease(t *testing.T) {
	p := inPlay(t)
	for range maxOpenCalls - 1 {
		p.wantAnswer(p.saves(time.Second), "nothing yet")
	}
	p.wantAnswer(p.saves(time.Second), string(CodeBusy))
	p.goesOn(2*time.Second, always(time.Second))
	p.wantAnswer(p.saves(time.Second), string(CodeBusy))
	p.stops(time.Hour)
	p.has("the stop", "send release")

	p = inPlay(t)
	for range maxOpenCalls - 1 {
		p.saves(time.Millisecond)
	}
	p.goesOn(2*time.Second, always(0))
	p.wantAnswer(p.saves(time.Second), "nothing yet")
}

func TestAProgramThatNeverSaysThatAWriteIsOverIsEnded(t *testing.T) {
	p := inPlay(t)
	p.goesOn(5*time.Second, always(0))
	p.saves(time.Second)
	p.goesOn(5*time.Second, always(time.Second))
	p.stops(time.Hour)
	if at := p.goesOn(time.Hour, always(time.Millisecond)); at != 197*time.Second {
		t.Errorf("ended at %v, want 10 + 1 + 180 + 6 s", at)
	}
}

func TestASaveWhosePingsSayNothingLastsAtMostThreeMinutes(t *testing.T) {
	p := inPlay(t)
	p.saves(time.Second)
	p.stops(time.Hour)
	answered := Count(0)
	p.did = nil
	for p.at() < time.Hour {
		if p.sent("ping") > 0 && p.last("ping") > answered {
			answered = p.last("ping")
			p.reply("ping", fail(CodeFailed))
		}
		p.passes(max(p.wake.Sub(p.now), 0))
		for _, what := range p.did {
			if what == "end" {
				if p.at() != 186*time.Second {
					t.Errorf("ended at %v, want 180 + 6 s", p.at())
				}
				return
			}
		}
	}
	t.Error("never ended")
}

func TestWhenTheAnswersStopTheGuessCountsWithRoomForOneMore(t *testing.T) {
	for name, c := range map[string]struct {
		left, want time.Duration
	}{
		"a long guess":  {20 * time.Second, 21 * time.Second},
		"a short guess": {time.Millisecond, 3 * time.Second},
	} {
		p := inPlay(t)
		p.goesOn(time.Second, always(0))
		p.saves(time.Minute)
		p.stopsAndCloses()
		p.reply("ping", alive(c.left))
		p.did = nil
		for p.sent("stop") == 0 && p.at() < time.Hour {
			p.passes(max(p.wake.Sub(p.now), 0))
		}
		if at := p.at(); at < c.want || at > c.want+time.Second {
			t.Errorf("%s: stop said at %v, want at %v or a second later", name, at, c.want)
		}
	}
}

func TestALineThatBreaksLeavesRoomForTheRestOfAWrite(t *testing.T) {
	p := inPlay(t)
	p.saves(time.Millisecond)
	p.breaks()
	p.happens(errorsEnded{inRun{p.run}})
	if at := p.endedAt(time.Hour); at != 2*time.Second {
		t.Errorf("ended at %v", at)
	}
}

func TestAProgramThatAnswersAgainKeepsItsWrite(t *testing.T) {
	p := inPlay(t)
	p.goesOn(5*time.Second, always(0))
	p.saves(10 * time.Second)
	p.stopsAndCloses()
	p.passes(8 * time.Second)
	p.did = nil
	p.reply("ping", alive(time.Millisecond))
	if at := p.goesOn(time.Minute, always(time.Millisecond)); at != 0 || p.sent("stop") > 0 {
		t.Errorf("ended at %v, with %d stops", at, p.sent("stop"))
	}
}

func TestOneLatePingDoesNotMakeTheGuessCount(t *testing.T) {
	p := inPlay(t)
	p.goesOn(5*time.Second, always(0))
	p.saves(time.Millisecond)
	p.goesOn(3*time.Second, always(time.Millisecond))
	p.stopsAndCloses()
	p.did = nil
	p.passes(1500 * time.Millisecond)
	p.wantNo("one late ping", "send stop", "end")
	p.passes(500 * time.Millisecond)
	p.has("two late pings", "send stop")
}

func TestALateAnswerShowsThatTheProgramIsThere(t *testing.T) {
	p := inPlay(t)
	p.passes(5 * time.Second)
	old := p.last("ping")
	p.passes(1500 * time.Millisecond)
	p.wantAnswer(p.saves(time.Minute), "nothing yet")
	p.passes(time.Second)
	p.wantAnswer(p.saves(time.Minute), string(CodeBusy))
	p.says(fmt.Sprintf(`{"id":%d,%s}`, old, alive(0)))
	p.wantAnswer(p.saves(time.Minute), "nothing yet")
}

func TestOfTwoSavesEachIsOverForItself(t *testing.T) {
	p := inPlay(t)
	p.goesOn(5*time.Second, always(0))
	p.saves(time.Second)
	first := p.last("save")
	p.goesOn(1500*time.Millisecond, always(time.Millisecond))
	p.passes(time.Second)
	between := p.last("ping")
	p.saves(time.Second)
	if between < first || between > p.last("save") {
		t.Fatalf("the ping has %d, the saves %d and %d", between, first, p.last("save"))
	}
	p.stopsAndCloses()
	p.says(fmt.Sprintf(`{"id":%d,%s}`, between, alive(0)))
	p.wantNo("only the first is over", "send stop", "end")
	if until := p.c.run.writes.until(true); until != p.now.Add(3*time.Minute) {
		t.Errorf("until %v", until.Sub(p.began))
	}
	p.says(fmt.Sprintf(`{"id":%d,"error":{"code":"held","detail":""}}`, first))
	p.wantNo("the answer of the first", "send stop", "end")
	p.reply("save", fail(CodeBusy))
	p.has("the second is refused", "send stop")
}

func TestTheAnswerOfASaveThatCannotBeReadIsNoEndButTheNextPingIs(t *testing.T) {
	p := inPlay(t)
	p.saves(time.Second)
	p.stopsAndCloses()
	p.says(`{"id":3,"result"`)
	p.wantNo("a line that can't be read", "send stop", "end")
	p.passes(time.Second)
	p.reply("ping", alive(0))
	p.has("the next ping", "send stop")
}

func (p *play) sleepsFor(d time.Duration) { p.now = p.now.Add(d) }

func TestTheTimeThatThePCSleptIsNoTimeOfAWrite(t *testing.T) {
	for name, wakes := range map[string]func(p *play){
		"the timer":  func(p *play) { p.happens(tick{}) },
		"a line":     func(p *play) { p.reply("ping", alive(time.Second)) },
		"the caller": func(p *play) { p.stops(time.Hour) },
	} {
		p := inPlay(t)
		p.goesOn(5*time.Second, always(0))
		p.saves(time.Minute)
		p.goesOn(9500*time.Millisecond, always(time.Second))
		p.sleepsFor(8 * time.Hour)
		p.did = nil
		wakes(p)
		p.stopsAndCloses()
		if at := p.goesOn(2*time.Minute, always(time.Millisecond)); at != 0 || p.sent("stop") > 0 {
			t.Errorf("%s: ended at %v, with %d stops", name, at, p.sent("stop"))
		}
		p.goesOn(5*time.Second, always(0))
		if p.sent("stop") == 0 {
			t.Errorf("%s: it waits after the write", name)
		}
	}
}

func TestAfterASleepOfThePCThereIsRoomForAnAnswer(t *testing.T) {
	p := inPlay(t)
	p.goesOn(5*time.Second, always(0))
	p.saves(time.Millisecond)
	p.goesOn(2500*time.Millisecond, always(time.Millisecond))
	p.stopsAndCloses()
	p.passes(time.Second)
	p.did = nil
	p.sleepsFor(8 * time.Hour)
	p.happens(tick{})
	p.passes(2*time.Second - 1)
	p.wantNo("in 2 s after the PC woke", "send stop", "end")
	p.passes(1)
	p.has("after 2 s without an answer", "send stop")
}

func TestWhatIsDownWhenThePCSleptIsLetGoAtOnce(t *testing.T) {
	p := inPlay(t)
	p.says(pressLine("u4", 1, 3, 5, true))
	p.passes(5 * time.Second)
	p.reply("ping", alive(0))
	p.says(pressLine("u4", 1, 4, 6, true))
	p.did = nil
	p.sleepsFor(8 * time.Hour)
	p.says(statusLine("u4", 1, 5, StateReady))
	p.has("whatever comes first", "release u4")
}

func TestAnAnswerThatEndsALongWaitIsNoSleepOfThePC(t *testing.T) {
	p := inPlay(t)
	p.goesOn(5*time.Second, always(0))
	p.saves(3 * time.Minute)
	p.stops(time.Hour)
	p.goesOn(time.Minute, always(3*time.Minute))
	limit := p.c.run.writes.limit
	p.takes(p.c.step(p.now, lineRead{inRun{p.run}, answer{id: p.last("save"), result: []byte(`{"outcome":"stored"}`)}, nil}))
	p.reply("ping", alive(0))
	if p.happens(tick{}); !p.c.run.writes.limit.Equal(limit) {
		t.Errorf("the PC slept %v", p.c.run.writes.limit.Sub(limit))
	}
}

func TestABrokenLineIsNoReasonToMissThatThePCSlept(t *testing.T) {
	p := inPlay(t)
	p.saves(time.Minute)
	p.passes(10 * time.Second)
	p.breaks()
	p.happens(errorsEnded{inRun{p.run}})
	p.passes(10 * time.Second)
	p.sleepsFor(8 * time.Hour)
	p.happens(tick{})
	if at := p.endedAt(time.Hour); at < 8*time.Hour+59*time.Second || at > 8*time.Hour+time.Minute {
		t.Errorf("ended at %v, want after the 40 s that were left", at)
	}
}

func TestAWriteIsFinishedAfterAFaultOfTheProgram(t *testing.T) {
	const fault = `{"event":"fault","data":{"thread":"router","detail":"a panic"}}`
	left := func(at time.Duration) time.Duration { return max(10*time.Second-at, 3*time.Second) }
	for _, stops := range []bool{false, true} {
		p := inPlay(t)
		p.saves(3 * time.Minute)
		p.goesOn(12*time.Second, left)
		p.blocked = true
		p.asksCall("devices_changed", Use{}, Nothing{}, time.Minute)
		waits := p.saves(time.Minute)
		p.says(fault)
		p.wantAnswer(waits, string(CodeFailed))
		p.blocked = false
		p.happens(tick{})
		p.wantAnswer(p.saves(time.Minute), string(CodeFailed))
		if stops {
			p.stops(time.Hour)
		}
		p.did = nil
		p.passes(28 * time.Second)
		p.wantNo("40 s after the save began", "send stop", "close", "end")
		p.dies()
		if p.c.run.stage != clearing {
			t.Errorf("stage %d after its own end", p.c.run.stage)
		}
	}
	p := inPlay(t)
	p.saves(3 * time.Minute)
	p.goesOn(12*time.Second, left)
	p.says(fault)
	if at := p.endedAt(time.Hour); at < 190*time.Second || at > 192*time.Second {
		t.Errorf("a program that never ends by itself was ended at %v", at)
	}
}

func TestAShortSleepOfThePCIsNoTimeOfAWriteEither(t *testing.T) {
	for _, slept := range []time.Duration{3 * time.Second, 5900 * time.Millisecond, 20 * time.Second} {
		p := inPlay(t)
		p.saves(10 * time.Second)
		p.breaks()
		p.happens(errorsEnded{inRun{p.run}})
		p.passes(3500 * time.Millisecond)
		p.sleepsFor(slept)
		p.happens(tick{})
		if awake := p.endedAt(time.Hour) - slept; awake < 9*time.Second || awake > 10*time.Second {
			t.Errorf("after a sleep of %v it was ended %v later, without that sleep", slept, awake)
		}
	}
}

func TestAWriteWhoseEndIsUnknownAfterASleepOfThePCMayStillRun(t *testing.T) {
	const unknown = `"result":{"outcome":"unknown"}`
	for name, c := range map[string]struct {
		sleeps, closes, breaks bool
		least, most            time.Duration
	}{
		"nobody says that it is over":   {sleeps: true, least: 185 * time.Second, most: 192 * time.Second},
		"the device is closed":          {sleeps: true, closes: true, least: 21 * time.Second, most: 22 * time.Second},
		"the PC slept before the save":  {least: 6 * time.Second, most: 12 * time.Second},
		"the connection breaks instead": {sleeps: true, breaks: true, least: 10 * time.Second, most: 12 * time.Second},
	} {
		const slept = 10 * time.Minute
		p := inPlay(t)
		if !c.sleeps {
			p.sleepsFor(slept)
			p.happens(tick{})
		}
		p.saves(3 * time.Minute)
		p.goesOn(5*time.Second, func(at time.Duration) time.Duration { return 12*time.Second - at })
		if c.sleeps {
			p.sleepsFor(slept)
		}
		p.reply("save", unknown)
		p.says(statusLine("u4", 1, 3, StateSilent))
		p.goesOn(time.Second, always(0))
		if c.breaks {
			p.breaks()
			p.happens(errorsEnded{inRun{p.run}})
			if at := p.endedAt(time.Hour) - slept; at < c.least || at > c.most {
				t.Errorf("%s: ended at %v", name, at)
			}
			continue
		}
		p.stops(time.Hour)
		if p.sent("release") != 1 {
			t.Errorf("%s: %d releases", name, p.sent("release"))
		}
		at := time.Duration(0)
		if c.closes {
			at = p.goesOn(20*time.Second-p.at()+slept, always(0))
			p.says(statusLine("u4", 1, 4, StateClosed))
		}
		if at == 0 {
			at = p.goesOn(time.Hour, always(0))
		}
		if at -= slept; at < c.least || at > c.most {
			t.Errorf("%s: ended at %v, want from %v to %v", name, at, c.least, c.most)
		}
	}
}

func TestAfterStopWasSaidAWriteThatShowsUpIsNotCut(t *testing.T) {
	p := inPlay(t)
	p.letsGo(u4, 0)
	p.reply("release", done)
	p.goesOn(5*time.Second, always(0))
	p.passes(time.Second)
	ping := p.last("ping")
	p.stops(time.Hour)
	p.has("the stop", "send stop")
	p.says(fmt.Sprintf(`{"id":%d,%s}`, ping, alive(time.Millisecond)))
	p.passes(time.Minute)
	p.wantNo("during the write", "end")
	if at := p.endedAt(time.Hour); at != 186*time.Second {
		t.Errorf("ended at %v, want 180 s after the stop at 6 s", at)
	}
}

const (
	markEnv    = "COMMANDER_FAKE_MARK"
	writeTakes = 3 * time.Second
)

func writingProgram() int {
	var out sync.Mutex
	says := func(format string, args ...any) {
		out.Lock()
		defer out.Unlock()
		fmt.Printf(format+"\n", args...)
	}
	mark := func(text string) { os.WriteFile(os.Getenv(markEnv), []byte(text), 0o600) }
	var writes sync.WaitGroup
	defer writes.Wait()
	var began time.Time
	for in := newLines(os.Stdin); ; {
		line, err := in.next()
		if err != nil {
			return 0
		}
		m, _ := read(line, fromGo)
		c, ok := m.(call)
		if !ok {
			continue
		}
		switch c.name {
		case "hello":
			says(`{"id":%d,"result":{"protocol":1,"version":"writing","families":[]}}`, c.id)
		case "save":
			mark("begun")
			began = time.Now()
			writes.Go(func() {
				time.Sleep(writeTakes)
				mark("whole")
				says(`{"id":%d,"result":{"outcome":"stored"}}`, c.id)
			})
		case "ping":
			left := time.Duration(0)
			if !began.IsZero() && time.Since(began) < writeTakes {
				left = time.Millisecond
			}
			says(`{"id":%d,%s}`, c.id, alive(left))
		case "stop":
			return 0
		}
	}
}

func TestARealProgramFinishesAWriteThatTakesLonger(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "mark")
	t.Setenv(markEnv, mark)
	path, sum := self(t)
	p := New(Options{Path: path, SHA256: sum, Version: "v0.4.0", Args: []string{"writing"}, Logf: t.Logf})
	p.Start()
	p.became(t, Now{Phase: module.Running})
	go p.ask("save", Use{"u1", 1}, Wanted{Rev: 1}, 50*time.Millisecond)
	until(t, "the write begins", func() bool {
		_, err := os.Stat(mark)
		return !errors.Is(err, os.ErrNotExist)
	})
	if !p.Stop(WhyQuit, plenty) || !p.Close() {
		t.Error("it still runs")
	}
	if text, err := os.ReadFile(mark); string(text) != "whole" {
		t.Errorf("the write is %q, %v", text, err)
	}
}
