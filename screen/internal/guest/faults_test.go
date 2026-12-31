// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func (p *play) saves(wait time.Duration) caller {
	p.Helper()
	return p.asksCall("save", u4, Wanted{Rev: 1}, wait)
}

func TestASaveInABlockedPipeKeepsItsWholeTime(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	p.saves(3 * time.Minute)
	p.passes(time.Second)
	p.breaks()
	p.happens(errorsEnded{inRun{p.run}})
	p.passes(9 * time.Second)
	p.blocked = false
	p.happens(tick{})
	if at := p.endedAt(time.Hour); at != 190*time.Second {
		t.Errorf("ended at %v, want 180 s after the write was done at 10 s", at)
	}
}

func TestASaveThatIsReadLongAfterTheStopIsNotCutByAPing(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	p.saves(3 * time.Minute)
	p.stops(time.Hour)
	p.passes(170 * time.Second)
	p.blocked = false
	p.happens(tick{})
	p.passes(time.Second)
	p.reply("ping", alive(100*time.Second))
	told := p.at()
	if at := p.endedAt(time.Hour); at < told+100*time.Second {
		t.Errorf("ended at %v, and the write takes until %v", at, told+100*time.Second)
	}
}

func TestAStopThatHadToWaitAfterAllIsStillSaid(t *testing.T) {
	p := inPlay(t)
	p.letsGo(u4, 0)
	p.reply("release", done)
	p.passes(5 * time.Second)
	ping := p.last("ping")
	p.blocked = true
	p.asksCall("devices_changed", Use{}, Nothing{}, time.Minute)
	p.stops(time.Hour)
	p.passes(500 * time.Millisecond)
	p.says(fmt.Sprintf(`{"id":%d,%s}`, ping, alive(10*time.Second)))
	p.did, p.blocked = nil, false
	p.happens(tick{})
	p.passes(9 * time.Second)
	p.wantNo("during the write", "send stop", "close", "end")
	p.passes(time.Second)
	p.has("after it", "send stop")
}

func TestASaveThatIsNeverReadHoldsUpTheEndForItsOwnTime(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	p.saves(time.Minute)
	if at := p.endedAt(time.Hour); at != time.Minute {
		t.Errorf("ended at %v", at)
	}
}

func TestASaveInTheQueueIsRefusedAtTheMomentOfTheStop(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	p.asksCall("read", u4, Nothing{}, time.Minute)
	save := p.saves(time.Minute)
	p.did = nil
	p.stops(time.Hour)
	p.wantAnswer(save, string(CodeStopping))
	p.blocked = false
	p.happens(tick{})
	p.wantAnswer(p.saves(time.Minute), string(CodeStopping))
	p.passes(time.Minute)
	if p.sent("save") != 0 {
		t.Error("the save was sent")
	}
}

func TestAStopWhileTheFileIsCheckedStartsNothing(t *testing.T) {
	p := newPlay(t)
	p.happens(startAsked{})
	stopped := p.stops(2 * time.Hour)
	p.happens(fileChecked{inRun{p.run}})
	p.passes(time.Hour)
	p.happens(startAsked{})
	p.wantAnswer(stopped, "nothing yet")
	p.want("a stop during the check", "now starting", "check", "drop", "now stopping")
	p.happens(startFailed{inRun{p.run}, dropped()})
	p.wantAnswer(stopped, "yes")
	p.want("the file is closed", "now stopped")
	p.happens(startAsked{})
	p.want("another start", "now starting", "check")
}

func TestAStopDuringTheStartWaitsForIt(t *testing.T) {
	p := newPlay(t)
	p.checks()
	now, later := p.stops(0), p.stops(time.Minute)
	p.wantAnswer(now, errStillThere.Error())
	p.passes(time.Second)
	p.wantAnswer(later, "nothing yet")
	p.did = nil
	p.happens(startedUp{inRun: inRun{p.run}})
	p.want("it is told to stop, and nothing else", "now stopping", "send stop", "close")
	p.dies()
	p.happens(processFreed{inRun{p.run}})
	p.wantAnswer(later, "yes")
}

func TestAReleaseThatIsRefusedLateIsAskedAgain(t *testing.T) {
	for _, code := range []Code{CodeTooLate, CodeBusy} {
		p := inPlay(t)
		stopped := p.letsGo(u4, time.Hour)
		p.says(fmt.Sprintf(`{"id":%d,"error":{"code":"held","detail":""}}`, maxNumber))
		p.passes(5 * time.Second)
		for range 3 {
			p.passes(time.Second)
			p.reply("ping", alive(0))
		}
		if n := p.sent("release"); n != 1 {
			t.Errorf("%s: asked %d times before its answer", code, n)
		}
		p.reply("release", fail(code))
		p.passes(busyWait)
		if n := p.sent("release"); n != 2 {
			t.Errorf("%s: asked %d times", code, n)
		}
		p.reply("release", done)
		p.wantAnswer(stopped, "yes")
	}
}

func TestAReadyRightAfterTheAnswerToSleepOpensTheKeys(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	p.asksCall("sleep", Use{}, Nothing{}, 0)
	p.want("before the message", "release u4", "send sleep")
	p.reply("sleep", done)
	p.says(statusLine("u4", 1, 3, StateReady))
	p.says(pressLine("u4", 1, 4, 5, true))
	p.want("the first press", "device ready", "u4 5 true")
}

func TestAnAnswerToAnOldPingStillCountsAfterAThousandOtherCalls(t *testing.T) {
	p := inPlay(t)
	p.passes(5 * time.Second)
	old := p.last("ping")
	p.passes(time.Second)
	for range 2 * maxQueue {
		p.asksCall("down", u4, Key{ControlKey, 1}, time.Millisecond)
		p.passes(time.Millisecond)
	}
	p.says(fmt.Sprintf(`{"id":%d,%s}`, old, alive(time.Minute)))
	told := p.at()
	if at := p.endedAt(time.Hour); at != told+time.Minute {
		t.Errorf("ended at %v, want a minute after %v", at, told)
	}
}

func TestAProgramThatOwesTooManyAnswersIsEnded(t *testing.T) {
	p := inPlay(t)
	for n := 3; p.sent("ping") < maxQueue+20; n++ {
		p.passes(time.Second)
		p.says(statusLine("u4", 1, n, StateReady))
		if p.c.run.stage != running {
			if owed := p.sent("ping"); owed != maxQueue {
				t.Errorf("ended after %d pings", owed)
			}
			if p.c.says.Cause != CauseHung {
				t.Errorf("%+v", p.c.says)
			}
			return
		}
	}
	t.Error("it still runs")
}

func TestAnEndThatWaitsForAWriteCallsOffTheOnesBehindIt(t *testing.T) {
	p := inPlay(t)
	p.saves(3 * time.Minute)
	for range maxQueue {
		p.asksCall("wake", Use{}, Nothing{}, time.Millisecond)
	}
	p.goesOn(time.Second, always(time.Minute))
	if p.c.run.stage != ending || p.sent("release") != 1 {
		t.Errorf("stage %d, with %d releases", p.c.run.stage, p.sent("release"))
	}
	if at := p.goesOn(time.Minute, always(time.Minute)); at != 0 {
		t.Errorf("ended at %v, during the write", at)
	}
}

func TestADeviceThatWasStoppedIsClosedAtTheEndOfTheProgram(t *testing.T) {
	p := inPlay(t)
	stopped := p.letsGo(u4, time.Hour)
	p.did = nil
	p.dies()
	p.wantAnswer(stopped, "yes")
	p.has("the last report", "device closed")
}

func TestAPressAfterTheReleaseOfADeviceDoesNothing(t *testing.T) {
	p := inPlay(t)
	p.says(pressLine("u4", 1, 3, 5, true))
	p.letsGo(u4, time.Minute)
	p.says(pressLine("u4", 1, 4, 6, true))
	p.says(statusLine("u4", 1, 5, StateReady))
	p.says(pressLine("u4", 1, 6, 6, true))
	p.want("let go", "u4 5 true", "device stopping", "release u4", "send release")
	p.reply("release", done)
	p.says(statusLine("u4", 1, 7, StateReady))
	p.says(pressLine("u4", 1, 8, 6, true))
	p.want("closed", "device closed")
}

func TestAnOlderEventTurnsNothingBack(t *testing.T) {
	p := inPlay(t)
	p.says(pressLine("u4", 1, 3, 5, true))
	p.says(pressLine("u4", 1, 4, 5, false))
	p.did = nil
	p.says(statusLine("u4", 1, 2, StateReady))
	p.says(pressLine("u4", 1, 3, 5, true))
	p.want("two events again", "release u4", "release u4")
}

func TestAStatusAfterClosedOpensNothing(t *testing.T) {
	p := inPlay(t)
	p.says(statusLine("u4", 1, 3, StateClosed))
	p.did = nil
	p.says(statusLine("u4", 1, 4, StateReady))
	p.says(pressLine("u4", 1, 5, 5, true))
	p.want("nobody uses it")
}

func TestTheEndWaitsForAWriteThatAPingToldOf(t *testing.T) {
	p := inPlay(t)
	p.passes(5 * time.Second)
	p.reply("ping", alive(42*time.Second))
	p.stops(time.Hour)
	p.wantNo("at the stop", "send stop", "close", "end")
	if at := p.endedAt(time.Hour); at != 53*time.Second {
		t.Errorf("ended at %v, want 5 + 42 + 6 s", at)
	}
}

func TestAPingFromBeforeASaveDoesNotEndItsTime(t *testing.T) {
	p := inPlay(t)
	p.passes(5 * time.Second)
	p.saves(time.Minute)
	p.reply("ping", alive(0))
	p.breaks()
	p.happens(errorsEnded{inRun{p.run}})
	if at := p.endedAt(time.Hour); at != 65*time.Second {
		t.Errorf("ended at %v", at)
	}
}

func (p *play) cannotWrite() {
	p.Helper()
	p.written = true
	p.happens(lineWritten{inRun{p.run}, errors.New("the pipe is being closed")})
}

func TestWhatTheProgramWroteBeforeItEndedIsReadFirst(t *testing.T) {
	p := inPlay(t)
	save := p.saves(3 * time.Minute)
	id := p.last("save")
	p.says(pressLine("u4", 1, 3, 5, true))
	p.did, p.blocked = nil, true
	other := p.asksCall("read", u4, Nothing{}, time.Minute)
	p.cannotWrite()
	p.want("the keys", "send read", "release u4")
	p.wantAnswer(p.asksCall("read", u4, Nothing{}, 0), "read: "+errEnded.Error())
	p.passes(500 * time.Millisecond)
	p.says(pressLine("u4", 1, 4, 6, true))
	p.says(statusLine("u4", 1, 5, StateReady))
	p.says(pressLine("u4", 1, 6, 6, true))
	p.wantNo("a press after that", "u4 6 true", "end")
	p.says(fmt.Sprintf(`{"id":%d,"result":{"outcome":"stored"}}`, id))
	p.wantAnswer(save, "yes")
	p.wantAnswer(other, "nothing yet")
	p.breaks()
	p.has("the end of what it wrote", "now stopping")
	p.wantAnswer(other, "read: "+errEnded.Error())
	if p.c.says.Cause != CauseEnded {
		t.Errorf("%+v", p.c.says)
	}
}

func TestAProgramThatClosesOnlyItsInputIsEndedAfterASecond(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	p.asksCall("read", u4, Nothing{}, 0)
	p.cannotWrite()
	if at := p.endedAt(time.Hour); at != 1100*time.Millisecond {
		t.Errorf("ended at %v", at)
	}
}

func TestAUseOfAnOldProgramChangesNothing(t *testing.T) {
	p := inPlay(t)
	old := p.run
	p.dies()
	p.happens(processFreed{inRun{old}})
	p.passes(time.Second)
	p.happens(fileChecked{inRun{p.run}})
	p.runs()
	p.says(foundLine("u4", "a"))
	p.asksUse("u4")
	p.reply("use", done)
	p.says(statusLine("u4", 2, 2, StateReady))
	p.did = nil
	for _, what := range []happened{
		lineRead{inRun{old}, Event{Name: "status", Use: Use{"u4", 2}, N: 3, Data: Status{State: StateClosed}}, nil},
		outputEnded{inRun{old}, errEnded}, lineWritten{inRun{old}, errEnded}, processEnded{inRun{old}, nil}, processFreed{inRun{old}},
	} {
		p.happens(what)
	}
	p.wantAnswer(p.letsGo(u4, 0), "yes")
	p.says(pressLine("u4", 2, 3, 5, true))
	p.want("only the press", "u4 5 true")
}

func TestAPipeThatIsBlockedIsSilenceToo(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	if at := p.endedAt(time.Minute); at != 15*time.Second {
		t.Errorf("ended at %v", at)
	}
}

func TestTheTimeThatThePCSleptIsNoSilence(t *testing.T) {
	p := inPlay(t)
	p.passes(10500 * time.Millisecond)
	if p.c.run.ping.late != 1 || p.sent("ping") != 2 {
		t.Fatalf("%d pings, %+v", p.sent("ping"), p.c.run.ping)
	}
	p.now = p.now.Add(8 * time.Hour)
	p.happens(tick{})
	p.wantNo("after the sleep", "end")
	p.passes(5 * time.Second)
	p.reply("ping", alive(0))
	p.wantNo("after an answer", "end")
	if at := p.endedAt(time.Minute); at < 8*time.Hour+30*time.Second {
		t.Errorf("ended at %v", at)
	}
}

func TestAStopAndAnotherTryInAnyOrderStartNothing(t *testing.T) {
	for _, stopFirst := range []bool{true, false} {
		p := newPlay(t)
		p.checks()
		p.happens(startFailed{inRun{p.run}, &notStarted{CauseNotStarted, errors.New("no memory")}})
		p.did = nil
		if stopFirst {
			p.stops(0)
			p.happens(againAsked{})
			p.passes(time.Hour)
			p.want("stopped", "now stopped")
			continue
		}
		p.happens(againAsked{})
		p.stops(0)
		p.happens(fileChecked{inRun{p.run}})
		p.passes(time.Hour)
		p.wantNo("stopped after another try", "start")
	}
}
