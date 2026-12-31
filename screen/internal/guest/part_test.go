// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/child"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

type farSide struct {
	t     *testing.T
	lines *lines
	in    *io.PipeReader
	out   *io.PipeWriter
}

func (f *farSide) says(text string) {
	f.t.Helper()
	if _, err := io.WriteString(f.out, text+"\n"); err != nil {
		f.t.Errorf("saying %.80s: %v", text, err)
	}
}

func (f *farSide) hears() string {
	f.t.Helper()
	line, err := f.lines.next()
	if err != nil {
		f.t.Fatalf("nothing came: %v", err)
	}
	if _, wrong := read(line, fromGo); wrong != nil {
		f.t.Errorf("%s: %v", line, wrong)
	}
	return string(line)
}

func (f *farSide) hearsCall() call {
	f.t.Helper()
	text := f.hears()
	m, _ := read([]byte(text), fromGo)
	c, ok := m.(call)
	if !ok {
		f.t.Fatalf("%s is no call", text)
	}
	return c
}

func (f *farSide) hangsUp() { f.in.Close(); f.out.Close() }

type logged struct {
	mu   sync.Mutex
	text []string
}

func (l *logged) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.text = append(l.text, fmt.Sprintf(format, args...))
}

func (l *logged) has(part string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Contains(strings.Join(l.text, "\n"), part)
}

type fakeRun struct {
	*farSide
	errors *io.PipeWriter

	once  sync.Once
	stuck chan struct{}
	gone  chan struct{}

	mu   sync.Mutex
	when []time.Time
}

func (r *fakeRun) ends() []time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.when)
}

func (r *fakeRun) sticks() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stuck = make(chan struct{})
}

func (r *fakeRun) isEnded() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-r.gone:
		return true
	default:
	}
	r.when = append(r.when, time.Now())
	if r.stuck == nil {
		r.dies()
		return true
	}
	return false
}

func (r *fakeRun) comesLoose() { close(r.stuck); r.dies() }

func (r *fakeRun) dies() {
	r.once.Do(func() {
		r.hangsUp()
		r.errors.Close()
		close(r.gone)
	})
}

type bench struct {
	*testing.T
	p     *Program
	o     Options
	log   logged
	began time.Time

	mu     sync.Mutex
	did    []string
	starts []time.Duration
	runs   chan *fakeRun
	broken error
}

func (b *bench) breaks(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.broken = err
}

func (b *bench) note(format string, args ...any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.did = append(b.did, fmt.Sprintf(format, args...))
}

func (b *bench) take() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	did := b.did
	b.did = nil
	return did
}

func (b *bench) want(what string, want ...string) {
	b.Helper()
	synctest.Wait()
	if got := b.take(); !slices.Equal(got, want) {
		b.Errorf("%s: %q, want %q", what, got, want)
	}
}

func (b *bench) start(child.Options) (*process, error) {
	b.mu.Lock()
	b.starts = append(b.starts, time.Since(b.began))
	broken := b.broken
	b.mu.Unlock()
	if broken != nil {
		return nil, broken
	}
	there, in := io.Pipe()
	out, theirs := io.Pipe()
	errs, theirErrs := io.Pipe()
	r := &fakeRun{farSide: &farSide{t: b.T, lines: newLines(there), in: there, out: theirs}, errors: theirErrs, gone: make(chan struct{})}

	b.runs <- r
	return &process{
		in: in, out: out, err: errs,
		over: func() <-chan struct{} { return r.gone },
		end:  func(time.Duration) bool { return r.isEnded() },
		exit: func() error { <-r.gone; return errors.New("exit status 1") },
		free: func() { b.note("free") },
	}, nil
}

func (b *bench) at(unit Unit) Place {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Place{len(b.starts), unit}
}

func (b *bench) next() *fakeRun {
	b.Helper()
	synctest.Wait()
	select {
	case r := <-b.runs:
		return r
	default:
		b.Fatal("the program was not started")
		return nil
	}
}

const welcome = `{"id":1,"result":{"protocol":1,"version":"0.4.0","families":["razer"]}}`

func (b *bench) nextReady() *fakeRun {
	b.Helper()
	r := b.next()
	if got := r.hearsCall(); got.name != "hello" {
		b.Fatalf("first came %+v", got)
	}
	r.says(welcome)
	synctest.Wait()
	if got := b.p.Now(); got != (Now{Phase: module.Running}) {
		b.Fatalf("after hello: %+v", got)
	}
	return r
}

func (b *bench) nextUsed() *fakeRun {
	b.Helper()
	r := b.nextReady()
	if _, err := b.p.Use(b.at("u4"), nil); codeIn(err) != CodeNotConnected {
		b.Errorf("used before it was found: %v", err)
	}
	r.says(foundLine("u4", "a"))
	synctest.Wait()
	used := make(chan error, 1)
	go func() { _, err := b.p.Use(b.at("u4"), nil); used <- err }()
	r.hears()
	r.says(`{"id":2,"result":{}}`)
	r.says(statusLine("u4", 1, 2, StateReady))
	if err := <-used; err != nil {
		b.Fatal(err)
	}
	synctest.Wait()
	return r
}

func (r *fakeRun) answersPing() call {
	r.t.Helper()
	got := r.hearsCall()
	if got.name != "ping" {
		r.t.Fatalf("came %+v, and no ping", got)
	}
	r.says(fmt.Sprintf(`{"id":%d,"result":{"units":1,"critical_ms":0}}`, got.id))
	return got
}

func onBench(t *testing.T, f func(b *bench)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(path, []byte("a program"), 0o600); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		b := &bench{T: t, began: time.Now(), runs: make(chan *fakeRun, 10)}
		b.o = Options{
			Path: path, Version: devVersion, Families: []string{"razer"}, Logf: b.log.logf,
			Press:   func(of Use, p Press) { b.note("%s %d %v", of.Unit, p.Index, p.Down) },
			Release: func(unit Unit, _ string) { b.note("release %s", unit) },
			start:   b.start,
		}
		b.p = New(b.o)
		f(b)
		stopped := make(chan bool)
		go func() { stopped <- b.p.Stop(WhyQuit, time.Hour) }()
		synctest.Wait()
		for len(b.runs) > 0 {
			(<-b.runs).dies()
		}
		if !<-stopped {
			t.Error("it didn't stop")
		}
		if !b.p.Close() {
			t.Error("it didn't close")
		}
	})
}

func (b *bench) again(o Options) {
	b.p.Close()
	b.p = New(o)
}

func TestTheProgramIsGreetedAndPinged(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		b.p.Start()
		r := b.next()
		if got := r.hears(); !sameJSON(t, []byte(got), []byte(`{"id":1,"call":"hello","within":15000,"args":{"protocol":1,"log":"info","families":["razer"]}}`)) {
			t.Error(got)
		}
		if got := b.p.Now().Phase; got != module.Starting {
			t.Errorf("before the answer: %s", got)
		}
		r.says(welcome)
		for range 3 {
			began := time.Now()
			r.answersPing()
			if took := time.Since(began); took != 5*time.Second {
				t.Errorf("a ping after %v", took)
			}
		}
		if got := b.starting(); got != "[0s]" {
			t.Errorf("started at %s", got)
		}
		r.dies()
	})
}

func TestAHeldKeyBringsAPingEverySecond(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		r.answersPing()
		time.Sleep(2 * time.Second)
		r.says(pressLine("u4", 1, 3, 5, true))
		began := time.Now()
		r.answersPing()
		if took := time.Since(began); took != 0 {
			t.Errorf("the first ping %v after the key", took)
		}
		for range 3 {
			began := time.Now()
			r.answersPing()
			if took := time.Since(began); took != time.Second {
				t.Errorf("a ping after %v", took)
			}
		}
		r.says(pressLine("u4", 1, 4, 5, false))
		synctest.Wait()
		began = time.Now()
		r.answersPing()
		if took := time.Since(began); took < 4*time.Second {
			t.Errorf("a ping %v after the key came up", took)
		}
		b.want("one key", "u4 5 true", "u4 5 false")
		r.dies()
	})
}

func TestOneLatePingLetsGoOfTheKeys(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		r.says(pressLine("u4", 1, 3, 5, true))
		b.want("down", "u4 5 true")
		time.Sleep(time.Second)
		if got := r.hearsCall(); got.name != "ping" {
			t.Errorf("%+v", got)
		}
		time.Sleep(999 * time.Millisecond)
		b.want("just before a second")
		time.Sleep(time.Millisecond)
		b.want("after a second", "release u4")
		if got := b.p.Now().Phase; got != module.Running {
			t.Errorf("one late ping: %s", got)
		}
		r.dies()
	})
}

func (b *bench) starting() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return fmt.Sprint(b.starts)
}

func TestAHelloThatComesTooLateNeverLeadsToATakeover(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.next()
		r.hears()
		time.Sleep(15*time.Second - 1)
		synctest.Wait()
		if len(r.ends()) != 0 {
			t.Error("ended before 15 s")
		}
		time.Sleep(1)
		synctest.Wait()
		if got := b.p.Now(); got != (Now{Phase: module.Stopped, Cause: CauseNoHello}) {
			t.Errorf("%+v", got)
		}
		if len(r.ends()) != 1 || b.p.TakeOver() {
			t.Errorf("ended %d times, takeover %v", len(r.ends()), b.p.TakeOver())
		}
		time.Sleep(time.Second)
		b.nextReady().dies()
	})
}

func TestWhatTheProgramAnswersToHello(t *testing.T) {
	for text, want := range map[string]Cause{
		`{"id":1,"error":{"code":"other_copy","detail":""}}`:                   CauseOtherCopy,
		`{"id":1,"error":{"code":"protocol","detail":""}}`:                     CauseProtocol,
		`{"id":1,"error":{"code":"failed","detail":""}}`:                       CauseBadHello,
		`{"id":1,"result":{"protocol":2,"version":"dev","families":[]}}`:       CauseProtocol,
		`{"id":1,"result":{"protocol":1,"version":"dev","families":[],"a":1}}`: CauseBadHello,
	} {
		onBench(t, func(b *bench) {
			b.p.Start()
			r := b.next()
			r.hears()
			r.says(text)
			synctest.Wait()
			if got := b.p.Now(); got.Cause != want || got.Phase != module.Stopped || got.Off {
				t.Errorf("%s: %+v", text, got)
			}
			if b.p.TakeOver() {
				t.Errorf("%s: an old engine may take over", text)
			}
			time.Sleep(time.Second)
			b.nextReady().dies()
		})
	}
}

func TestACrashLetsGoOfTheKeysAndStartsAgainThreeTimes(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		r.says(pressLine("u4", 1, 3, 5, true))
		synctest.Wait()
		r.dies()
		b.want("a crash", "u4 5 true", "release u4", "free")
		if got := b.p.Now(); got != (Now{Phase: module.Stopped, Cause: CauseEnded}) {
			t.Errorf("%+v", got)
		}
		for _, wait := range []time.Duration{time.Second, 5 * time.Second, 30 * time.Second} {
			time.Sleep(wait)
			b.nextReady().dies()
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if got := b.starting(); got != "[0s 1s 6s 36s]" {
			t.Errorf("started at %s", got)
		}
		if got := b.p.Now(); got != (Now{Phase: module.Stopped, Cause: CauseEnded, Off: true}) {
			t.Errorf("%+v", got)
		}
		if b.p.TakeOver() {
			t.Error("an old engine may take over after a crash")
		}
		b.p.Again()
		b.nextReady().dies()
		time.Sleep(time.Second)
		b.nextReady().dies()
	})
}

func TestCrashesLongAgoDoNotCount(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		for range 6 {
			r := b.nextReady()
			quiet := time.Now().Add(5 * time.Minute)
			for time.Now().Before(quiet) {
				r.answersPing()
			}
			r.dies()
			time.Sleep(5 * time.Second)
		}
		b.nextReady().dies()
	})
}

func TestAgainDoesNotWaitForTheNextTry(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		b.p.Again()
		r.dies()
		synctest.Wait()
		if got := b.starting(); got != "[0s]" {
			t.Errorf("an old wish counts: %s", got)
		}
		b.p.Again()
		b.nextReady().dies()
		if got := b.starting(); got != "[0s 0s]" {
			t.Errorf("started at %s", got)
		}
	})
}

func (r *fakeRun) deaf() {
	go io.Copy(io.Discard, r.in)
}

func TestARouterThatHangsIsEnded(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		began := time.Now()
		r.deaf()
		time.Sleep(15*time.Second - 1)
		synctest.Wait()
		if len(r.ends()) != 0 {
			t.Errorf("ended within %v", time.Since(began))
		}
		time.Sleep(1)
		synctest.Wait()
		if got := b.p.Now(); got != (Now{Phase: module.Stopped, Cause: CauseHung}) || len(r.ends()) != 1 {
			t.Errorf("%+v, ended %d times", got, len(r.ends()))
		}
		b.want("hung", "release u4", "free")
		if b.p.TakeOver() {
			t.Error("an old engine may take over")
		}
		time.Sleep(time.Second)
		b.nextReady().dies()
	})
}

func TestAPCThatSleptDoesNotMakeTheProgramHang(t *testing.T) {
	onBench(t, func(b *bench) {
		clock := newHandClock()
		o := b.o
		o.Clock = clock
		b.again(o)
		b.p.Start()
		r := b.nextReady()
		for range 3 {
			clock.advance(5 * time.Second)
			if got := r.hearsCall(); got.name != "ping" {
				t.Errorf("%+v", got)
			}
			clock.advance(8 * time.Hour)
			synctest.Wait()
			clock.advance(time.Second)
			r.answersPing()
			synctest.Wait()
			if len(r.ends()) != 0 {
				t.Fatal("ended after one late ping")
			}
		}
		r.dies()
	})
}

func TestARouterThatStillSaysSomethingDoesNotHang(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		r.deaf()
		for n := range 10 {
			time.Sleep(10 * time.Second)
			r.says(statusLine("u4", 1, 3+n, StateReady))
		}
		synctest.Wait()
		if len(r.ends()) != 0 {
			t.Error("it was ended")
		}
		r.dies()
	})
}

func TestAStoredWriteDelaysTheEndByItsOwnTime(t *testing.T) {
	for ms, want := range map[int]time.Duration{42_000: 42 * time.Second, 3_000_000: 180 * time.Second, 1000: 15 * time.Second} {
		onBench(t, func(b *bench) {
			b.p.Start()
			r := b.nextUsed()
			got := r.hearsCall()
			r.says(fmt.Sprintf(`{"id":%d,"result":{"units":1,"critical_ms":%d}}`, got.id, ms))
			r.deaf()
			time.Sleep(want - 1)
			synctest.Wait()
			if len(r.ends()) != 0 {
				t.Errorf("%d ms: ended too early", ms)
			}
			time.Sleep(1)
			synctest.Wait()
			if len(r.ends()) != 1 {
				t.Errorf("%d ms: not ended after %v", ms, want)
			}
		})
	}
}

func TestASaveThatNoPingHasToldOfYetDelaysTheEndToo(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		go b.p.ask("save", Use{"u4", 1}, Wanted{Rev: 1}, time.Minute)
		if got := r.hearsCall(); got.name != "save" || got.within != 60_000 {
			t.Errorf("%+v", got)
		}
		r.deaf()
		time.Sleep(time.Minute - 1)
		synctest.Wait()
		if len(r.ends()) != 0 {
			t.Error("ended during the save")
		}
		time.Sleep(1)
		synctest.Wait()
		if len(r.ends()) != 1 {
			t.Error("not ended after the save")
		}
	})
}

func TestTheOrderOfTheEnd(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		r.says(pressLine("u4", 1, 3, 5, true))
		b.want("down", "u4 5 true")
		stopped := make(chan bool, 1)
		go func() { stopped <- b.p.Stop(WhyUpdate, time.Minute) }()
		b.want("before anything else", "release u4")
		if got := b.p.Now().Phase; got != module.Stopping {
			t.Error(got)
		}
		for {
			got := r.hearsCall()
			if got.name == "ping" {
				continue
			}
			if got.name != "release" || got.of != (Use{"u4", 1}) || got.within != 5000 {
				t.Errorf("%+v", got)
			}
			r.says(fmt.Sprintf(`{"id":%d,"result":{}}`, got.id))
			break
		}
		got := r.hearsCall()
		if got.name != "stop" || got.args != (Stop{WhyUpdate}) || got.within != 1000 {
			t.Errorf("%+v", got)
		}
		r.says(fmt.Sprintf(`{"id":%d,"result":{}}`, got.id))
		if _, err := r.lines.next(); err != io.EOF {
			t.Errorf("after stop came %v", err)
		}
		if len(r.ends()) != 0 {
			t.Error("it was ended before its second was over")
		}
		r.dies()
		if !<-stopped {
			t.Error("not stopped")
		}
		if got := b.p.Now(); got != (Now{Phase: module.Stopped}) {
			t.Errorf("%+v", got)
		}
		b.want("at the end", "release u4", "free")
		time.Sleep(time.Hour)
		if got := b.starting(); got != "[0s]" {
			t.Errorf("started at %s", got)
		}
	})
}

func TestAProgramThatDoesNotStopIsStoppedAfterItsTime(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		r.sticks()
		r.deaf()
		asked := time.Now()
		if b.p.Stop(WhyQuit, 6*time.Second-1) || len(r.ends()) != 0 {
			t.Errorf("ended %d times within 6 s", len(r.ends()))
		}
		if b.p.Stop(WhyQuit, 3*time.Second) {
			t.Error("stopped while it still runs")
		}
		if at := r.ends(); len(at) != 2 || at[0].Sub(asked) != 6*time.Second || at[1].Sub(at[0]) != 2*time.Second {
			t.Errorf("asked at %v, ended at %v", asked, at)
		}
		if got := b.p.Now().Phase; got != module.StillStopping {
			t.Errorf("%s after %v", got, time.Since(asked))
		}
		time.Sleep(3 * time.Hour)
		if b.p.Stop(WhyQuit, 0) {
			t.Error("stopped while it still runs")
		}
		r.comesLoose()
		if !b.p.Stop(WhyQuit, time.Second) || b.p.Now().Phase != module.Stopped {
			t.Error("not stopped")
		}
	})
}

func TestNothingStartsWhileTheOldOneIsThere(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		r.sticks()
		r.hangsUp()
		time.Sleep(time.Hour)
		b.p.Again()
		synctest.Wait()
		if got := b.starting(); got != "[0s]" || b.p.Now().Phase != module.StillStopping || b.p.TakeOver() {
			t.Errorf("started at %s, %+v", got, b.p.Now())
		}
		r.comesLoose()
		time.Sleep(time.Second)
		b.nextReady().dies()
	})
}

func TestAStopBeforeHelloIsPassedOn(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.next()
		r.hears()
		stopped := make(chan bool, 1)
		go func() { stopped <- b.p.Stop(WhySessionEnd, time.Minute) }()
		if got := r.hearsCall(); got.args != (Stop{WhySessionEnd}) {
			t.Errorf("%+v", got)
		}
		r.dies()
		if !<-stopped {
			t.Error("not stopped")
		}
		b.p.Start()
		b.nextReady().dies()
	})
}

func TestBeforeSleepTheKeysAreLetGoFirst(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextUsed()
		slept := make(chan error, 1)
		go func() { slept <- b.p.Sleep() }()
		b.want("before the message is read", "release u4")
		got := r.hearsCall()
		if got.name != "sleep" {
			t.Errorf("%+v", got)
		}
		r.says(fmt.Sprintf(`{"id":%d,"result":{}}`, got.id))
		if err := <-slept; err != nil {
			t.Error(err)
		}
		r.dies()
	})
}

func TestAnOldEngineTakesOverOnlyWhenNothingRanAndOnce(t *testing.T) {
	onBench(t, func(b *bench) {
		b.breaks(fs.ErrNotExist)
		if b.p.TakeOver() {
			t.Error("before the first try")
		}
		b.p.Start()
		synctest.Wait()
		if got := b.p.Now(); got != (Now{Phase: module.Stopped, Cause: CauseMissing, Off: true}) {
			t.Errorf("%+v", got)
		}
		time.Sleep(time.Hour)
		if got := b.starting(); got != "[0s]" {
			t.Errorf("tried again by itself: %s", got)
		}
		if !b.p.TakeOver() || !b.p.TakeOver() {
			t.Error("the file is missing, and nothing takes over")
		}
		b.breaks(nil)
		b.p.Again()
		synctest.Wait()
		b.p.Stop(WhyQuit, time.Minute)
		b.p.Start()
		synctest.Wait()
		if got := b.starting(); got != "[0s]" {
			t.Errorf("started beside the old engine: %s", got)
		}
	})
}

func TestAFileThatIsMissingLaterNeverLeadsToATakeover(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		b.breaks(fs.ErrNotExist)
		r.dies()
		time.Sleep(time.Second)
		synctest.Wait()
		if got := b.p.Now(); got.Cause != CauseMissing || !got.Off || b.p.TakeOver() {
			t.Errorf("%+v, takeover %v", got, b.p.TakeOver())
		}
		b.breaks(nil)
		b.p.Again()
		b.nextReady().dies()
	})
}

func TestAnotherErrorAtTheStartIsTriedAgain(t *testing.T) {
	onBench(t, func(b *bench) {
		b.breaks(errors.New("not enough memory"))
		b.p.Start()
		synctest.Wait()
		if got := b.p.Now(); got != (Now{Phase: module.Stopped, Cause: CauseNotStarted}) || b.p.TakeOver() {
			t.Errorf("%+v", got)
		}
		b.breaks(nil)
		time.Sleep(time.Second)
		b.nextReady().dies()
	})
}

func TestWhatTheProgramSaysGoesToTheLogAndNotTooOften(t *testing.T) {
	onBench(t, func(b *bench) {
		b.p.Start()
		r := b.nextReady()
		r.says(`{"event":"log","data":{"level":"warning","text":"one\ntwo"}}`)
		io.WriteString(r.errors, "a panic\n")
		synctest.Wait()
		if !b.log.has(`warning: "one\ntwo"`) || !b.log.has(`"a panic"`) {
			t.Errorf("%q", b.log.text)
		}
		before := len(b.log.text)
		for range 100 {
			r.says(`{"event":"log","data":{"level":"info","text":"again"}}`)
		}
		synctest.Wait()
		if n := len(b.log.text) - before; n > maxLogs {
			t.Errorf("%d lines in a moment", n)
		}
		time.Sleep(time.Second)
		r.says(`{"event":"log","data":{"level":"info","text":"last"}}`)
		synctest.Wait()
		if !b.log.has("lines were left out") || !b.log.has(`"last"`) {
			t.Errorf("%q", b.log.text[before:])
		}
		r.dies()
	})
}
