// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/audio"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/request"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

const testPoll = 50 * time.Millisecond

// userLock stands in for the per-user lock, so the tests neither depend on
// nor disturb a loop that runs on this machine.
var userLock struct {
	mu   sync.Mutex
	held bool
}

func TestMain(m *testing.M) {
	acquireUser = func() (func() error, error) {
		userLock.mu.Lock()
		defer userLock.mu.Unlock()
		if userLock.held {
			return nil, runlock.ErrUserHeld
		}
		userLock.held = true
		var once sync.Once
		return func() error {
			once.Do(func() {
				userLock.mu.Lock()
				userLock.held = false
				userLock.mu.Unlock()
			})
			return nil
		}, nil
	}
	os.Exit(m.Run())
}

func userHeld() bool {
	userLock.mu.Lock()
	defer userLock.mu.Unlock()
	return userLock.held
}

// fake is a Load, Loop and Apply that record what they are asked.
type fake struct {
	mu       sync.Mutex
	loadErr  error
	loaded   []*layout.Config
	starts   []*layout.Config
	ctxs     []context.Context
	loopErr  error         // returned at once by the next loop started
	status   *run.Status   // reported by every loop started
	reports  []run.Status  // reported after status by every loop started
	endErr   error         // returned by the next loop started once it has reported
	onStop   func()        // called by a loop that was stopped, before it returns
	resumes  []*run.Resume // the resume of every loop started
	onApply  func()        // called by apply, on the Apply's goroutine
	applyErr error         // returned by Apply
	applyFor time.Duration // how long Apply takes
	applies  int
	fulls    []bool        // the full of every Apply
	applied  chan struct{} // closed when Apply has started
	finished time.Time     // when Apply returned
	loadedAt []time.Time   // when each configuration was loaded

	defaultsErr     error         // returned by Defaults
	noWrite         bool          // Defaults says that no table write began
	defaultsFor     time.Duration // how long Defaults takes
	summaryOf       string        // returned by Defaults instead of its usual summary
	jobs            []DefaultsJob // the job of every Defaults
	doubts          []bool        // the doubt of every Defaults
	defaultsStarted chan struct{} // closed when Defaults has started
	defaultsEnd     time.Time     // when Defaults returned

	positions    int   // what the ledger of the folder holds, for Positions
	positionsErr error // returned by Positions

	logs []string // every line logged

	states   []State
	inState  atomic.Int32
	overlaps atomic.Int32
}

func newFake() *fake {
	// A ledger with positions: Commander wrote to the keyboard before, as in
	// a folder that is in use.
	return &fake{applied: make(chan struct{}), defaultsStarted: make(chan struct{}), positions: 1}
}

// positionsOf is the fake Positions.
func (f *fake) positionsOf(string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.positions, f.positionsErr
}

func (f *fake) load(dir string) (*layout.Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	cfg := &layout.Config{Dir: dir}
	f.loaded = append(f.loaded, cfg)
	f.loadedAt = append(f.loadedAt, time.Now())
	return cfg, nil
}

func (f *fake) loop(ctx context.Context, cfg *layout.Config, resume *run.Resume, status func(run.Status)) error {
	f.mu.Lock()
	f.starts = append(f.starts, cfg)
	f.ctxs = append(f.ctxs, ctx)
	f.resumes = append(f.resumes, resume)
	err, endErr := f.loopErr, f.endErr
	f.loopErr, f.endErr = nil, nil
	st, reports := f.status, f.reports
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if st != nil {
		status(*st)
	}
	for _, r := range reports {
		status(r)
	}
	if endErr != nil {
		return endErr
	}
	<-ctx.Done()
	f.mu.Lock()
	onStop := f.onStop
	f.mu.Unlock()
	if onStop != nil {
		onStop()
	}
	return nil
}

// logf is the fake Options.Logf: it keeps every line.
func (f *fake) logf(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.logs = append(f.logs, fmt.Sprintf(format, args...))
}

// logged reports how many lines logged so far hold part.
func (f *fake) logged(part string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, l := range f.logs {
		if strings.Contains(l, part) {
			n++
		}
	}
	return n
}

// resume returns the resume of the i-th loop started.
func (f *fake) resume(i int) *run.Resume {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.resumes[i]
}

func (f *fake) apply(ctx context.Context, cfg *layout.Config, full bool) (string, error) {
	f.mu.Lock()
	f.applies++
	f.fulls = append(f.fulls, full)
	if f.applies == 1 {
		close(f.applied)
	}
	d, err, on := f.applyFor, f.applyErr, f.onApply
	f.mu.Unlock()
	if on != nil {
		on()
	}
	time.Sleep(d)
	f.mu.Lock()
	f.finished = time.Now()
	f.mu.Unlock()
	return "2 pictures sent, 3 unchanged.", err
}

// defaults is the fake Options.Defaults. Like the real one it gives no
// summary with an error.
func (f *fake) defaults(ctx context.Context, job DefaultsJob, doubt bool) (string, bool, error) {
	f.mu.Lock()
	f.jobs = append(f.jobs, job)
	f.doubts = append(f.doubts, doubt)
	if len(f.jobs) == 1 {
		close(f.defaultsStarted)
	}
	d, err, sum := f.defaultsFor, f.defaultsErr, f.summaryOf
	// Only restoring the defaults writes tables; a factory reset sends the
	// reset.
	began := (job == WriteBack || job == Reset) && !f.noWrite
	f.mu.Unlock()
	time.Sleep(d)
	f.mu.Lock()
	f.defaultsEnd = time.Now()
	f.mu.Unlock()
	if err != nil {
		return "", began, err
	}
	if sum == "" {
		sum = "The KB7 has been restored to its default settings."
	}
	return sum, began, nil
}

// asked returns the jobs, the doubts and the fulls asked so far.
func (f *fake) asked() (jobs []DefaultsJob, doubts, fulls []bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]DefaultsJob(nil), f.jobs...), append([]bool(nil), f.doubts...), append([]bool(nil), f.fulls...)
}

// sawApplying reports whether an Applying state was reported.
func (f *fake) sawApplying() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, st := range f.states {
		if st.Phase == Applying {
			return true
		}
	}
	return false
}

func (f *fake) onState(st State) {
	if f.inState.Add(1) > 1 {
		f.overlaps.Add(1)
	}
	f.mu.Lock()
	f.states = append(f.states, st)
	f.mu.Unlock()
	f.inState.Add(-1)
}

func (f *fake) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *fake) nStarts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.starts)
}

func (f *fake) loopCtx(i int) context.Context {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ctxs[i]
}

func (f *fake) last() State {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.states) == 0 {
		return State{}
	}
	return f.states[len(f.states)-1]
}

func (f *fake) options() Options {
	return Options{
		Logf:     f.logf,
		OnState:  f.onState,
		Load:     f.load,
		Loop:     f.loop,
		Apply:    f.apply,
		Defaults: f.defaults,
		// Never the real ledger: a new folder has none, which reads as a
		// keyboard never written to.
		Positions: f.positionsOf,
		Poll:      testPoll,
	}
}

// eventually waits up to 2 s for cond.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// serve starts Serve on its own goroutine and returns its result channel.
func serve(t *testing.T, s *Supervisor) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	ended := make(chan struct{})
	go func() {
		done <- s.Serve(context.Background())
		close(ended)
	}()
	t.Cleanup(func() {
		s.Stop()
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Error("Serve did not return after Stop")
		}
	})
	return done
}

func waitServe(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve = %v, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return")
	}
}

func newSupervisor(t *testing.T, f *fake) (*Supervisor, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := New(dir, f.options())
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func TestStartsAndStopsCleanly(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 2}
	s, dir := newSupervisor(t, f)
	done := serve(t, s)
	eventually(t, "the loop's status", func() bool {
		st := f.last()
		return st.Phase == Running && st.Run.Profile == 2
	})
	s.Stop()
	waitServe(t, done)
	if n := f.nStarts(); n != 1 {
		t.Fatalf("%d starts, want 1", n)
	}
	if f.loopCtx(0).Err() == nil {
		t.Fatal("the loop's context was not canceled")
	}
	if st := f.last(); st.Phase != Stopped || st.Err != "" {
		t.Fatalf("last state %+v, want Stopped without error", st)
	}
	if held, err := runlock.Held(dir); err != nil || held {
		t.Fatalf("folder lock held after Serve: %v, %v", held, err)
	}
	if userHeld() {
		t.Fatal("user lock held after Serve")
	}
	if n := f.overlaps.Load(); n != 0 {
		t.Fatalf("OnState was called concurrently %d times", n)
	}
}

func TestServeEndsWithItsContext(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	cancel()
	waitServe(t, done)
	if st := f.last(); st.Phase != Stopped {
		t.Fatalf("last state %+v, want Stopped", st)
	}
}

func TestBrokenConfigAtStartFails(t *testing.T) {
	f := newFake()
	f.loadErr = errors.New("a.toml: profile is required")
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "Failed", func() bool { return f.last().Phase == Failed })
	if st := f.last(); !strings.Contains(st.Err, "a.toml: profile is required") {
		t.Fatalf("Err = %q, want the load error", st.Err)
	}
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d starts with a broken configuration", n)
	}
	f.set(func() { f.loadErr = nil })
	s.Reload()
	eventually(t, "Running", func() bool { return f.last().Phase == Running && f.nStarts() == 1 })
	if st := f.last(); st.Err != "" {
		t.Fatalf("Err = %q after a good reload", st.Err)
	}
}

func TestLoopErrorFails(t *testing.T) {
	f := newFake()
	f.loopErr = errors.New("run: profile 1 position 3: a hold button needs exactly one key chord")
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "Failed", func() bool { return f.last().Phase == Failed })
	if st := f.last(); !strings.Contains(st.Err, "hold button") {
		t.Fatalf("Err = %q, want the loop's error", st.Err)
	}
	s.Reload()
	eventually(t, "Running", func() bool { return f.last().Phase == Running && f.nStarts() == 2 })
}

func TestReloadKeepsOldOnError(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	f.set(func() { f.loadErr = errors.New("b.toml: duplicate button") })
	s.Reload()
	eventually(t, "the reload error", func() bool { return f.last().Err != "" })
	st := f.last()
	if st.Phase != Running || !strings.Contains(st.Err, "b.toml: duplicate button") {
		t.Fatalf("state %+v, want Running with the load error", st)
	}
	time.Sleep(2 * testPoll)
	if n := f.nStarts(); n != 1 {
		t.Fatalf("%d starts, want the old loop kept", n)
	}
	if f.loopCtx(0).Err() != nil {
		t.Fatal("the old loop was stopped")
	}
}

func TestReloadRestartsWithNewConfig(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Reload()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.loaded) != 2 || f.starts[1] != f.loaded[1] || f.starts[0] == f.starts[1] {
		t.Fatalf("second start with %p, want the newly loaded %p", f.starts[1], f.loaded[len(f.loaded)-1])
	}
	if f.ctxs[0].Err() == nil {
		t.Fatal("the first loop was not stopped")
	}
}

func TestApplyRestartsLoopEvenOnRefusal(t *testing.T) {
	f := newFake()
	f.applyErr = errors.New("SwarmII.exe is running; close it first")
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if st := f.last(); !strings.Contains(st.Err, "SwarmII.exe is running") {
		t.Fatalf("Err = %q, want the refusal", st.Err)
	}
	if f.loopCtx(0).Err() == nil {
		t.Fatal("the loop was not stopped for Apply")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	sawApplying := false
	for _, st := range f.states {
		if st.Phase == Applying {
			sawApplying = true
		}
	}
	if !sawApplying {
		t.Fatal("no Applying state reported")
	}
}

func TestApplyReportsItsSummary(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	eventually(t, "the summary", func() bool { return f.last().Note != "" })
	if st := f.last(); st.Phase != Running || st.Err != "" || st.Note != "2 pictures sent, 3 unchanged." {
		t.Fatalf("state %+v, want Running with the summary", st)
	}
}

func TestRequestsWaitForApply(t *testing.T) {
	f := newFake()
	f.applyFor = 300 * time.Millisecond
	s, _ := newSupervisor(t, f)
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	<-f.applied
	s.Stop()
	waitServe(t, done)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.finished.IsZero() {
		t.Fatal("Serve returned before Apply finished")
	}
	if st := f.states[len(f.states)-1]; st.Phase != Stopped {
		t.Fatalf("last state %+v, want Stopped", st)
	}
}

func TestStopRequestFileDuringApply(t *testing.T) {
	f := newFake()
	f.applyFor = 300 * time.Millisecond
	s, dir := newSupervisor(t, f)
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	<-f.applied
	if err := request.Write(dir, request.Stop); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the request taken", func() bool {
		_, err := os.Stat(filepath.Join(dir, request.FileName))
		return os.IsNotExist(err)
	})
	waitServe(t, done)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.finished.IsZero() {
		t.Fatal("Serve returned before Apply finished")
	}
	if len(f.starts) != 1 {
		t.Fatalf("%d starts, want no restart after the Apply", len(f.starts))
	}
	st := f.states[len(f.states)-1]
	if st.Phase != Stopped || st.Note != "2 pictures sent, 3 unchanged." {
		t.Fatalf("last state %+v, want Stopped with the Apply's summary", st)
	}
}

func TestReloadAfterApplyStillRestarts(t *testing.T) {
	f := newFake()
	f.applyFor = 100 * time.Millisecond
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	<-f.applied
	s.Reload()
	eventually(t, "a third start", func() bool { return f.nStarts() == 3 })
}

func TestCloseWithoutServe(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if held, err := runlock.Held(dir); err != nil || held {
		t.Fatalf("folder lock held after Close: %v, %v", held, err)
	}
	if userHeld() {
		t.Fatal("user lock held after Close")
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close = %v", err)
	}
	if err := s.Serve(context.Background()); err == nil {
		t.Fatal("Serve after Close succeeded")
	}
}

func TestCloseAfterServeDoesNothing(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if !userHeld() {
		t.Fatal("Close released the locks while Serve runs")
	}
	s.Stop()
	waitServe(t, done)
	if userHeld() {
		t.Fatal("user lock held after Serve")
	}
}

func TestPanicInServeReleasesTheLocks(t *testing.T) {
	f := newFake()
	o := f.options()
	var panicked atomic.Bool
	o.OnState = func(st State) {
		if st.Phase == Running && panicked.CompareAndSwap(false, true) {
			panic("boom")
		}
	}
	dir := t.TempDir()
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	f.set(func() { f.status = nil })
	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Fatalf("recovered %v, want the panic", r)
			}
		}()
		s.Serve(context.Background())
	}()
	if held, err := runlock.Held(dir); err != nil || held {
		t.Fatalf("folder lock held after a panic: %v, %v", held, err)
	}
	if userHeld() {
		t.Fatal("user lock held after a panic")
	}
}

func TestStaleRequestIsCleared(t *testing.T) {
	f := newFake()
	dir := t.TempDir()
	if err := request.Write(dir, request.Stop); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, f.options())
	if err != nil {
		t.Fatal(err)
	}
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	select {
	case err := <-done:
		t.Fatalf("Serve returned %v: the stale request stopped it", err)
	case <-time.After(3 * testPoll):
	}
	if f.loopCtx(0).Err() != nil {
		t.Fatal("the loop was stopped by the stale request")
	}
}

func TestStopRequestFile(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	if err := request.Write(dir, request.Stop); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve = %v", err)
		}
	case <-time.After(2*testPoll + 250*time.Millisecond):
		t.Fatal("Serve did not stop within two polls")
	}
	if _, err := os.Stat(dir + "/" + request.FileName); !os.IsNotExist(err) {
		t.Fatalf("the request file is still there: %v", err)
	}
}

func TestReloadRequestFile(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	if err := request.Write(dir, request.Reload); err != nil {
		t.Fatal(err)
	}
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
}

func TestSecondSupervisorRefused(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	if _, err := New(t.TempDir(), newFake().options()); !errors.Is(err, runlock.ErrUserHeld) {
		t.Fatalf("second New on another folder = %v, want ErrUserHeld", err)
	}
	if _, err := New(dir, newFake().options()); !errors.Is(err, runlock.ErrHeld) {
		t.Fatalf("second New on the same folder = %v, want ErrHeld", err)
	}
}

func TestNewRefusesAMissingFolder(t *testing.T) {
	if _, err := New(t.TempDir()+"/nope", newFake().options()); err == nil {
		t.Fatal("New on a missing folder succeeded")
	}
	if userHeld() {
		t.Fatal("user lock kept after a failed New")
	}
}

func TestSummary(t *testing.T) {
	o := ledger.Owner{}
	for _, c := range []struct {
		rep  apply.Report
		want string
	}{
		{apply.Report{}, "0 pictures sent, 0 unchanged."},
		{apply.Report{Uploaded: []ledger.Owner{o}, Skipped: []ledger.Owner{o, o}}, "1 picture sent, 2 unchanged."},
		{apply.Report{Restored: []ledger.Owner{o}, Notes: []string{"a", "b"}}, "0 pictures sent, 0 unchanged, 1 position restored, 2 notes in the log."},
	} {
		if got := summary(c.rep); got != c.want {
			t.Errorf("summary = %q, want %q", got, c.want)
		}
	}
}

// wantResume checks the resume of the i-th loop started.
func wantResume(t *testing.T, f *fake, i int, want *run.Resume) {
	t.Helper()
	got := f.resume(i)
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Fatalf("loop %d resumed %+v, want %+v", i, got, want)
	}
}

func TestReloadResumesTheActiveProfile(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4, Name: "DEFAULT 03"}
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
	s.Reload()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	wantResume(t, f, 0, nil)
	wantResume(t, f, 1, &run.Resume{Profile: 4, Active: true})
}

// A loop that lost the keyboard tells nothing about the profile.
func TestReloadAfterADisconnectDoesNotResume(t *testing.T) {
	for _, waiting := range []string{"keyboard", "Swarm II", run.WaitReplug} {
		t.Run(waiting, func(t *testing.T) {
			f := newFake()
			f.status = &run.Status{Profile: 4}
			f.reports = []run.Status{{Profile: -1, Waiting: waiting}}
			s, _ := newSupervisor(t, f)
			serve(t, s)
			eventually(t, "the loop's status", func() bool { return f.last().Run.Waiting == waiting })
			s.Reload()
			eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
			wantResume(t, f, 1, nil)
		})
	}
}

func TestReloadBeforeAnyStatusDoesNotResume(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Reload()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	wantResume(t, f, 1, nil)
}

// Apply switches profiles: the profile is kept, but no longer known to be
// active.
func TestApplyResumesWithoutKnowingTheActiveProfile(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4}
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
	s.Apply()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	wantResume(t, f, 1, &run.Resume{Profile: 4})
}

// The resume is that of the loop just stopped, not of an older one.
func TestResumeFollowsTheLastLoop(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4}
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
	f.set(func() { f.status = nil })
	s.Reload()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	s.Reload()
	eventually(t, "a third start", func() bool { return f.nStarts() == 3 })
	wantResume(t, f, 2, nil)
}

// A loop that ended by itself leaves nothing to resume.
func TestNoResumeAfterTheLoopFailed(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4}
	f.endErr = errors.New("boom")
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "Failed", func() bool { return f.last().Phase == Failed })
	s.Reload()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	wantResume(t, f, 1, nil)
}

// A profile the keyboard did not confirm is chosen again, but not assumed.
func TestReloadAfterAnUnconfirmedSwitch(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4, Unconfirmed: true}
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
	s.Reload()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	wantResume(t, f, 1, &run.Resume{Profile: 4})
}

// fakeAudio is a run.Audio that counts its Close.
type fakeAudio struct {
	run.Audio
	closed atomic.Int32
}

func (a *fakeAudio) Close() error { a.closed.Add(1); return nil }

// realLoopSupervisor makes a supervisor with the real loop (nil Loop), which
// is where the audio source is made; it skips when no injector can be made.
func realLoopSupervisor(t *testing.T, logf func(string, ...any)) *Supervisor {
	t.Helper()
	s, err := New(t.TempDir(), Options{Logf: logf, Poll: testPoll})
	if err != nil {
		t.Skipf("no keystroke injector here: %v", err)
	}
	return s
}

func TestAudioIsMadeOnceAndClosedWithTheSupervisor(t *testing.T) {
	a := &fakeAudio{}
	made := 0
	old := openAudio
	openAudio = func(func(string, ...any)) (run.Audio, io.Closer, error) {
		made++
		return a, a, nil
	}
	t.Cleanup(func() { openAudio = old })
	s := realLoopSupervisor(t, nil)
	if made != 1 || s.audio != run.Audio(a) {
		t.Fatalf("made %d times, audio = %v", made, s.audio)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if a.closed.Load() != 1 {
		t.Fatalf("audio closed %d times, want 1", a.closed.Load())
	}
	s.Close()
	if a.closed.Load() != 1 {
		t.Fatalf("audio closed %d times after a second Close", a.closed.Load())
	}
}

func TestAudioFailureLogsOnceAndLeavesNoMixer(t *testing.T) {
	old := openAudio
	openAudio = func(func(string, ...any)) (run.Audio, io.Closer, error) {
		return nil, nil, errors.New("no output device")
	}
	t.Cleanup(func() { openAudio = old })
	var mu sync.Mutex
	var lines []string
	s := realLoopSupervisor(t, func(f string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(f, a...))
	})
	defer s.Close()
	if s.audio != nil {
		t.Fatalf("audio = %v, want a nil interface", s.audio)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(lines) != 1 || !strings.Contains(lines[0], "no output device") {
		t.Fatalf("log = %q, want one line naming the error", lines)
	}
}

// Off Windows the mixer is simply not there: nothing is logged.
func TestAudioUnsupportedIsNotLogged(t *testing.T) {
	old := openAudio
	openAudio = func(func(string, ...any)) (run.Audio, io.Closer, error) {
		return nil, nil, fmt.Errorf("audio: %w", audio.ErrUnsupported)
	}
	t.Cleanup(func() { openAudio = old })
	var mu sync.Mutex
	var lines []string
	s := realLoopSupervisor(t, func(f string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(f, a...))
	})
	defer s.Close()
	if s.audio != nil {
		t.Fatalf("audio = %v, want a nil interface", s.audio)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(lines) != 0 {
		t.Fatalf("log = %q, want nothing", lines)
	}
}

func TestAudioAccessor(t *testing.T) {
	a := &fakeAudio{}
	old := openAudio
	openAudio = func(func(string, ...any)) (run.Audio, io.Closer, error) { return a, a, nil }
	t.Cleanup(func() { openAudio = old })
	s := realLoopSupervisor(t, nil)
	if s.Audio() != run.Audio(a) {
		t.Fatalf("Audio() = %v, want the fake", s.Audio())
	}
	s.Close()

	openAudio = func(func(string, ...any)) (run.Audio, io.Closer, error) {
		return nil, nil, errors.New("no output device")
	}
	s = realLoopSupervisor(t, nil)
	defer s.Close()
	if s.Audio() != nil {
		t.Fatalf("Audio() = %v, want nil", s.Audio())
	}
}

// The Apply is told the profile the keyboard was on, and the loop that
// follows is told where the Apply left it.
func TestApplyPassesTheProfileOn(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4}
	s, _ := newSupervisor(t, f)
	from := make(chan int, 1)
	f.onApply = func() {
		from <- s.applyFrom
		s.applyOn = 2
	}
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
	s.Apply()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	if got := <-from; got != 4 {
		t.Errorf("the Apply started from profile %d, want 4", got)
	}
	wantResume(t, f, 1, &run.Resume{Profile: 4, Known: true, On: 2})
}

// restingSupervisor makes a supervisor for a folder that is at rest.
func restingSupervisor(t *testing.T, f *fake) (*Supervisor, string) {
	t.Helper()
	dir := t.TempDir()
	if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, f.options())
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func (f *fake) nLoaded() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.loaded)
}

func (f *fake) nApplies() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.applies
}

// resting reports whether the last state is Resting with Rest set.
func (f *fake) resting() bool {
	st := f.last()
	return st.Phase == Resting && st.Rest
}

func TestRestStartsNoLoop(t *testing.T) {
	f := newFake()
	s, _ := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	time.Sleep(3 * testPoll)
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d loops started at rest", n)
	}
	if st := f.last(); st.Phase != Resting || !st.Rest || st.Err != "" || st.Run != noStatus {
		t.Fatalf("last state %+v, want Resting with Rest and nothing else", st)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, st := range f.states {
		if !st.Rest {
			t.Errorf("state %+v reported without Rest", st)
		}
		if st.Phase == Running {
			t.Errorf("state %+v: Running at rest", st)
		}
	}
}

func TestReloadAtRest(t *testing.T) {
	f := newFake()
	s, _ := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	before := f.nLoaded()
	s.Reload()
	eventually(t, "the configuration loaded again", func() bool { return f.nLoaded() == before+1 })
	f.set(func() { f.loadErr = errors.New("b.toml: duplicate button") })
	s.Reload()
	eventually(t, "the load error", func() bool { return f.last().Err != "" })
	if st := f.last(); st.Phase != Resting || !st.Rest || !strings.Contains(st.Err, "b.toml: duplicate button") {
		t.Fatalf("state %+v, want Resting with the load error", st)
	}
	f.set(func() { f.loadErr = nil })
	s.Reload()
	eventually(t, "the error cleared", func() bool { return f.last().Err == "" })
	if !f.resting() {
		t.Fatalf("state %+v, want Resting", f.last())
	}
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d loops started by a reload at rest", n)
	}
}

func TestApplyAtRestTouchesNothing(t *testing.T) {
	f := newFake()
	s, dir := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	before := f.nLoaded()
	s.Apply()
	eventually(t, "the note", func() bool { return f.last().Note != "" })
	if st := f.last(); st.Phase != Resting || !st.Rest || st.Note != RestNote || st.Err != "" {
		t.Fatalf("state %+v, want Resting with the note of an Apply at rest", st)
	}
	time.Sleep(2 * testPoll)
	if n := f.nApplies(); n != 0 {
		t.Fatalf("the Apply hook was called %d times at rest", n)
	}
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d loops started by an Apply at rest", n)
	}
	if n := f.nLoaded(); n != before+1 {
		t.Fatalf("the configuration was loaded %d times for the Apply, want 1", n-before)
	}
	if rest, err := defaults.AtRest(dir); err != nil || !rest {
		t.Fatalf("AtRest = %v, %v after an Apply at rest", rest, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, st := range f.states {
		if st.Phase == Applying {
			t.Fatal("an Applying state was reported at rest")
		}
	}
}

// A configuration that does not load is said so, also at rest.
func TestApplyAtRestWithABrokenConfiguration(t *testing.T) {
	f := newFake()
	s, _ := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	f.set(func() { f.loadErr = errors.New("b.toml: duplicate button") })
	s.Apply()
	eventually(t, "the load error", func() bool { return f.last().Err != "" })
	if st := f.last(); st.Phase != Resting || !st.Rest || st.Note != "" || !strings.Contains(st.Err, "b.toml: duplicate button") {
		t.Fatalf("state %+v, want Resting with the load error and no note", st)
	}
}

func TestStopAtRest(t *testing.T) {
	f := newFake()
	s, dir := restingSupervisor(t, f)
	done := serve(t, s)
	eventually(t, "Resting", f.resting)
	s.Stop()
	waitServe(t, done)
	if st := f.last(); st.Phase != Stopped || !st.Rest {
		t.Fatalf("last state %+v, want Stopped, still at rest", st)
	}
	if held, err := runlock.Held(dir); err != nil || held {
		t.Fatalf("folder lock held after Serve: %v, %v", held, err)
	}
	if rest, err := defaults.AtRest(dir); err != nil || !rest {
		t.Fatalf("AtRest = %v, %v after a stop", rest, err)
	}
}

func TestServeAtRestEndsWithItsContext(t *testing.T) {
	f := newFake()
	s, _ := restingSupervisor(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	eventually(t, "Resting", f.resting)
	cancel()
	waitServe(t, done)
	if st := f.last(); st.Phase != Stopped {
		t.Fatalf("last state %+v, want Stopped", st)
	}
}

func TestStopRequestFileAtRest(t *testing.T) {
	f := newFake()
	s, dir := restingSupervisor(t, f)
	done := serve(t, s)
	eventually(t, "Resting", f.resting)
	if err := request.Write(dir, request.Stop); err != nil {
		t.Fatal(err)
	}
	waitServe(t, done)
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d loops started at rest", n)
	}
}

func TestNotAtRestIsAsBefore(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.states) < 2 || f.states[0].Phase != Starting || f.states[1].Phase != Running {
		t.Fatalf("states %+v, want Starting and then Running", f.states)
	}
	for _, st := range f.states {
		if st.Rest || st.Changed {
			t.Errorf("state %+v: Rest or Changed without a rest marker", st)
		}
	}
}

func TestStateAccessor(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 2, Name: "SC"}
	s, _ := newSupervisor(t, f)
	if st := s.State(); st.Phase != Starting || st.Run != noStatus {
		t.Fatalf("State() before Serve = %+v, want Starting", st)
	}
	done := serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 2 })
	if got, want := s.State(), f.last(); got != want {
		t.Fatalf("State() = %+v, want the last one reported %+v", got, want)
	}
	s.Apply()
	eventually(t, "the second loop's status", func() bool { return f.nStarts() == 2 && f.last().Run.Profile == 2 })
	if got, want := s.State(), f.last(); got != want {
		t.Fatalf("State() = %+v, want the last one reported %+v", got, want)
	}
	s.Stop()
	waitServe(t, done)
	if got, want := s.State(), f.last(); got != want || got.Phase != Stopped {
		t.Fatalf("State() = %+v, want the last one reported %+v", got, want)
	}
}

func TestPhaseStrings(t *testing.T) {
	if got := Resting.String(); got != "resting" {
		t.Errorf("Resting = %q", got)
	}
	if got := Stopped.String(); got != "stopped" {
		t.Errorf("Stopped = %q", got)
	}
}

// atRest reports whether dir is at rest.
func atRest(t *testing.T, dir string) bool {
	t.Helper()
	rest, err := defaults.AtRest(dir)
	if err != nil {
		t.Fatal(err)
	}
	return rest
}

func TestRestoreDefaultsRests(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4}
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
	s.RestoreDefaults()
	eventually(t, "Resting", f.resting)
	if f.loopCtx(0).Err() == nil {
		t.Fatal("the loop was not stopped for the defaults")
	}
	if !f.sawApplying() {
		t.Fatal("no Applying state reported")
	}
	if jobs, doubts, _ := f.asked(); len(jobs) != 1 || jobs[0] != WriteBack || doubts[0] {
		t.Fatalf("jobs %v with doubts %v, want one WriteBack without doubt", jobs, doubts)
	}
	if !atRest(t, dir) {
		t.Fatal("not at rest after restoring the defaults")
	}
	if st := f.last(); st.Note != "The KB7 has been restored to its default settings." || st.Err != "" || st.Changed || st.Run != noStatus {
		t.Fatalf("last state %+v, want Resting with the summary", st)
	}
	time.Sleep(2 * testPoll)
	if n := f.nStarts(); n != 1 {
		t.Fatalf("%d starts, want no loop after going to rest", n)
	}
	if n := f.nApplies(); n != 0 {
		t.Fatalf("the Apply hook was called %d times", n)
	}
	// The rest is kept by a reload, and no profile is kept for a later loop:
	// the defaults were written through every profile.
	s.Reload()
	time.Sleep(2 * testPoll)
	if n := f.nStarts(); n != 1 || !f.resting() {
		t.Fatalf("%d starts and state %+v after a reload at rest", n, f.last())
	}
	s.PutProfilesBack()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	wantResume(t, f, 1, nil)
}

func TestRestoreDefaultsFailureKeepsCommanderOn(t *testing.T) {
	f := newFake()
	f.defaultsErr = errors.New("profile 2: no redraw")
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.RestoreDefaults()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if atRest(t, dir) {
		t.Fatal("at rest after restoring the defaults failed")
	}
	st := f.last()
	if st.Err != "Could not restore the default settings. Profile 2: no redraw." || !st.Changed || st.Rest {
		t.Fatalf("last state %+v, want Running with the failure and Changed", st)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.starts[1] != f.starts[0] {
		t.Fatal("the loop was started again with another configuration")
	}
}

func TestRestoreDefaultsAtRestRunsAgain(t *testing.T) {
	f := newFake()
	s, dir := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	s.RestoreDefaults()
	eventually(t, "the summary", func() bool { return f.last().Note != "" })
	if jobs, _, _ := f.asked(); len(jobs) != 1 || jobs[0] != WriteBack {
		t.Fatalf("jobs %v, want one WriteBack", jobs)
	}
	if !f.resting() || !atRest(t, dir) || f.nStarts() != 0 {
		t.Fatalf("state %+v with %d starts, want Resting without a loop", f.last(), f.nStarts())
	}
	// A failure at rest leaves the rest as it was.
	f.set(func() { f.defaultsErr = errors.New("profile 2: no redraw") })
	s.RestoreDefaults()
	eventually(t, "the failure", func() bool { return f.last().Err != "" })
	if st := f.last(); st.Phase != Resting || !st.Rest || st.Err != "Could not restore the default settings. Profile 2: no redraw." {
		t.Fatalf("state %+v, want Resting with the failure", st)
	}
	if !atRest(t, dir) || f.nStarts() != 0 {
		t.Fatalf("the rest ended by a failure: %d starts", f.nStarts())
	}
}

func TestPutProfilesBackEndsTheRestWithAFullApply(t *testing.T) {
	f := newFake()
	s, dir := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	s.PutProfilesBack()
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if _, _, fulls := f.asked(); len(fulls) != 1 || !fulls[0] {
		t.Fatalf("fulls %v, want one full apply", fulls)
	}
	if atRest(t, dir) {
		t.Fatal("still at rest after putting the profiles back")
	}
	if st := f.last(); st.Rest || st.Changed || st.Err != "" || st.Note != "2 pictures sent, 3 unchanged." {
		t.Fatalf("last state %+v, want Running with the summary", st)
	}
	if !f.sawApplying() {
		t.Fatal("no Applying state reported")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, st := range f.states {
		if st.Phase == Applying && st.Rest {
			t.Fatalf("state %+v: applying while at rest", st)
		}
	}
}

func TestPutProfilesBackFailureRaisesTheNotice(t *testing.T) {
	f := newFake()
	f.applyErr = errors.New("SwarmII.exe is running; close it first")
	s, dir := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	s.PutProfilesBack()
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if atRest(t, dir) {
		t.Fatal("still at rest after putting the profiles back")
	}
	if st := f.last(); !st.Changed || st.Rest || st.Err != "Could not save to the KB7. SwarmII.exe is running; close it first." {
		t.Fatalf("last state %+v, want Running with the failure and Changed", st)
	}
}

func TestPutProfilesBackWithABrokenConfigurationStaysAtRest(t *testing.T) {
	f := newFake()
	s, dir := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	f.set(func() { f.loadErr = errors.New("b.toml: duplicate button") })
	s.PutProfilesBack()
	eventually(t, "the load error", func() bool { return f.last().Err != "" })
	if st := f.last(); st.Phase != Resting || !st.Rest || st.Changed || !strings.Contains(st.Err, "b.toml: duplicate button") {
		t.Fatalf("state %+v, want Resting with the load error", st)
	}
	time.Sleep(2 * testPoll)
	if !atRest(t, dir) {
		t.Fatal("the rest ended with a configuration that does not load")
	}
	if f.nApplies() != 0 || f.nStarts() != 0 {
		t.Fatalf("%d applies and %d starts, want none", f.nApplies(), f.nStarts())
	}
}

// PutProfilesBack while Commander is on answers the notice of a changed keyboard.
// Without that notice there is nothing to put back: it does nothing.
func TestPutProfilesBackWhileRunningWithoutTheNoticeDoesNothing(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	n := f.nStates()
	s.PutProfilesBack()
	eventually(t, "the log line", func() bool {
		return f.logged("restore Commander settings: no longer asked for, the KB7 has your Commander settings") == 1
	})
	time.Sleep(2 * testPoll)
	if f.nApplies() != 0 || f.nStarts() != 1 {
		t.Fatalf("%d applies and %d starts, want none and one", f.nApplies(), f.nStarts())
	}
	if f.loopCtx(0).Err() != nil {
		t.Fatal("the loop was stopped for a request that was dropped")
	}
	if got := f.nStates(); got != n {
		t.Fatalf("%d states reported for a request that was dropped", got-n)
	}
	if atRest(t, dir) {
		t.Fatal("at rest after a request that was dropped")
	}
}

func TestPutProfilesBackWhileRunningWithTheNoticeIsAFullApply(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	s.PutProfilesBack()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	if _, _, fulls := f.asked(); len(fulls) != 1 || !fulls[0] {
		t.Fatalf("fulls %v, want one full apply", fulls)
	}
	if f.loopCtx(0).Err() == nil {
		t.Fatal("the loop was not stopped for the apply")
	}
	if atRest(t, dir) {
		t.Fatal("at rest after a full apply")
	}
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if st := f.last(); st.Changed || st.ChangedBy != "" || st.Err != "" {
		t.Fatalf("last state %+v, want Running with the notice ended", st)
	}
}

// Asked twice for one notice, the layout is put back once: the second
// request finds the notice gone.
func TestPutProfilesBackAskedTwiceAppliesOnce(t *testing.T) {
	f := newFake()
	f.applyFor = 100 * time.Millisecond
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	s.PutProfilesBack()
	s.PutProfilesBack()
	eventually(t, "the second request dropped", func() bool { return f.logged("restore Commander settings: no longer asked for") == 1 })
	time.Sleep(2 * testPoll)
	if f.nApplies() != 1 || f.nStarts() != 2 {
		t.Fatalf("%d applies and %d starts, want one apply and two starts", f.nApplies(), f.nStarts())
	}
}

// At rest PutProfilesBack is always carried out, also asked twice: the second finds
// Commander on without a notice and is dropped.
func TestPutProfilesBackAskedTwiceAtRest(t *testing.T) {
	f := newFake()
	s, _ := restingSupervisor(t, f)
	serve(t, s)
	eventually(t, "Resting", f.resting)
	s.PutProfilesBack()
	s.PutProfilesBack()
	eventually(t, "the second request dropped", func() bool { return f.logged("restore Commander settings: no longer asked for") == 1 })
	time.Sleep(2 * testPoll)
	if f.nApplies() != 1 || f.nStarts() != 1 {
		t.Fatalf("%d applies and %d starts, want one of each", f.nApplies(), f.nStarts())
	}
}

func TestApplyIsNotFullByDefault(t *testing.T) {
	f := newFake()
	f.applyErr = errors.New("SwarmII.exe is running; close it first")
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	if _, _, fulls := f.asked(); len(fulls) != 1 || fulls[0] {
		t.Fatalf("fulls %v, want one apply that is not full", fulls)
	}
	// A plain apply that fails raises no notice: the keyboard was not found
	// changed.
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if st := f.last(); st.Changed || st.Err == "" {
		t.Fatalf("last state %+v, want the failure without Changed", st)
	}
}

func TestKeepAsIsRests(t *testing.T) {
	f := newFake()
	f.summaryOf = "The KB7 stays as it is."
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	s.KeepAsIs()
	eventually(t, "Resting", f.resting)
	if jobs, doubts, _ := f.asked(); len(jobs) != 1 || jobs[0] != Keep || !doubts[0] {
		t.Fatalf("jobs %v with doubts %v, want one Keep with doubt", jobs, doubts)
	}
	if !atRest(t, dir) {
		t.Fatal("not at rest after keeping the keyboard as it is")
	}
	if st := f.last(); st.Changed || st.Err != "" || st.Note != "The KB7 stays as it is." || st.RestKind != defaults.RestAsIs {
		t.Fatalf("last state %+v, want Resting, kept as it is, with the summary", st)
	}
	if kind, err := defaults.RestKind(dir); err != nil || kind != defaults.RestAsIs {
		t.Fatalf("RestKind = %q, %v, want the keyboard kept as it is", kind, err)
	}
	if f.loopCtx(0).Err() == nil {
		t.Fatal("the loop was not stopped")
	}
	time.Sleep(2 * testPoll)
	if f.nApplies() != 0 || f.nStarts() != 1 {
		t.Fatalf("%d applies and %d starts, want none and one", f.nApplies(), f.nStarts())
	}
}

func TestKeepAsIsFailureChangesNothing(t *testing.T) {
	f := newFake()
	f.defaultsErr = errors.New("profile 0: lighting table: no answer")
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	s.KeepAsIs()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	// The notice stays as it was: the user has not got what was chosen.
	if st := f.last(); st.Rest || !st.Changed || st.ChangedBy != defaults.ChangedFound || !strings.Contains(st.Err, "lighting table: no answer") {
		t.Fatalf("last state %+v, want Running with the failure and the notice", st)
	}
	if atRest(t, dir) {
		t.Fatal("at rest after a failure")
	}
}

func TestSaveAgainKeepsThePhase(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		f := newFake()
		f.status = &run.Status{Profile: 4}
		f.summaryOf = "Default settings saved (the KB7 as Commander found it)"
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
		s.SaveDefaultsAgain()
		eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
		if jobs, doubts, _ := f.asked(); len(jobs) != 1 || jobs[0] != SaveAgain || doubts[0] {
			t.Fatalf("jobs %v with doubts %v, want one SaveAgain without doubt", jobs, doubts)
		}
		if atRest(t, dir) {
			t.Fatal("at rest after taking the defaults again")
		}
		if !f.sawApplying() {
			t.Fatal("no Applying state reported")
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		var noted bool
		for _, st := range f.states {
			if st.Phase == Running && st.Note == "Default settings saved (the KB7 as Commander found it)" && st.Err == "" {
				noted = true
			}
		}
		if !noted {
			t.Fatalf("no Running state with the summary in %+v", f.states)
		}
		// Reading switches nothing: the keyboard is still on its profile.
		if r := f.resumes[1]; r == nil || *r != (run.Resume{Profile: 4, Active: true}) {
			t.Fatalf("the second loop resumed %+v, want profile 4, active", r)
		}
	})
	t.Run("at rest", func(t *testing.T) {
		f := newFake()
		f.defaultsErr = errors.New("profile 0: lighting table: no answer")
		s, dir := restingSupervisor(t, f)
		serve(t, s)
		eventually(t, "Resting", f.resting)
		s.SaveDefaultsAgain()
		eventually(t, "the failure", func() bool { return f.last().Err != "" })
		if st := f.last(); st.Phase != Resting || !st.Rest || st.Changed || !strings.Contains(st.Err, "lighting table: no answer") {
			t.Fatalf("state %+v, want Resting with the failure", st)
		}
		f.set(func() { f.defaultsErr = nil })
		s.SaveDefaultsAgain()
		eventually(t, "the summary", func() bool { return f.last().Note != "" })
		if st := f.last(); st.Phase != Resting || !st.Rest || st.Err != "" {
			t.Fatalf("state %+v, want Resting with the summary", st)
		}
		if !atRest(t, dir) || f.nStarts() != 0 {
			t.Fatalf("%d starts, want the rest kept and no loop", f.nStarts())
		}
	})
}

func TestRequestsWaitForTheDefaults(t *testing.T) {
	f := newFake()
	f.defaultsFor = 300 * time.Millisecond
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.RestoreDefaults()
	<-f.defaultsStarted
	before := f.nLoaded()
	s.Reload()
	eventually(t, "the reload", func() bool { return f.nLoaded() == before+1 })
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.defaultsEnd.IsZero() {
		t.Fatal("the reload was carried out before the defaults were written")
	}
	if at := f.loadedAt[len(f.loadedAt)-1]; at.Before(f.defaultsEnd) {
		t.Fatalf("the configuration was loaded %v before the defaults were written", f.defaultsEnd.Sub(at))
	}
}

// A stop asked while the defaults are written waits for it, and the rest it
// ends in is recorded all the same: the keyboard holds the defaults by then.
func TestStopDuringTheDefaults(t *testing.T) {
	f := newFake()
	f.defaultsFor = 200 * time.Millisecond
	s, dir := newSupervisor(t, f)
	done := serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.RestoreDefaults()
	<-f.defaultsStarted
	s.Stop()
	waitServe(t, done)
	if !atRest(t, dir) {
		t.Fatal("not at rest: the defaults were written before the stop")
	}
	if st := f.last(); st.Phase != Stopped || !st.Rest || st.Note != "The KB7 has been restored to its default settings." {
		t.Fatalf("last state %+v, want Stopped at rest with the summary", st)
	}
	if n := f.nStarts(); n != 1 {
		t.Fatalf("%d starts, want no loop after the defaults", n)
	}
}

// Without a loop to go back to, a failure leaves the supervisor as it was.
func TestRestoreDefaultsFailureWithoutALoop(t *testing.T) {
	f := newFake()
	f.loadErr = errors.New("a.toml: profile is required")
	f.defaultsErr = errors.New("profile 2: no redraw")
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "Failed", func() bool { return f.last().Phase == Failed })
	s.RestoreDefaults()
	eventually(t, "the failure", func() bool { return f.last().Err == "Could not restore the default settings. Profile 2: no redraw." })
	if st := f.last(); st.Phase != Failed || !st.Changed {
		t.Fatalf("last state %+v, want Failed with the failure and Changed", st)
	}
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d starts without a configuration", n)
	}
}

func TestDefaultsSummary(t *testing.T) {
	o := ledger.Owner{}
	for _, c := range []struct {
		rep  apply.Report
		want string
	}{
		{apply.Report{Written: []byte{0, 1, 2, 3, 4}}, "The KB7 has been restored to its default settings."},
		{apply.Report{Written: []byte{0, 1, 2, 3, 4}, Restored: []ledger.Owner{o, o}}, "The KB7 has been restored to its default settings."},
		{apply.Report{Written: []byte{0, 1, 2, 3, 4}, Notes: []string{"a"}}, "The KB7 has been restored to its default settings. 1 note is in the log."},
		{apply.Report{Written: []byte{0, 1, 2, 3, 4}, Notes: []string{"a", "b"}}, "The KB7 has been restored to its default settings. 2 notes are in the log."},
		// A keyboard that held its defaults already was not written to, and
		// is not one Commander never changed.
		{apply.Report{Kept: []byte{0, 1, 2, 3, 4}}, "The KB7 has been restored to its default settings."},
		{apply.Report{Kept: []byte{0, 1, 2, 4}, Written: []byte{3}}, "The KB7 has been restored to its default settings."},
		{apply.Report{Notes: []string{"a"}}, "Commander never changed the KB7, so its current settings are saved as its default settings."},
	} {
		if got := defaultsSummary(c.rep, productName); got != c.want {
			t.Errorf("defaultsSummary = %q, want %q", got, c.want)
		}
	}
}

func (f *fake) nStates() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.states)
}

func TestChangedSticksUntilChosen(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	if st := f.last(); st.Phase != Running || !st.Changed {
		t.Fatalf("last state %+v, want Running with Changed", st)
	}
	// Seen again, it is not reported again.
	n := f.nStates()
	s.checked(true)
	if got := f.nStates(); got != n {
		t.Fatalf("%d states reported for a change that was known", got-n)
	}
	s.Reload()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if st := f.last(); !st.Changed {
		t.Fatalf("state %+v after a reload, want Changed kept", st)
	}
	// A later comparison that finds nothing does not end the notice either.
	s.checked(false)
	if st := s.State(); !st.Changed {
		t.Fatalf("state %+v, want Changed kept until the user chooses", st)
	}
	if atRest(t, dir) || f.nApplies() != 0 {
		t.Fatal("noticing a change wrote something")
	}
	if jobs, _, _ := f.asked(); len(jobs) != 0 {
		t.Fatalf("noticing a change started %v", jobs)
	}
}

func TestCheckedFalseReportsNothing(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	n := f.nStates()
	s.checked(false)
	time.Sleep(2 * testPoll)
	if got := f.nStates(); got != n {
		t.Fatalf("%d states reported for a keyboard that holds the layout", got-n)
	}
	if st := s.State(); st.Changed {
		t.Fatalf("state %+v, want Changed false", st)
	}
}

func TestCheckIsAskedUntilDone(t *testing.T) {
	for _, changed := range []bool{false, true} {
		s, _ := newSupervisor(t, newFake())
		if !s.takeCheck() || !s.takeCheck() {
			t.Fatal("takeCheck is false before any comparison")
		}
		s.checked(changed)
		if s.takeCheck() {
			t.Fatalf("takeCheck is true after a comparison reported %v", changed)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestApplyWhileChangedIsFull(t *testing.T) {
	f := newFake()
	f.applyErr = errors.New("SwarmII.exe is running; close it first")
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	s.Apply()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if _, _, fulls := f.asked(); len(fulls) != 1 || !fulls[0] {
		t.Fatalf("fulls %v, want one full apply", fulls)
	}
	if st := f.last(); !st.Changed || st.Err == "" {
		t.Fatalf("state %+v after a failed apply, want Changed kept", st)
	}
	f.set(func() { f.applyErr = nil })
	s.Apply()
	eventually(t, "a third start", func() bool { return f.nStarts() == 3 })
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if _, _, fulls := f.asked(); len(fulls) != 2 || !fulls[1] {
		t.Fatalf("fulls %v, want a second full apply", fulls)
	}
	if st := f.last(); st.Changed || st.Err != "" {
		t.Fatalf("state %+v after the apply, want Changed ended", st)
	}
	// With the notice gone an apply trusts the ledger again.
	s.Apply()
	eventually(t, "a fourth start", func() bool { return f.nStarts() == 4 })
	if _, _, fulls := f.asked(); len(fulls) != 3 || fulls[2] {
		t.Fatalf("fulls %v, want a third apply that is not full", fulls)
	}
}

func TestRestoreDefaultsWhileChangedDoubts(t *testing.T) {
	for _, changed := range []bool{true, false} {
		f := newFake()
		s, _ := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		if changed {
			s.checked(true)
		}
		s.RestoreDefaults()
		eventually(t, "Resting", f.resting)
		if _, doubts, _ := f.asked(); len(doubts) != 1 || doubts[0] != changed {
			t.Fatalf("changed %v: doubts %v", changed, doubts)
		}
		if st := f.last(); st.Changed {
			t.Fatalf("state %+v, want Changed ended by going restoring the defaults", st)
		}
		s.Stop()
		eventually(t, "Stopped", func() bool { return f.last().Phase == Stopped && !userHeld() })
	}
}

func TestKeepAsIsEndsTheNotice(t *testing.T) {
	f := newFake()
	s, dir := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	s.KeepAsIs()
	eventually(t, "Resting", f.resting)
	if st := f.last(); st.Changed {
		t.Fatalf("state %+v, want Changed ended", st)
	}
	if !atRest(t, dir) || f.nApplies() != 0 {
		t.Fatal("keeping the keyboard as it is did not rest, or applied")
	}
}

func TestNoCheckForAKeyboardNeverWrittenTo(t *testing.T) {
	f := newFake()
	f.positions = 0
	s, _ := newSupervisor(t, f)
	defer s.Close()
	// Every loop asks anew: a reload, or the loop after the first apply.
	for i := 0; i < 3; i++ {
		if s.takeCheck() {
			t.Fatalf("loop %d: takeCheck is true although the ledger holds no position", i)
		}
	}
	// The first apply has given the ledger its positions: from then on the
	// keyboard holds a layout of Commander's that can be lost.
	f.set(func() { f.positions = 12 })
	if !s.takeCheck() || !s.takeCheck() {
		t.Fatal("takeCheck is false although the ledger holds positions now")
	}
	s.checked(false)
	if s.takeCheck() {
		t.Fatal("takeCheck is true after a comparison was reported")
	}
}

func TestCheckWhenTheLedgerHoldsPositions(t *testing.T) {
	f := newFake()
	f.positions = 3
	s, _ := newSupervisor(t, f)
	if !s.takeCheck() {
		t.Fatal("takeCheck is false although the ledger holds positions")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// A ledger that cannot be loaded says nothing about the keyboard: it is
	// compared, as a keyboard Commander wrote to.
	g := newFake()
	g.positions, g.positionsErr = 0, errors.New("the ledger is damaged")
	s2, _ := newSupervisor(t, g)
	defer s2.Close()
	if !s2.takeCheck() {
		t.Fatal("takeCheck is false although the ledger could not be loaded")
	}
}

func TestPositionsOfTheRealLedger(t *testing.T) {
	// A folder without a ledger is one Commander never applied anything from.
	n, err := ledgerPositions(t.TempDir())
	if err != nil || n != 0 {
		t.Fatalf("ledgerPositions = %d, %v, want 0 and no error", n, err)
	}
}

// TestDefaultsMarksItsStates: the Applying state of work for the defaults
// and the state with its outcome say that they are the defaults', and no
// state of an Apply or of the loop does.
func TestDefaultsMarksItsStates(t *testing.T) {
	f := newFake()
	f.status = &run.Status{Profile: 4}
	f.summaryOf = "Default settings saved (the KB7 as Commander found it)"
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "the loop's status", func() bool { return f.last().Run.Profile == 4 })
	s.SaveDefaultsAgain()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	eventually(t, "the loop's status again", func() bool {
		st := f.last()
		return st.Phase == Running && st.Run.Profile == 4 && st.Note == ""
	})
	s.Apply()
	eventually(t, "a third start", func() bool { return f.nStarts() == 3 })
	eventually(t, "the loop's status a third time", func() bool {
		st := f.last()
		return st.Phase == Running && st.Run.Profile == 4 && st.Note == ""
	})
	f.mu.Lock()
	defer f.mu.Unlock()
	var applying, noted []bool
	for _, st := range f.states {
		switch {
		case st.Phase == Applying:
			applying = append(applying, st.Defaults)
		case st.Note != "":
			noted = append(noted, st.Defaults)
		case st.Defaults:
			t.Errorf("state %+v is marked as the defaults'", st)
		}
	}
	if want := []bool{true, false}; !slices.Equal(applying, want) {
		t.Errorf("Defaults of the Applying states %v, want %v", applying, want)
	}
	if want := []bool{true, false}; !slices.Equal(noted, want) {
		t.Errorf("Defaults of the states with a note %v, want %v", noted, want)
	}
}

// TestDefaultsMarksItsOutcomeAtRest: the outcome of restoring the defaults is
// the defaults', a save at rest afterward is not.
func TestDefaultsMarksItsOutcomeAtRest(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.RestoreDefaults()
	eventually(t, "Resting", f.resting)
	if st := f.last(); !st.Defaults || st.Note == "" {
		t.Fatalf("state %+v, want the defaults' outcome", st)
	}
	if st := s.State(); !st.Defaults {
		t.Fatalf("State() %+v, want the defaults' outcome", st)
	}
	s.Apply()
	eventually(t, "the note of an Apply at rest", func() bool { return f.last().Note == RestNote })
	if st := f.last(); st.Defaults {
		t.Fatalf("state %+v of an Apply at rest is marked as the defaults'", st)
	}
}

// TestDefaultsMarksAFailure: a failure of work for the defaults are its
// outcome too.
func TestDefaultsMarksAFailure(t *testing.T) {
	f := newFake()
	f.defaultsErr = errors.New("profile 2: no redraw")
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.RestoreDefaults()
	eventually(t, "the failure", func() bool { return f.last().Err != "" })
	if st := f.last(); !st.Defaults || st.Phase != Running {
		t.Fatalf("state %+v, want Running with the defaults' failure", st)
	}
}

// Keeping the keyboard as it is answers the notice. Without the notice, or
// at rest, the request is dropped: it would empty the ledger of a keyboard
// that holds Commander's layout.
func TestKeepAsIsWithoutTheNoticeDoesNothing(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		f := newFake()
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		s.KeepAsIs()
		eventually(t, "the log line", func() bool {
			return f.logged("keep the KB7 as it is: no longer asked for, the KB7 has your Commander settings") == 1
		})
		time.Sleep(2 * testPoll)
		if jobs, _, _ := f.asked(); len(jobs) != 0 {
			t.Fatalf("jobs %v, want none", jobs)
		}
		if f.loopCtx(0).Err() != nil || f.nStarts() != 1 || atRest(t, dir) {
			t.Fatalf("the loop was stopped, started again or put to rest: %d starts", f.nStarts())
		}
	})
	t.Run("at rest", func(t *testing.T) {
		f := newFake()
		s, dir := restingSupervisor(t, f)
		serve(t, s)
		eventually(t, "Resting", f.resting)
		s.KeepAsIs()
		eventually(t, "the log line", func() bool {
			return f.logged("keep the KB7 as it is: no longer asked for, Commander is not using the KB7 already") == 1
		})
		time.Sleep(2 * testPoll)
		if jobs, _, _ := f.asked(); len(jobs) != 0 {
			t.Fatalf("jobs %v, want none", jobs)
		}
		if kind, err := defaults.RestKind(dir); err != nil || kind != defaults.RestDefaults {
			t.Fatalf("RestKind = %q, %v, want the rest as it began", kind, err)
		}
	})
}

// Asked twice for one notice, the keyboard is kept as it is once.
func TestKeepAsIsAskedTwiceRestsOnce(t *testing.T) {
	f := newFake()
	f.defaultsFor = 100 * time.Millisecond
	s, _ := newSupervisor(t, f)
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.checked(true)
	s.KeepAsIs()
	s.KeepAsIs()
	eventually(t, "the second request dropped", func() bool {
		return f.logged("keep the KB7 as it is: no longer asked for, Commander is not using the KB7 already") == 1
	})
	if jobs, _, _ := f.asked(); len(jobs) != 1 {
		t.Fatalf("jobs %v, want one Keep", jobs)
	}
	if !f.resting() {
		t.Fatalf("state %+v, want Resting", f.last())
	}
}

// A comparison that the loop reports while it is being stopped for an Apply
// counts for that Apply: every picture is sent again.
func TestApplySeesAComparisonReportedDuringTheStop(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	f.onStop = func() { s.checked(true) }
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.Apply()
	eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
	if _, _, fulls := f.asked(); len(fulls) != 1 || !fulls[0] {
		t.Fatalf("fulls %v, want one full apply", fulls)
	}
}

// The same for restoring the defaults: the picture slots are in doubt.
func TestRestoreDefaultsSeesAComparisonReportedDuringTheStop(t *testing.T) {
	f := newFake()
	s, _ := newSupervisor(t, f)
	f.onStop = func() { s.checked(true) }
	serve(t, s)
	eventually(t, "a start", func() bool { return f.nStarts() == 1 })
	s.RestoreDefaults()
	eventually(t, "Resting", f.resting)
	if _, doubts, _ := f.asked(); len(doubts) != 1 || !doubts[0] {
		t.Fatalf("doubts %v, want the restoring the defaults to doubt the slots", doubts)
	}
}

// changedMarker returns the reason in the changed marker of dir.
func changedMarker(t *testing.T, dir string) string {
	t.Helper()
	reason, err := defaults.Changed(dir)
	if err != nil {
		t.Fatal(err)
	}
	return reason
}

// Every change of Changed is written to the folder, with its reason.
func TestChangedIsWrittenToTheFolder(t *testing.T) {
	t.Run("found, then put back", func(t *testing.T) {
		f := newFake()
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		if got := changedMarker(t, dir); got != "" {
			t.Fatalf("changed marker %q before anything was found", got)
		}
		s.checked(true)
		if st := f.last(); !st.Changed || st.ChangedBy != defaults.ChangedFound {
			t.Fatalf("state %+v, want Changed by found", st)
		}
		if got := changedMarker(t, dir); got != defaults.ChangedFound {
			t.Fatalf("changed marker %q, want found", got)
		}
		s.Apply()
		eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
		eventually(t, "the notice ended", func() bool { return !f.last().Changed })
		if st := f.last(); st.ChangedBy != "" {
			t.Fatalf("state %+v, want no reason left", st)
		}
		if got := changedMarker(t, dir); got != "" {
			t.Fatalf("changed marker %q after the layout was put back", got)
		}
	})
	t.Run("restoring the defaults failed", func(t *testing.T) {
		f := newFake()
		f.defaultsErr = errors.New("profile 2: no redraw")
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		s.RestoreDefaults()
		eventually(t, "the failure", func() bool { return f.last().Err != "" })
		if st := f.last(); !st.Changed || st.ChangedBy != defaults.ChangedUnfinished {
			t.Fatalf("state %+v, want Changed by unfinished", st)
		}
		if got := changedMarker(t, dir); got != defaults.ChangedUnfinished {
			t.Fatalf("changed marker %q, want unfinished", got)
		}
		// Done again, it works: the rest begins and the notice ends.
		f.set(func() { f.defaultsErr = nil })
		s.RestoreDefaults()
		eventually(t, "Resting", f.resting)
		if st := f.last(); st.Changed || st.ChangedBy != "" || st.RestKind != defaults.RestDefaults {
			t.Fatalf("state %+v, want the rest on the defaults without a notice", st)
		}
		if got := changedMarker(t, dir); got != "" {
			t.Fatalf("changed marker %q at rest", got)
		}
	})
	t.Run("putting the profiles back failed", func(t *testing.T) {
		f := newFake()
		f.applyErr = errors.New("picture 3: no answer")
		s, dir := restingSupervisor(t, f)
		serve(t, s)
		eventually(t, "Resting", f.resting)
		s.PutProfilesBack()
		eventually(t, "Running", func() bool { return f.last().Phase == Running })
		// The rest is ended before the apply; the failure is kept in the
		// folder instead.
		if st := f.last(); st.Rest || st.RestKind != "" || !st.Changed || st.ChangedBy != defaults.ChangedUnfinished {
			t.Fatalf("state %+v, want Commander on with Changed by unfinished", st)
		}
		if atRest(t, dir) {
			t.Fatal("still at rest after putting the profiles back that failed")
		}
		if got := changedMarker(t, dir); got != defaults.ChangedUnfinished {
			t.Fatalf("changed marker %q, want unfinished", got)
		}
	})
	t.Run("kept as it is", func(t *testing.T) {
		f := newFake()
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		s.checked(true)
		s.KeepAsIs()
		eventually(t, "Resting", f.resting)
		if got := changedMarker(t, dir); got != "" {
			t.Fatalf("changed marker %q after the keyboard was kept as it is", got)
		}
	})
}

// The notice is up again after a restart, without a new comparison and also
// when the ledger holds no position.
func TestChangedSurvivesARestart(t *testing.T) {
	for _, reason := range []string{defaults.ChangedFound, defaults.ChangedUnfinished} {
		t.Run(reason, func(t *testing.T) {
			f := newFake()
			f.positions = 0
			dir := t.TempDir()
			if err := defaults.SetChanged(dir, reason); err != nil {
				t.Fatal(err)
			}
			s, err := New(dir, f.options())
			if err != nil {
				t.Fatal(err)
			}
			serve(t, s)
			eventually(t, "a start", func() bool { return f.nStarts() == 1 })
			eventually(t, "Running", func() bool { return f.last().Phase == Running })
			f.mu.Lock()
			for _, st := range f.states {
				if !st.Changed || st.ChangedBy != reason {
					t.Errorf("state %+v, want Changed by %s from the start", st, reason)
				}
			}
			f.mu.Unlock()
			if got := changedMarker(t, dir); got != reason {
				t.Errorf("changed marker %q after the start, want %q", got, reason)
			}
		})
	}
	t.Run("a marker that cannot be read", func(t *testing.T) {
		f := newFake()
		dir := t.TempDir()
		// A folder where the file belongs cannot be read as one.
		if err := os.MkdirAll(filepath.Join(defaults.Dir(dir), "changed"), 0o755); err != nil {
			t.Fatal(err)
		}
		s, err := New(dir, f.options())
		if err != nil {
			t.Fatal(err)
		}
		serve(t, s)
		eventually(t, "Running", func() bool { return f.last().Phase == Running })
		if st := f.last(); !st.Changed || st.ChangedBy != defaults.ChangedFound {
			t.Fatalf("state %+v, want Changed by found", st)
		}
		if f.logged("the changed marker could not be read") != 1 {
			t.Error("the marker that could not be read was not logged once")
		}
	})
}

// The state says how the rest began, and follows a rest that begins anew.
func TestRestKindIsReported(t *testing.T) {
	f := newFake()
	dir := t.TempDir()
	if err := defaults.SetRest(dir, defaults.RestAsIs); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, f.options())
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "Resting", f.resting)
	if st := f.last(); st.RestKind != defaults.RestAsIs {
		t.Fatalf("state %+v, want the keyboard kept as it is", st)
	}
	s.RestoreDefaults()
	eventually(t, "the summary", func() bool { return f.last().Note != "" })
	if st := f.last(); !st.Rest || st.RestKind != defaults.RestDefaults {
		t.Fatalf("state %+v, want the rest on the defaults", st)
	}
	if kind, err := defaults.RestKind(dir); err != nil || kind != defaults.RestDefaults {
		t.Fatalf("RestKind = %q, %v, want defaults", kind, err)
	}
	s.PutProfilesBack()
	eventually(t, "Running", func() bool { return f.last().Phase == Running })
	if st := f.last(); st.Rest || st.RestKind != "" {
		t.Fatalf("state %+v, want no rest and no kind", st)
	}
}

// A rest marker that is there and cannot be read counts as a rest: nothing
// may be written to a keyboard the user may have asked to leave alone.
func TestARestMarkerThatCannotBeReadCountsAsRest(t *testing.T) {
	f := newFake()
	dir := t.TempDir()
	// A folder where the file belongs cannot be read as one.
	if err := os.MkdirAll(filepath.Join(defaults.Dir(dir), "rest"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, f.options())
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s)
	eventually(t, "Resting", f.resting)
	wantErr := func(what string) {
		t.Helper()
		st := f.last()
		if st.Phase != Resting || !st.Rest ||
			!strings.HasPrefix(st.Err, "Commander can't tell whether it may use the KB7: ") ||
			!strings.HasSuffix(st.Err, "; it does not use the KB7") {
			t.Fatalf("%s: state %+v, want Resting with the marker that could not be read", what, st)
		}
	}
	wantErr("at the start")
	s.Apply()
	eventually(t, "the note", func() bool { return f.last().Note == RestNote })
	wantErr("after an Apply")
	s.Reload()
	eventually(t, "the reload", func() bool { return f.nLoaded() == 3 })
	time.Sleep(2 * testPoll)
	wantErr("after a reload")
	if f.nStarts() != 0 || f.nApplies() != 0 {
		t.Fatalf("%d starts and %d applies, want none", f.nStarts(), f.nApplies())
	}
}

// Restoring the defaults that failed before any table was sent left the keyboard
// as it was: the failure is reported, and no notice is raised.
func TestRestoreDefaultsFailureBeforeAnyWriteRaisesNoNotice(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		f := newFake()
		f.defaultsErr = errors.New("SwarmII.exe is running; close it first")
		f.noWrite = true
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		s.RestoreDefaults()
		eventually(t, "a second start", func() bool { return f.nStarts() == 2 })
		eventually(t, "Running", func() bool { return f.last().Phase == Running })
		st := f.last()
		if st.Err != "Could not restore the default settings. SwarmII.exe is running; close it first." || st.Changed || st.ChangedBy != "" || st.Rest {
			t.Fatalf("last state %+v, want Running with the failure and no notice", st)
		}
		if got := changedMarker(t, dir); got != "" {
			t.Fatalf("changed marker %q, want none", got)
		}
		if atRest(t, dir) {
			t.Fatal("at rest after restoring the defaults failed")
		}
	})
	// A notice that was up stays as it was.
	t.Run("with the notice up", func(t *testing.T) {
		f := newFake()
		f.defaultsErr = errors.New("SwarmII.exe is running; close it first")
		f.noWrite = true
		s, dir := newSupervisor(t, f)
		serve(t, s)
		eventually(t, "a start", func() bool { return f.nStarts() == 1 })
		s.checked(true)
		s.RestoreDefaults()
		eventually(t, "the failure", func() bool { return f.last().Err != "" })
		if st := f.last(); !st.Changed || st.ChangedBy != defaults.ChangedFound {
			t.Fatalf("last state %+v, want the notice kept as found", st)
		}
		if got := changedMarker(t, dir); got != defaults.ChangedFound {
			t.Fatalf("changed marker %q, want found", got)
		}
	})
	t.Run("at rest", func(t *testing.T) {
		f := newFake()
		f.defaultsErr = errors.New("the keyboard was not found")
		f.noWrite = true
		s, dir := restingSupervisor(t, f)
		serve(t, s)
		eventually(t, "Resting", f.resting)
		s.RestoreDefaults()
		eventually(t, "the failure", func() bool { return f.last().Err != "" })
		if st := f.last(); st.Phase != Resting || !st.Rest || st.Changed {
			t.Fatalf("last state %+v, want the rest kept and no notice", st)
		}
		if got := changedMarker(t, dir); got != "" {
			t.Fatalf("changed marker %q, want none", got)
		}
	})
}
