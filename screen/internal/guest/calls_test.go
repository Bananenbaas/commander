// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func (p *play) wantReply(who caller, got any, err error) {
	p.Helper()
	r, ok := p.answers[who]
	if !ok || r.got != got || !errors.Is(r.err, err) {
		p.Errorf("the caller got %+v (%v), want %+v, %v", r, ok, got, err)
	}
}

func (p *play) lastLine() string {
	p.Helper()
	return string(p.lines[len(p.lines)-1].line)
}

func TestAnswersComeInAnyOrder(t *testing.T) {
	p := inPlay(t)
	ping := p.asksCall("ping", Use{}, Nothing{}, 0)
	if want := `{"id":3,"call":"ping","within":1000,"args":{}}`; !sameJSON(t, []byte(p.lastLine()), []byte(want)) {
		t.Error(p.lastLine())
	}
	down := p.asksCall("down", u4, Key{ControlKey, 5}, 0)
	if want := `{"id":4,"call":"down","unit":"u4","gen":1,"within":100,"args":{"control":"key","index":5}}`; !sameJSON(t, []byte(p.lastLine()), []byte(want)) {
		t.Error(p.lastLine())
	}
	p.says(`{"id":4,"result":{"down":true}}`)
	p.wantAnswer(ping, "nothing yet")
	p.wantReply(down, Down{true}, nil)
	p.says(`{"id":3,"result":{"units":3,"critical_ms":7}}`)
	p.wantReply(ping, Alive{3, 7}, nil)
}

func TestAnErrorOfTheProgramKeepsItsCode(t *testing.T) {
	p := inPlay(t)
	apply := p.asksCall("apply", u4, Wanted{Rev: 1}, 0)
	p.reply("apply", fail(CodeHeld))
	p.wantAnswer(apply, string(CodeHeld))
}

func TestACallWithoutAnAnswerReturnsAndTheLateAnswerDoesNoHarm(t *testing.T) {
	p := inPlay(t)
	first := p.asksCall("down", u4, Key{ControlKey, 5}, 0)
	p.passes(100*time.Millisecond - 1)
	p.wantAnswer(first, "nothing yet")
	p.passes(1)
	p.wantReply(first, nil, errLate)
	old := p.last("down")
	again := p.asksCall("down", u4, Key{ControlKey, 5}, 0)
	p.says(fmt.Sprintf(`{"id":%d,"result":{"down":true}}`, old))
	p.wantAnswer(again, "nothing yet")
	p.reply("down", `"result":{"down":false}`)
	p.wantReply(again, Down{false}, nil)
}

func TestAResultThatDoesNotFitIsAnErrorAndGetsNoAnswer(t *testing.T) {
	p := inPlay(t)
	ping := p.asksCall("ping", Use{}, Nothing{}, 0)
	p.did = nil
	p.reply("ping", `"result":{"units":3}`)
	p.wantAnswer(ping, string(CodeBadArgs))
	p.want("nothing is written")
}

func TestAUseWhoseResultDoesNotFitMayBeOpen(t *testing.T) {
	p := inPlay(t)
	p.says(foundLine("u5", "b"))
	used := p.asksUse("u5")
	p.did = nil
	p.reply("use", `"result":[]`)
	p.wantReply(used, Use{"u5", 2}, nil)
	p.want("it may be open", "device silent")
}

func TestADeviceHasAtMostThreeOpenCallsBesideARelease(t *testing.T) {
	const most = maxOpenCalls - 1
	p := inPlay(t)
	var open []caller
	for range most {
		open = append(open, p.asksCall("read", u4, Nothing{}, 0))
	}
	p.wantAnswer(p.asksCall("read", u4, Nothing{}, 0), string(CodeBusy))
	p.wantAnswer(p.asksCall("read", u3, Nothing{}, 0), "nothing yet")
	p.wantAnswer(p.asksCall("ping", Use{}, Nothing{}, 0), "nothing yet")
	p.says(fmt.Sprintf(`{"id":%d,"result":{}}`, 4))
	p.wantAnswer(open[1], "yes")
	p.wantAnswer(p.asksCall("read", u4, Nothing{}, 0), "nothing yet")
	p.passes(5 * time.Second)
	for range most {
		p.wantAnswer(p.asksCall("read", u4, Nothing{}, 0), "nothing yet")
	}
	p.did = nil
	p.letsGo(u4, 0)
	p.has("a release after three others", "send release")
}

func TestTheEndOfTheProgramEndsEveryCall(t *testing.T) {
	p := inPlay(t)
	save := p.saves(time.Minute)
	p.breaks()
	p.wantReply(save, nil, errEnded)
	p.wantReply(p.asksCall("ping", Use{}, Nothing{}, 0), nil, errEnded)
}

func TestAProgramThatDoesNotReadHoldsUpNoCall(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	first, second := p.asksCall("down", u4, Key{ControlKey, 1}, 0), p.asksCall("down", u4, Key{ControlKey, 2}, 0)
	p.passes(100 * time.Millisecond)
	p.wantReply(first, nil, errLate)
	p.wantReply(second, nil, errUnsent)
	if errors.Is(p.answers[first].err, errUnsent) {
		t.Error("the first may have been read")
	}
	p.asksCall("ping", Use{}, Nothing{}, 0)
	p.did, p.blocked = nil, false
	p.happens(tick{})
	p.want("what nobody waits for is not written", "send ping")
}

func TestTooManyLinesForAProgramThatDoesNotRead(t *testing.T) {
	p := inPlay(t)
	p.blocked = true
	for range maxQueue + 1 {
		p.wantAnswer(p.asksCall("ping", Use{}, Nothing{}, time.Second), "nothing yet")
	}
	p.wantAnswer(p.asksCall("ping", Use{}, Nothing{}, time.Second), string(CodeBusy))
	p.passes(time.Second)
	p.wantAnswer(p.asksCall("ping", Use{}, Nothing{}, time.Second), "nothing yet")
}

func TestWhatCannotBeReadIsAnsweredButNeverALineWithAnError(t *testing.T) {
	p := inPlay(t)
	for n, c := range []struct {
		text  string
		words []string
	}{
		{`not json`, []string{`"bad_args"`}},
		{`{"id":9,"call":"format_disk","within":1000,"args":{}}`, []string{`"not_allowed"`, `"id":9`}},
		{`{"error":{"code":"bad_args","detail":"a line"}}`, nil},
		{`{"id":77,"error":{"code":"held","detail":""}}`, nil},
		{`{"id":77,"result":{}}`, nil},
		{`{"id":77,"error":"nope"}`, nil},
		{`{"id":77,"error":{"code":"tired","detail":""}}`, nil},
	} {
		p.says(pressLine("u4", 1, 3+n, 5, true))
		before := len(p.lines)
		p.did = nil
		p.says(c.text)
		if len(p.lines)-before != min(1, len(c.words)) {
			t.Errorf("%s: %d lines go back", c.text, len(p.lines)-before)
			continue
		}
		for _, word := range c.words {
			if !strings.Contains(p.lastLine(), word) {
				t.Errorf("%s: %s", c.text, p.lastLine())
			}
		}
		_, wrong := read([]byte(c.text), fromRust)
		if released := strings.Contains(strings.Join(p.did, " "), "release u4"); released != (wrong != nil) {
			t.Errorf("%s: %q", c.text, p.did)
		}
	}
}

func TestTheInputClosesAfterWhatStillWaits(t *testing.T) {
	p := inPlay(t)
	p.letsGo(u4, 0)
	p.reply("release", done)
	p.did, p.blocked = nil, true
	p.asksCall("devices_changed", Use{}, Nothing{}, time.Minute)
	p.asksCall("devices_changed", Use{}, Nothing{}, time.Minute)
	p.stops(time.Hour)
	p.want("blocked", "send devices_changed", "release u4", "now stopping")
	p.blocked = false
	p.happens(tick{})
	p.want("in order", "send devices_changed", "send stop", "close")
	p.wantReply(p.asksCall("ping", Use{}, Nothing{}, 0), nil, errEnded)
}

func TestAnAnswerThatIsThereBeforeTheTimerIsNotLate(t *testing.T) {
	p := inPlay(t)
	down := p.asksCall("down", u4, Key{ControlKey, 5}, 0)
	p.now = p.now.Add(time.Second)
	p.reply("down", `"result":{"down":true}`)
	p.wantReply(down, Down{true}, nil)
}

func TestAUseThatStillWaitsWhenTheProgramEnds(t *testing.T) {
	p := inPlay(t)
	p.says(foundLine("u5", "b"))
	used := p.asksUse("u5")
	p.dies()
	p.wantReply(used, nil, errEnded)
	p.happens(processFreed{inRun{p.run}})
	p.passes(time.Second)
	p.happens(fileChecked{inRun{p.run}})
	p.runs()
	p.says(foundLine("u5", "b"))
	again := p.asksUse("u5")
	p.reply("use", done)
	p.wantReply(again, Use{"u5", 3}, nil)
}

func TestAStatusGoesOnlyToTheUseItIsAbout(t *testing.T) {
	p := inPlay(t)
	p.letsGo(u4, time.Minute)
	p.reply("release", done)
	p.asksUse("u4")
	p.reply("use", done)
	p.did = nil
	p.says(statusLine("u4", 1, 3, StateClosed))
	p.want("a status of the old use")
}

func TestASecondSleepWaitsForItsOwnAnswer(t *testing.T) {
	p := inPlay(t)
	p.slowKeys = true
	p.asksCall("sleep", Use{}, Nothing{}, 0)
	one := p.keysAsked
	p.asksCall("sleep", Use{}, Nothing{}, 0)
	p.happens(keysTold{one})
	p.reply("sleep", done)
	p.says(statusLine("u4", 1, 3, StateReady))
	p.did = nil
	p.says(pressLine("u4", 1, 4, 5, true))
	p.want("the second sleep isn't sent yet")
	p.slowKeys = false
	p.happens(tick{})
	p.want("now it is", "send sleep")
	p.reply("sleep", done)
	p.says(statusLine("u4", 1, 5, StateReady))
	p.says(pressLine("u4", 1, 6, 5, true))
	p.has("after its own answer", "u4 5 true")
}

func TestAWakeCallsOffASleepThatWasNotSent(t *testing.T) {
	p := inPlay(t)
	p.slowKeys = true
	slept := p.asksCall("sleep", Use{}, Nothing{}, 0)
	p.asksCall("wake", Use{}, Nothing{}, 0)
	p.wantReply(slept, nil, errUnsent)
	p.slowKeys = false
	p.happens(tick{})
	if p.sent("sleep") != 0 {
		t.Error("a sleep after the wake")
	}
	p.reply("wake", done)
	p.says(statusLine("u4", 1, 3, StateReady))
	p.did = nil
	p.says(pressLine("u4", 1, 4, 5, true))
	p.want("awake", "u4 5 true")
}

const keepLine = `{"id":%d,"call":"keep","unit":"u3","gen":1,"within":5000,"args":{"name":"a","piece":1,"of":1,"data":"AAEC"}}`

func keeping(t *testing.T, keep func(context.Context, Use, Piece) error, f func(b *bench, r *fakeRun)) {
	t.Helper()
	onBench(t, func(b *bench) {
		o := b.o
		o.Keep = keep
		b.again(o)
		b.p.Start()
		r := b.nextReady()
		f(b, r)
		r.dies()
	})
}

func (r *fakeRun) hearsWords(words ...string) {
	r.t.Helper()
	got := r.hears()
	for _, word := range words {
		if !strings.Contains(got, word) {
			r.t.Errorf("%s, and %s isn't there", got, word)
		}
	}
}

func TestAnswersToTheProgramWaitForTheDisk(t *testing.T) {
	disk := make(map[string]chan error)
	for _, name := range []string{"a", "b"} {
		disk[name] = make(chan error)
	}
	keep := func(_ context.Context, of Use, p Piece) error {
		if of != u3 || string(p.Data) != "\x00\x01\x02" {
			t.Errorf("%v %+v", of, p)
		}
		return <-disk[p.Name]
	}
	keeping(t, keep, func(b *bench, r *fakeRun) {
		for id := range maxOpenCalls + 1 {
			r.says(fmt.Sprintf(keepLine, id+1))
		}
		r.hearsWords(`"busy"`, `"id":5`)
		disk["a"] <- nil
		r.hearsWords(`"result":{}`)
		disk["a"] <- errors.New("the disk is full")
		r.hearsWords(`"failed"`)
		disk["a"] <- failure(CodeRefused, "no")
		r.hearsWords(`"refused"`)
		disk["a"] <- nil
		r.hears()
		r.says(fmt.Sprintf(keepLine, 9))
		disk["a"] <- nil
		r.hearsWords(`"id":9`)
	})
}

func TestThePiecesOfADeviceAreKeptOneByOneInTheirOrder(t *testing.T) {
	for range 20 {
		var mu sync.Mutex
		var began []string
		now := map[Unit]int{}
		keep := func(_ context.Context, of Use, p Piece) error {
			mu.Lock()
			began = append(began, fmt.Sprintf("%s %d", of.Unit, p.Piece))
			if now[of.Unit]++; now[of.Unit] > 1 {
				t.Errorf("%d pieces of %s at once", now[of.Unit], of.Unit)
			}
			mu.Unlock()
			time.Sleep(time.Second)
			mu.Lock()
			defer mu.Unlock()
			now[of.Unit]--
			return nil
		}
		keeping(t, keep, func(b *bench, r *fakeRun) {
			r.listens(silent)
			for i, unit := range []Unit{"u3", "u4"} {
				for n := range maxOpenCalls {
					r.says(fmt.Sprintf(`{"id":%d,"call":"keep","unit":"%s","gen":1,"within":5000,"args":{"name":"a","piece":%d,"of":4,"data":""}}`, 10*i+n+1, unit, n+1))
				}
				synctest.Wait()
			}
			time.Sleep(10 * time.Second)
		})
		for _, unit := range []string{"u3", "u4"} {
			var got []string
			for _, one := range began {
				if strings.HasPrefix(one, unit) {
					got = append(got, one[3:])
				}
			}
			if strings.Join(got, "") != "1234" {
				t.Fatalf("%s: %q", unit, began)
			}
		}
	}
}

func TestAPieceThatWaitsWhenTheProgramEndsIsNotKept(t *testing.T) {
	var kept []uint32
	keep := func(ctx context.Context, _ Use, p Piece) error {
		kept = append(kept, uint32(p.Piece))
		<-ctx.Done()
		return ctx.Err()
	}
	keeping(t, keep, func(b *bench, r *fakeRun) {
		r.says(fmt.Sprintf(keepLine, 1))
		r.says(fmt.Sprintf(keepLine, 2))
		synctest.Wait()
	})
	if len(kept) != 1 {
		t.Errorf("%d pieces were kept", len(kept))
	}
}

func TestTheEndTellsTheOneWhoKeepsToStop(t *testing.T) {
	told := false
	keep := func(ctx context.Context, _ Use, _ Piece) error {
		<-ctx.Done()
		told = true
		return ctx.Err()
	}
	keeping(t, keep, func(b *bench, r *fakeRun) {
		r.says(fmt.Sprintf(keepLine, 1))
		synctest.Wait()
	})
	if !told {
		t.Error("nobody told it")
	}
}

func TestAKeepThatNobodyDoesIsRefused(t *testing.T) {
	keeping(t, nil, func(b *bench, r *fakeRun) {
		r.says(fmt.Sprintf(keepLine, 1))
		r.hearsWords(`"not_allowed"`)
	})
}

func TestAFloodEndsTheConnectionAndIsReadToTheEnd(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		r.says(pressLine("u4", 1, 3, 5, true))
		go io.WriteString(r.out, strings.Repeat("a", 2*maxEnd))
		b.want("a flood", "u4 5 true", "release u4")
		time.Sleep(lastWords)
		b.want("after its last words", "free")
		if !b.log.has(errFlood.Error()) {
			t.Errorf("%q", b.log.text)
		}
	})
}

func TestALineThatIsTooLongIsAnswered(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(strings.Repeat("a", maxLine+1))
		r.hearsWords(`"bad_args"`)
		r.dies()
	})
}

func TestAStoredWriteOutlivesAFlood(t *testing.T) {
	inUse(t, func(b *bench, r *fakeRun, _ *usedDevice) {
		began := time.Now()
		b.saves(time.Minute)
		r.hears()
		io.WriteString(r.out, strings.Repeat("a", 2*maxEnd))
		time.Sleep(time.Second)
		r.says("it goes on, and nobody holds it up")
		time.Sleep(2 * time.Minute)
		r.wasEnded(t, began, time.Minute, time.Minute)
	})
}
