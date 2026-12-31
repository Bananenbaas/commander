// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/access"
	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/audio"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/keys"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/request"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
	"github.com/Bananenbaas/commander/screen/internal/sentence"
	"github.com/Bananenbaas/commander/screen/internal/store"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

type Phase int

const (
	Starting Phase = iota
	Running
	Applying
	Failed
	Stopped
	Resting
	Off
)

func (p Phase) String() string {
	switch p {
	case Starting:
		return "starting"
	case Running:
		return "running"
	case Applying:
		return "applying"
	case Failed:
		return "failed"
	case Stopped:
		return "stopped"
	case Resting:
		return "resting"
	case Off:
		return "off"
	}
	return fmt.Sprintf("phase %d", int(p))
}

type State struct {
	Phase        Phase
	Run          run.Status
	Err          string
	ErrUnplug    bool
	Note         string
	Rest         bool
	RestKind     string
	Changed      bool
	ChangedBy    string
	Defaults     bool
	Progress     apply.Progress
	Reloading    bool
	Owed         bool
	SaveErr      string
	NoAnswer     bool
	NotConnected bool
	Unsupported  bool
	SaveFails    int
}

const reloadLimit = 15 * time.Second

const RestNote = "Commander is not using the KB7. The KB7 won't get any changes until you restore your Commander settings."

func RestNoteFor(n module.DeviceName) string {
	return "Commander is not using " + n.InSentence() + ". " + n.AtStart() + " won't get any changes until you restore your Commander settings."
}

const FactoryResetNote = "The KB7 is on factory settings."

func FactoryResetNoteFor(n module.DeviceName) string {
	return n.AtStart() + " is on factory settings."
}

var productName = module.DeviceName{Name: "KB7"}

func (s *Supervisor) name() module.DeviceName {
	if s.naming != nil {
		if n := s.naming(); n.Name != "" {
			return n
		}
	}
	return productName
}

type DefaultsJob int

const (
	WriteBack DefaultsJob = iota
	Keep
	SaveAgain
	Reset
)

func (j DefaultsJob) String() string {
	switch j {
	case WriteBack:
		return "restore default settings"
	case Keep:
		return "keep the KB7 as it is"
	case SaveAgain:
		return "save the KB7 as it is now as its default settings"
	case Reset:
		return "factory reset the KB7"
	}
	return fmt.Sprintf("job %d", int(j))
}

type Options struct {
	Logf      func(format string, args ...any)
	OnState   func(State)
	Load      func(dir string) (*layout.Config, error)
	Loop      func(ctx context.Context, cfg *layout.Config, resume *run.Resume, status func(run.Status)) error
	Apply     func(ctx context.Context, cfg *layout.Config, full bool) (string, error)
	Defaults  func(ctx context.Context, job DefaultsJob, doubt bool) (summary string, began bool, err error)
	Positions func(dir string) (int, error)
	Poll      time.Duration
	Version   string
	Plugins   action.Plugins
	Signals   func() map[string]bool
	Switch    *gameswitch.Switch
	Off       bool
	Naming    func() module.DeviceName
	Reloaded  func()
	KeepLocks bool
	UserLock  func() (release func() error, err error)
	Keys      *action.Keys
	Starts    action.Launcher
}

const defaultPoll = 2 * time.Second

const settleTime = 2 * time.Second

var acquireUser = runlock.AcquireUser

var openAudio = func(logf func(string, ...any)) (run.Audio, io.Closer, error) {
	w, err := audio.New(logf)
	if err != nil {
		return nil, nil, err
	}
	return w, w, nil
}

var noStatus = run.Status{Profile: -1}

type op int

const (
	opReload op = iota
	opApply
	opStop
	opRestoreDefaults
	opPutProfilesBack
	opKeepAsIs
	opSaveAgain
	opFactoryReset
	opSwitchOff
	opSwitchOn
	opRetry
	opGiveBack
	opTakeBack
)

func (o op) String() string {
	switch o {
	case opReload:
		return "reload"
	case opApply:
		return "save to the KB7"
	case opStop:
		return "stop"
	case opRestoreDefaults:
		return "restore default settings"
	case opPutProfilesBack:
		return "restore Commander settings"
	case opKeepAsIs:
		return "keep the KB7 as it is"
	case opSaveAgain:
		return "save the KB7 as it is now as its default settings"
	case opFactoryReset:
		return "factory reset the KB7"
	case opSwitchOff:
		return "switch off the KB7"
	case opSwitchOn:
		return "switch on the KB7"
	case opRetry:
		return "save to the KB7 again"
	case opGiveBack:
		return "give back the locks"
	case opTakeBack:
		return "take the locks again"
	}
	return fmt.Sprintf("request %d", int(o))
}

type queued struct {
	op   op
	done chan struct{}
	res  *error
}

type loopRun struct {
	cfg    *layout.Config
	cancel context.CancelFunc
	done   chan error
}

type applyResult struct {
	op      op
	cfg     *layout.Config
	prev    State
	summary string
	err     error
	began   bool
}

type Supervisor struct {
	dir       string
	logf      func(string, ...any)
	onState   func(State)
	load      func(string) (*layout.Config, error)
	loop      func(context.Context, *layout.Config, *run.Resume, func(run.Status)) error
	apply     func(context.Context, *layout.Config, bool) (string, error)
	work      func(context.Context, DefaultsJob, bool) (string, bool, error)
	positions func(string) (int, error)
	poll      time.Duration
	version   string
	release   func() error
	naming    func() module.DeviceName
	audio     run.Audio
	trace     *device.Trace
	judge     *device.Judge
	held      *keys.Held
	served    atomic.Bool
	end       ending
	locks     heldLocks

	qmu   sync.Mutex
	queue []queued
	wake  chan struct{}
	over  bool

	off bool

	smu      sync.Mutex
	state    State
	reported State
	lastRun  run.Status

	compared atomic.Bool

	resume *run.Resume

	restWhy string

	cur       *loopRun
	applyDone chan applyResult

	now        func() time.Time
	progressAt time.Time

	reloadAt time.Time

	retries int
	triedAt time.Time

	applyFrom, applyOn, applyChosen int

	loadFailed bool
	loadMark   string
	seen       string
	seenAt     time.Time
	markOf     func(string) string
	reloaded   func()
	settle     time.Duration
}

func (s *Supervisor) Audio() run.Audio { return s.audio }

func New(dir string, o Options) (*Supervisor, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("%s is not a folder: %w", dir, err)
	} else if !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	locks := heldLocks{acquire: o.UserLock}
	if err := locks.take(abs); err != nil {
		return nil, err
	}
	logf := o.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if err := store.Convert(abs, logf); err != nil {
		locks.giveBack()
		return nil, fmt.Errorf("converting the configuration folder: %w", err)
	}
	if err := request.Clear(abs); err != nil {
		locks.giveBack()
		return nil, fmt.Errorf("removing a stale request: %w", err)
	}
	release := func() error { return nil }

	s := &Supervisor{
		dir:       abs,
		logf:      logf,
		onState:   o.OnState,
		load:      o.Load,
		loop:      o.Loop,
		apply:     o.Apply,
		work:      o.Defaults,
		positions: o.Positions,
		poll:      o.Poll,
		version:   o.Version,
		naming:    o.Naming,
		off:       o.Off,
		wake:      make(chan struct{}, 1),
		state:     State{Phase: Starting, Run: noStatus},
		now:       time.Now,
		markOf:    layout.FolderMark,
		reloaded:  o.Reloaded,
		settle:    settleTime,
		end:       ending{asked: make(chan struct{}), wait: loopEndWait, save: saveEndWait, hard: writeEndWait, keep: o.KeepLocks},
	}
	s.reported = s.state
	s.trace = device.NewTrace(s.logf)
	s.end.moved = s.trace.Moved
	s.judge = &device.Judge{Now: func() time.Time { return s.now() }, Logf: s.logf}
	if s.load == nil {
		s.load = layout.Load
	}
	if s.apply == nil {
		s.apply = s.applyButtons
	}
	if s.work == nil {
		s.work = s.defaultsWork
	}
	if s.positions == nil {
		s.positions = ledgerPositions
	}
	if s.poll <= 0 {
		s.poll = defaultPoll
	}
	if s.loop == nil {
		pressed := o.Keys
		if pressed == nil {
			inj, err := action.NewInjector()
			if err != nil {
				locks.giveBack()
				return nil, err
			}
			if cl, ok := inj.(io.Closer); ok {
				release = cl.Close
			}
			pressed = action.NewKeys(inj)
			closing := release
			release = func() error { pressed.Close(); return closing() }
		}
		starts := o.Starts
		if starts == nil {
			starts = action.NewLauncher()
		}
		if a, cl, err := openAudio(s.logf); err != nil {
			if !errors.Is(err, audio.ErrUnsupported) {
				s.logf("the volume mixer is off: %v", err)
			}
		} else {
			s.audio = a
			locks := release
			release = func() error { return errors.Join(cl.Close(), locks()) }
		}
		exec := &action.Executor{Keys: pressed, L: starts, Plugins: o.Plugins}
		if o.Switch != nil {
			exec.Game = o.Switch.SwitchTo
		}
		s.held = keys.SystemHeld(s.logf)
		s.loop = s.runLoop(exec, o.Signals, o.Switch)
	}
	s.locks = locks
	var once sync.Once
	var releaseErr error
	s.release = func() error {
		once.Do(func() {
			releaseErr = release()
		})
		return releaseErr
	}
	return s, nil
}

type heldLocks struct {
	acquire   func() (release func() error, err error)
	user, dir func() error
}

func (l *heldLocks) all() bool { return l.user != nil && l.dir != nil }

func (l *heldLocks) take(abs string) error {
	hadUser := l.user != nil
	if !hadUser {
		acquire := l.acquire
		if acquire == nil {
			acquire = acquireUser
		}
		release, err := acquire()
		if errors.Is(err, runlock.ErrUserHeld) {
			if l.dir == nil {
				if held, herr := runlock.Held(abs); herr == nil && held {
					return fmt.Errorf("Commander or kb7screen run is already running for this folder: %w", runlock.ErrHeld)
				}
			}
			return fmt.Errorf("Commander or kb7screen run is already running for another folder: %w", err)
		}
		if err != nil {
			return err
		}
		l.user = release
	}
	if l.dir != nil {
		return nil
	}
	release, err := runlock.Acquire(abs)
	if err != nil {
		if errors.Is(err, runlock.ErrHeld) {
			err = fmt.Errorf("Commander or kb7screen run is already running for this folder: %w", err)
		}
		if !hadUser {
			err = errors.Join(err, giveBackLock(&l.user))
		}
		return err
	}
	l.dir = release
	return nil
}

func (l *heldLocks) giveBack() error {
	return errors.Join(giveBackLock(&l.dir), giveBackLock(&l.user))
}

func giveBackLock(release *func() error) error {
	if *release == nil {
		return nil
	}
	if err := (*release)(); err != nil {
		return err
	}
	*release = nil
	return nil
}

func (s *Supervisor) GiveBackLocks() error { return s.pushResult(opGiveBack) }

func (s *Supervisor) TakeLocksAgain() error { return s.pushResult(opTakeBack) }

var errNotServing = errors.New("the supervisor does not run")

func (s *Supervisor) pushResult(o op) error {
	res := errNotServing
	done := make(chan struct{})
	s.qmu.Lock()
	if s.over {
		s.qmu.Unlock()
		return res
	}
	s.queue = append(s.queue, queued{op: o, done: done, res: &res})
	s.qmu.Unlock()
	s.wakeUp()
	<-done
	return res
}

func (s *Supervisor) giveBack() error {
	if !s.switchOff() {
		return errStillRuns
	}
	if s.locks.user == nil && s.locks.dir == nil {
		return nil
	}
	if err := s.locks.giveBack(); err != nil {
		return fmt.Errorf("giving back the locks: %w", err)
	}
	s.logf("the locks are given back")
	return nil
}

func (s *Supervisor) takeBack() error {
	if s.locks.all() {
		return nil
	}
	if err := s.locks.take(s.dir); err != nil {
		return err
	}
	s.logf("the locks are taken again")
	return nil
}

func (s *Supervisor) Dir() string { return s.dir }

func (s *Supervisor) Reload() { s.push(opReload) }

func (s *Supervisor) Apply() { s.push(opApply) }

func (s *Supervisor) RestoreDefaults() { s.push(opRestoreDefaults) }

func (s *Supervisor) PutProfilesBack() { s.push(opPutProfilesBack) }

func (s *Supervisor) KeepAsIs() { s.push(opKeepAsIs) }

func (s *Supervisor) SaveDefaultsAgain() { s.push(opSaveAgain) }

func (s *Supervisor) FactoryReset() { s.push(opFactoryReset) }

func (s *Supervisor) Stop() { s.push(opStop) }

func (s *Supervisor) SwitchOff() <-chan struct{} { return s.pushWait(opSwitchOff) }

func (s *Supervisor) SwitchOn() <-chan struct{} { return s.pushWait(opSwitchOn) }

func (s *Supervisor) push(o op) {
	if o == opStop {
		s.askEnd()
	}
	s.qmu.Lock()
	s.queue = append(s.queue, queued{op: o})
	s.qmu.Unlock()
	s.wakeUp()
}

func (s *Supervisor) pushWait(o op) <-chan struct{} {
	done := make(chan struct{})
	s.qmu.Lock()
	if s.over {
		s.qmu.Unlock()
		close(done)
		return done
	}
	s.queue = append(s.queue, queued{op: o, done: done})
	s.qmu.Unlock()
	s.wakeUp()
	return done
}

func (s *Supervisor) wakeUp() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Supervisor) endQueue() {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	s.over = true
	for _, q := range s.queue {
		if q.done != nil {
			close(q.done)
		}
	}
	s.queue = nil
}

func (s *Supervisor) stopNext() bool {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	return len(s.queue) > 0 && s.queue[0].op == opStop
}

func (s *Supervisor) pop() (queued, bool) {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	if len(s.queue) == 0 {
		return queued{}, false
	}
	q := s.queue[0]
	s.queue = s.queue[1:]
	return q, true
}

func (s *Supervisor) update(fn func(*State) bool) {
	s.smu.Lock()
	defer s.smu.Unlock()
	if !fn(&s.state) {
		return
	}
	s.reported = s.state
	if s.onState != nil {
		s.onState(s.state)
	}
	s.state.Note = ""
	if s.state.Phase != Applying {
		s.state.Defaults = false
	}
}

func (s *Supervisor) set(st State) {
	s.update(func(p *State) bool {
		st.Rest, st.RestKind = p.Rest, p.RestKind
		st.Changed, st.ChangedBy = p.Changed, p.ChangedBy
		st.Owed, st.SaveErr, st.NoAnswer, st.NotConnected, st.Unsupported, st.SaveFails = p.Owed, p.SaveErr, p.NoAnswer, p.NotConnected, p.Unsupported, p.SaveFails
		*p = st
		return true
	})
}

func (s *Supervisor) markChanged(st *State, reason string) {
	if st.Changed == (reason != "") && st.ChangedBy == reason {
		return
	}
	st.Changed, st.ChangedBy = reason != "", reason
	if err := defaults.SetChanged(s.dir, reason); err != nil {
		s.logf("the changed marker could not be written, so a restart forgets it: %v", err)
	}
}

func (s *Supervisor) markOwed(st *State, owed bool, why string) {
	if st.Owed == owed {
		return
	}
	st.Owed = owed
	if owed {
		s.logf("the KB7 does not have the last save yet: Commander writes it once the KB7 answers")
	} else {
		st.SaveErr, st.NoAnswer, st.NotConnected, st.Unsupported = "", false, false, false
		s.logf("the KB7 no longer waits for a save: %s", why)
	}
	if err := defaults.SetOwed(s.dir, owed); err != nil {
		s.logf("the owed marker could not be written, so a restart forgets it: %v", err)
	}
}

func noAnswer(err error) bool {
	return errors.Is(err, device.ErrTimeout) || errors.Is(err, device.ErrDisconnected)
}

func notConnected(err error) bool {
	return errors.Is(err, device.ErrNotFound)
}

func notRespondingFor(n module.DeviceName) string {
	return module.NotResponding(n)
}

func deviceReason(n module.DeviceName, err error) (reason string, ok bool) {
	switch {
	case leftOpen(err):
		return "Commander was interrupted while sending a picture.", true
	case errors.Is(err, device.ErrMultiple):
		return "More than one " + productName.Bare() + " is connected. Unplug all but one.", true
	case errors.Is(err, device.ErrNotFound):
		return n.AtStart() + " isn't connected.", true
	case noAnswer(err):
		return notRespondingFor(n), true
	}
	return "", false
}

func (s *Supervisor) reasonFor(n module.DeviceName, err error) string {
	if reason := module.RefusalReason(n, s.judge.Of(err)); reason != "" {
		s.logf("the KB7's error: %s", oneLine(err))
		return reason
	}
	if reason, ok := deviceReason(n, err); ok {
		s.logf("the KB7's error: %s", oneLine(err))
		return reason
	}
	return oneLine(err)
}

var retryGaps = []time.Duration{0, time.Minute, 5 * time.Minute, 15 * time.Minute}

func retryGap(n int) time.Duration {
	return retryGaps[min(n, len(retryGaps)-1)]
}

func (s *Supervisor) retryOwed() {
	if s.off || s.applyDone != nil || s.cur == nil {
		return
	}
	s.smu.Lock()
	st, r := s.state, s.lastRun
	s.smu.Unlock()
	if !st.Owed || st.Rest || st.Phase != Running || r.Profile < 0 || r.Waiting != "" {
		return
	}
	gap := retryGap(s.retries)
	if s.now().Sub(s.triedAt) < gap {
		return
	}
	s.qmu.Lock()
	busy := len(s.queue) > 0
	s.qmu.Unlock()
	if busy {
		return
	}
	if s.retries == 0 {
		s.logf("the KB7 answers again: writing the save it does not have yet")
	} else {
		s.logf("the KB7 answers and the last try began at least %d min ago: writing the save it does not have yet", int(gap.Minutes()))
	}
	s.retries++
	s.triedAt = s.now()
	s.push(opRetry)
}

func (s *Supervisor) State() State {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.reported
}

func (s *Supervisor) resting() bool {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.state.Rest
}

func (s *Supervisor) changed() bool {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.state.Changed
}

func (s *Supervisor) takeCheck() bool {
	if s.compared.Load() {
		return false
	}
	n, err := s.positions(s.dir)
	if err != nil {
		s.logf("cannot tell whether Commander wrote to the keyboard before, so it is compared: %v", err)
		return true
	}
	return n > 0
}

func ledgerPositions(dir string) (int, error) {
	l, _, err := access.LoadLedger(dir)
	if err != nil {
		return 0, err
	}
	return l.Positions(), nil
}

func (s *Supervisor) checked(changed bool) {
	s.compared.Store(true)
	if !changed {
		return
	}
	s.logf("the KB7 no longer has your Commander settings; nothing is written until a choice is made")
	s.update(func(st *State) bool {
		if st.Changed {
			return false
		}
		s.markChanged(st, defaults.ChangedFound)
		return true
	})
}

func (s *Supervisor) status(rs run.Status) {
	s.update(func(st *State) bool {
		s.lastRun = rs
		if st.Phase != Running {
			return false
		}
		if st.Owed && rs.Profile >= 0 && rs.Waiting == "" {
			s.wakeUp()
		}
		back := st.Reloading && rs.Waiting != "keyboard"
		if st.Run == rs && !back {
			return false
		}
		st.Run = rs
		if back {
			st.Reloading = false
		}
		return true
	})
}

func (s *Supervisor) reloadOver() {
	if s.now().Sub(s.reloadAt) < reloadLimit {
		return
	}
	s.update(func(st *State) bool {
		if !st.Reloading {
			return false
		}
		st.Reloading = false
		s.logf("the KB7 is not back %v after the reload", reloadLimit)
		return true
	})
}

func (s *Supervisor) loadConfig() (*layout.Config, error) {
	s.loadMark = s.markOf(s.dir)
	return s.load(s.dir)
}

func (s *Supervisor) reloadWhenFixed() {
	if !s.loadFailed || s.off || s.cur != nil || s.applyDone != nil {
		s.seen = ""
		return
	}
	if st := s.current(); st.Phase != Failed || st.Rest {
		s.seen = ""
		return
	}
	s.qmu.Lock()
	busy := len(s.queue) > 0
	s.qmu.Unlock()
	if busy {
		return
	}
	m := s.markOf(s.dir)
	if m == s.loadMark {
		s.seen = ""
		return
	}
	if m != s.seen {
		s.seen, s.seenAt = m, s.now()
		return
	}
	if s.now().Sub(s.seenAt) < s.settle {
		return
	}
	s.seen = ""
	if _, err := s.loadConfig(); err != nil {
		return
	}
	s.logf("the configuration folder changed and loads again: reloading the configuration")
	s.push(opReload)
	if s.reloaded != nil {
		s.reloaded()
	}
}

const progressGap = 100 * time.Millisecond

func (s *Supervisor) progress(p apply.Progress) {
	s.update(func(st *State) bool {
		if st.Phase != Applying || st.Progress == p {
			return false
		}
		now := s.now()
		if p.Stage == st.Progress.Stage && now.Sub(s.progressAt) < progressGap {
			return false
		}
		s.progressAt = now
		st.Progress = p
		return true
	})
}

func (s *Supervisor) Serve(ctx context.Context) (err error) {
	if !s.served.CompareAndSwap(false, true) {
		return errors.New("supervisor: Serve called twice or after Close")
	}
	defer func() {
		if lerr := s.letGo(); lerr != nil && err == nil {
			err = lerr
		}
	}()
	defer s.endQueue()
	defer s.watchHeld(ctx)()
	defer context.AfterFunc(ctx, func() { defer panics.Log(); s.askEnd() })()
	defer func() {
		s.askEnd()
		s.stopLoop()
		s.update(func(st *State) bool {
			st.Phase, st.Run, st.Reloading = Stopped, noStatus, false
			return true
		})
	}()
	kind, err := defaults.RestKind(s.dir)
	rest := kind != ""
	if err != nil {
		rest, kind = true, ""
		s.restWhy = oneLine(err)
		s.logf("%s", restErrFor(productName, s.restWhy))
	} else if rest {
		s.logf("Commander is not using the KB7 until your Commander settings are restored")
	}
	reason, err := defaults.Changed(s.dir)
	if err != nil {
		s.logf("the changed marker could not be read, so the keyboard counts as changed: %v", err)
		reason = defaults.ChangedFound
	}
	if reason != "" {
		s.logf("the KB7 did not have your Commander settings when Commander last ran (%s); no choice was made yet", reason)
	}
	owed, err := defaults.Owed(s.dir)
	if err != nil {
		s.logf("the owed marker could not be read, so a save counts as owed: %v", err)
		owed = true
	}
	if s.end.whole, err = defaults.Interrupted(s.dir); err != nil {
		s.end.whole = true
	}
	if owed && kind != "" {
		s.logf("the KB7 no longer waits for a save: Commander is not using the KB7")
		if err := defaults.SetOwed(s.dir, false); err != nil {
			s.logf("the owed marker could not be removed: %v", err)
		}
		owed = false
	} else if owed {
		s.logf("the KB7 did not have the last save when Commander last ran: Commander writes it once the KB7 answers")
	}
	s.update(func(st *State) bool {
		st.Rest, st.RestKind = rest, kind
		st.Changed, st.ChangedBy = reason != "", reason
		st.Owed = owed
		return false
	})
	if s.off {
		s.logf("the KB7 is switched off: Commander does not look for it")
		s.set(State{Phase: Off, Run: noStatus})
	} else {
		s.set(State{Phase: Starting, Run: noStatus})
		s.reload(ctx)
	}
	tick := time.NewTicker(s.poll)
	defer tick.Stop()
	for !s.runQueue(ctx) {
		var loopDone <-chan error
		if s.cur != nil {
			loopDone = s.cur.done
		}
		ctxDone := ctx.Done()
		if s.applyDone != nil {
			ctxDone = nil
		}
		asked, late := s.workEnd()
		select {
		case <-asked:
			s.giveTime(ctx)
		case <-late:
			s.timeIsUp()
		case <-ctxDone:
		case <-s.wake:
		case <-tick.C:
			s.takeRequest()
			s.reloadOver()
			s.reloadWhenFixed()
		case err := <-loopDone:
			s.loopEnded(ctx, err)
		case r := <-s.applyDone:
			if _, ok := jobOf(r.op); ok {
				s.defaultsEnded(ctx, r)
			} else {
				s.applyEnded(ctx, r)
			}
		}
		s.retryOwed()
	}
	return nil
}

func (s *Supervisor) runQueue(ctx context.Context) bool {
	if s.end.stuck {
		return true
	}
	for s.applyDone == nil {
		if ctx.Err() != nil || s.end.stuck {
			return true
		}
		q, ok := s.pop()
		if !ok {
			return false
		}
		if q.op == opStop {
			s.logf("stopping")
			return true
		}
		switch q.op {
		case opGiveBack:
			*q.res = s.giveBack()
		case opTakeBack:
			*q.res = s.takeBack()
		default:
			s.carryOut(ctx, q.op)
		}
		if q.done != nil {
			close(q.done)
		}
	}
	return false
}

func (s *Supervisor) carryOut(ctx context.Context, o op) {
	switch o {
	case opSwitchOff:
		s.switchOff()
	case opSwitchOn:
		s.switchOn(ctx)
	case opReload:
		if s.off {
			s.logf("reload: not carried out, the KB7 is switched off")
			return
		}
		s.reload(ctx)
	case opApply, opRetry, opPutProfilesBack, opRestoreDefaults, opKeepAsIs, opSaveAgain, opFactoryReset:
		if why := s.overtaken(o); why != "" {
			s.logf("%s", why)
			return
		}
		if _, ok := jobOf(o); ok {
			s.startDefaults(ctx, o)
		} else {
			s.startApply(ctx, o)
		}
	}
}

func (s *Supervisor) switchOff() bool {
	if s.off {
		return true
	}
	s.logf("switching off the KB7")
	if !s.stopLoop() {
		return false
	}
	s.off = true
	s.loadFailed = false
	s.resume = nil
	s.compared.Store(false)
	s.update(func(*State) bool { s.lastRun = noStatus; return false })
	s.set(State{Phase: Off, Run: noStatus})
	return true
}

func (s *Supervisor) switchOn(ctx context.Context) {
	if !s.off {
		return
	}
	if !s.locks.all() {
		s.logf("switch on the KB7: not carried out, the locks are given back")
		return
	}
	s.logf("switching on the KB7")
	s.off = false
	s.reload(ctx)
}

func (s *Supervisor) overtaken(o op) string {
	if s.off {
		return o.String() + ": not carried out, the KB7 is switched off"
	}
	st := s.current()
	switch o {
	case opKeepAsIs:
		switch {
		case st.Rest:
			return "keep the KB7 as it is: no longer asked for, Commander is not using the KB7 already"
		case !st.Changed:
			return "keep the KB7 as it is: no longer asked for, the KB7 has your Commander settings"
		}
	case opPutProfilesBack:
		if !st.Rest && !st.Changed {
			return "restore Commander settings: no longer asked for, the KB7 has your Commander settings"
		}
	case opRetry:
		switch {
		case st.Rest:
			return "save to the KB7 again: not carried out, Commander is not using the KB7"
		case !st.Owed:
			return "save to the KB7 again: no longer needed, the KB7 has the last save"
		}
	}
	return ""
}

func (s *Supervisor) takeRequest() {
	w, ok, err := request.Take(s.dir)
	if err != nil {
		s.logf("cannot read the request file: %v", err)
		return
	}
	if !ok {
		return
	}
	s.logf("%s requested", w)
	switch w {
	case request.Stop:
		s.push(opStop)
	case request.Reload:
		s.push(opReload)
	}
}

func (s *Supervisor) reload(ctx context.Context) {
	cfg, err := s.loadConfig()
	if err != nil {
		msg := oneLine(err)
		if s.cur != nil {
			s.logf("Could not reload the configuration. The previous one stays: %s", msg)
			s.update(func(st *State) bool {
				st.Err, st.ErrUnplug = asSentences("Could not reload the configuration. Commander is still using the previous one", msg), false
				return true
			})
			return
		}
		s.logf("the configuration cannot be loaded: %s", msg)
		phase := Failed
		if s.resting() {
			phase = Resting
		}
		s.loadFailed = phase == Failed
		s.set(State{Phase: phase, Run: noStatus, Err: msg})
		return
	}
	if s.cur != nil {
		s.logf("reloading the configuration")
	}
	away := s.current().Reloading
	if !s.stopLoop() {
		return
	}
	away = away || s.resume != nil
	if away {
		s.reloadAt = s.now()
	}
	s.start(ctx, cfg, "", false, "", false, away)
}

func (s *Supervisor) start(ctx context.Context, cfg *layout.Config, errMsg string, unplug bool, note string, forDefaults, reloading bool) {
	s.loadFailed = false
	if s.off {
		s.resume = nil
		s.set(State{Phase: Off, Run: noStatus})
		return
	}
	if s.resting() {
		s.resume = nil
		if errMsg == "" {
			errMsg = s.restErr()
		}
		s.set(State{Phase: Resting, Run: noStatus, Err: errMsg, ErrUnplug: unplug, Note: note, Defaults: forDefaults})
		return
	}
	s.set(State{Phase: Running, Run: noStatus, Err: errMsg, ErrUnplug: unplug, Note: note, Defaults: forDefaults, Reloading: reloading})
	s.update(func(*State) bool { s.lastRun = noStatus; return false })
	resume := s.resume
	s.resume = nil
	lctx, cancel := context.WithCancel(ctx)
	cur := &loopRun{cfg: cfg, cancel: cancel, done: make(chan error, 1)}
	s.cur = cur
	go func() { defer panics.Log(); cur.done <- s.loop(lctx, cfg, resume, s.status) }()
}

func (s *Supervisor) loopEnded(ctx context.Context, err error) {
	s.cur.cancel()
	s.cur = nil
	s.loadFailed = false
	s.resume = nil
	if ctx.Err() != nil {
		if err != nil {
			s.logf("the loop ended with an error: %v", err)
		}
		return
	}
	msg := "Commander stopped using " + s.name().InSentence() + " unexpectedly."
	if err != nil {
		msg = oneLine(err)
	}
	s.logf("the loop stopped: %s", msg)
	s.set(State{Phase: Failed, Run: noStatus, Err: msg, ErrUnplug: err != nil && leftOpen(err)})
}

func (s *Supervisor) startApply(ctx context.Context, o op) {
	cfg, err := s.loadConfig()
	if err != nil {
		msg := asSentences("Could not save to "+s.name().InSentence(), oneLine(err))
		s.logf("%s", msg)
		s.update(func(st *State) bool { st.Err, st.ErrUnplug = msg, false; return true })
		return
	}
	if s.resting() {
		if o != opPutProfilesBack {
			s.logf("Commander is not using the KB7: the buttons are not applied")
			s.set(State{Phase: Resting, Run: noStatus, Err: s.restErr(), Note: RestNoteFor(s.name())})
			return
		}
		if err := defaults.SetRest(s.dir, ""); err != nil {
			msg := asSentences("Could not start using "+s.name().InSentence()+" again", oneLine(err))
			s.logf("%s", msg)
			s.update(func(st *State) bool { st.Err, st.ErrUnplug = msg, false; return true })
			return
		}
		s.logf("Commander uses the KB7 again")
		s.restWhy = ""
		s.update(func(st *State) bool { st.Rest, st.RestKind = false, ""; return false })
	}
	if !s.stopLoop() {
		return
	}
	s.triedAt = s.now()
	if o != opRetry {
		s.retries = 0
	}
	full := o == opPutProfilesBack || s.changed() || s.end.whole
	s.applyFrom, s.applyOn, s.applyChosen = apply.NoProfile, apply.NoProfile, apply.NoProfile
	if s.resume != nil {
		if s.resume.Active {
			s.applyFrom = int(s.resume.Profile)
		}
		s.resume.Active = false
	}
	if full {
		s.logf("applying the buttons, every picture again")
	} else {
		s.logf("applying the buttons")
	}
	s.set(State{Phase: Applying, Run: noStatus})
	ch := make(chan applyResult, 1)
	s.applyDone = ch
	s.expectBreak(o)
	wctx := s.startWork(ctx)
	go func() {
		defer panics.Log()
		done := s.held.Doing(o.String())
		summary, err := s.apply(wctx, cfg, full)
		done()
		ch <- applyResult{op: o, cfg: cfg, summary: summary, err: err}
	}()
}

func (s *Supervisor) applyEnded(ctx context.Context, r applyResult) {
	s.applyDone = nil
	s.end.cancel()
	if s.resume != nil && s.applyOn >= 0 {
		s.resume.Known, s.resume.On = true, byte(s.applyOn)
	}
	if s.resume != nil && s.applyChosen >= 0 {
		s.resume.Choose(r.cfg, byte(s.applyChosen))
	}
	errMsg, unplug, unsupported, why := "", false, false, ""
	if r.summary != "" {
		s.logf("apply: %s", r.summary)
	}
	if r.err != nil {
		n := s.name()
		why = s.reasonFor(n, r.err)
		lead := "Could not save to " + n.InSentence()
		if unsupported = s.judge.Of(r.err).Kind == device.Firmware; unsupported {
			lead = "Could not save"
		}
		errMsg, unplug = asSentences(lead, why), leftOpen(r.err)
		s.logf("%s", errMsg)
	}
	if r.err == nil {
		s.retries, s.end.whole = 0, false
	}
	s.update(func(st *State) bool {
		st.Progress = apply.Progress{}
		switch {
		case r.err == nil:
			s.markChanged(st, "")
			s.markOwed(st, false, "the save worked")
		case r.op == opPutProfilesBack:
			s.markChanged(st, defaults.ChangedUnfinished)
		default:
			s.markOwed(st, true, "")
			st.SaveErr, st.NoAnswer, st.NotConnected, st.Unsupported = why, noAnswer(r.err), notConnected(r.err), unsupported
			if r.op == opApply {
				st.SaveFails++
			}
		}
		return false
	})
	s.noBreak()
	if ctx.Err() != nil || s.stopNext() {
		s.update(func(st *State) bool {
			st.Err, st.ErrUnplug, st.Note = errMsg, unplug, r.summary
			return false
		})
		return
	}
	away := s.resume != nil
	if away {
		s.reloadAt = s.now()
	}
	s.start(ctx, r.cfg, errMsg, unplug, r.summary, false, away)
}

func jobOf(o op) (DefaultsJob, bool) {
	switch o {
	case opRestoreDefaults:
		return WriteBack, true
	case opKeepAsIs:
		return Keep, true
	case opSaveAgain:
		return SaveAgain, true
	case opFactoryReset:
		return Reset, true
	}
	return 0, false
}

func (s *Supervisor) startDefaults(ctx context.Context, o op) {
	job, _ := jobOf(o)
	var cfg *layout.Config
	if s.cur != nil {
		cfg = s.cur.cfg
	}
	if !s.stopLoop() {
		return
	}
	prev := s.current()
	s.applyFrom, s.applyOn = apply.NoProfile, apply.NoProfile
	if (job == WriteBack || job == Reset) && s.resume != nil {
		if s.resume.Active {
			s.applyFrom = int(s.resume.Profile)
		}
		s.resume.Active = false
	}
	doubt := job == Keep || (job == WriteBack && prev.Changed)
	s.logf("%s", job)
	s.set(State{Phase: Applying, Run: noStatus, Defaults: true})
	ch := make(chan applyResult, 1)
	s.applyDone = ch
	s.expectBreak(o)
	wctx := s.startWork(ctx)
	go func() {
		defer panics.Log()
		done := s.held.Doing(o.String())
		summary, began, err := s.work(wctx, job, doubt)
		done()
		ch <- applyResult{op: o, cfg: cfg, prev: prev, summary: summary, began: began, err: err}
	}()
}

func (s *Supervisor) current() State {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.state
}

func (s *Supervisor) defaultsEnded(ctx context.Context, r applyResult) {
	s.applyDone = nil
	s.end.cancel()
	job, _ := jobOf(r.op)
	n := s.name()
	if s.resume != nil && s.applyOn >= 0 {
		s.resume.Known, s.resume.On = true, byte(s.applyOn)
	}
	if job == Reset && r.err == nil {
		r.summary = FactoryResetNoteFor(n)
	}
	if r.summary != "" {
		s.logf("default settings: %s", r.summary)
	}
	errMsg, unplug := "", false
	kind := defaults.RestDefaults
	switch job {
	case Keep:
		kind = defaults.RestAsIs
	case Reset:
		kind = defaults.RestFactory
	}
	switch {
	case r.err != nil:
		lead := map[DefaultsJob]string{
			WriteBack: "Could not restore the default settings",
			Keep:      "Could not keep " + n.InSentence() + " as it is",
			SaveAgain: "Could not save the default settings",
			Reset:     "Could not factory reset " + n.InSentence(),
		}[job]
		if job == Reset && r.began {
			s.logf("The factory reset was sent, but the KB7 did not answer afterward: %s", oneLine(r.err))
			errMsg, unplug = "The factory reset was sent, but "+n.InSentence()+" isn't responding.", false
		} else {
			errMsg, unplug = asSentences(lead, s.reasonFor(n, r.err)), leftOpen(r.err)
		}
	case job != SaveAgain:
		if err := defaults.SetRest(s.dir, kind); err != nil {
			r.err = err
			errMsg = asSentences("Could not stop using "+n.InSentence(), oneLine(err))
		} else {
			s.restWhy = ""
		}
	}
	if errMsg != "" {
		s.logf("%s", errMsg)
	}
	s.update(func(st *State) bool {
		st.Progress = apply.Progress{}
		switch {
		case r.err != nil:
			if (job == WriteBack || job == Reset) && r.began {
				s.markChanged(st, defaults.ChangedUnfinished)
			}
		case job != SaveAgain:
			st.Rest, st.RestKind = true, kind
			s.markChanged(st, "")
			s.markOwed(st, false, "Commander is not using the KB7")
		}
		return false
	})
	s.noBreak()
	if ctx.Err() != nil || s.stopNext() {
		s.update(func(st *State) bool {
			st.Err, st.ErrUnplug, st.Note, st.Defaults = errMsg, unplug, r.summary, true
			return false
		})
		return
	}
	if r.cfg != nil || s.resting() {
		s.start(ctx, r.cfg, errMsg, unplug, r.summary, true, false)
		return
	}
	if errMsg == "" {
		errMsg, unplug = r.prev.Err, r.prev.ErrUnplug
	}
	s.set(State{Phase: r.prev.Phase, Run: noStatus, Err: errMsg, ErrUnplug: unplug, Note: r.summary, Defaults: true})
}

func (s *Supervisor) restErr() string {
	if s.restWhy == "" {
		return ""
	}
	return restErrFor(s.name(), s.restWhy)
}

func restErrFor(n module.DeviceName, why string) string {
	return asSentences("Could not check whether Commander should use "+n.InSentence()+", so Commander is not using it", why)
}

func leftOpen(err error) bool {
	return errors.Is(err, keyboard.ErrUploadLeftOpen)
}

func asSentences(lead, reason string) string {
	return sentence.Join(lead, reason)
}

func oneLine(err error) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(apply.ForUser(err), "\n", "; ")), " ")
}

func (s *Supervisor) runLoop(exec *action.Executor, signals func() map[string]bool, sw *gameswitch.Switch) func(context.Context, *layout.Config, *run.Resume, func(run.Status)) error {
	if sw == nil {
		sw = gameswitch.New(gameswitch.LeadNone)
	}
	return func(ctx context.Context, cfg *layout.Config, resume *run.Resume, status func(run.Status)) error {
		deps := run.Deps{
			Open: func() (run.Keyboard, error) {
				kb, err := access.OpenKeyboardTraced(s.trace, "run")
				if err != nil {
					return nil, err
				}
				return notedKeyboard{kb, s.held}, nil
			},
			Running:  procs.Running,
			Exec:     exec,
			Logf:     s.logf,
			Status:   status,
			Resume:   resume,
			Audio:    s.audio,
			Trace:    s.trace,
			Judge:    s.judge,
			LockHeld: keys.LockHeld,
			Check:    s.takeCheck(),
			Checked:  s.checked,
			Signals:  signals,
			Switch:   sw,
		}
		stacks := map[byte]*light.Stack{}
		for _, p := range cfg.Profiles {
			if p.Light != nil {
				stacks[p.Number] = p.Light
			}
		}
		if len(stacks) > 0 {
			deps.Light = light.NewEngine(stacks, time.Now())
			keyCtx, endKeys := context.WithCancel(ctx)
			s.held.Reading(true)
			ch, err := keys.Listen(keyCtx, s.held.Key)
			if err != nil {
				endKeys()
				s.held.Reading(false)
				deps.Logf("ripple and key toggles are off: %v", err)
			} else {
				deps.Keys = ch
				defer s.held.Reading(false)
				defer stopKeys(endKeys, ch, s.logf)
			}
		}
		return run.Run(ctx, cfg, deps)
	}
}

const keyStopWait = 2 * time.Second

func stopKeys(end context.CancelFunc, ch <-chan keys.Event, logf func(string, ...any)) {
	end()
	timeout := time.After(keyStopWait)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-timeout:
			logf("the key reader did not stop within %v", keyStopWait)
			return
		}
	}
}

func (s *Supervisor) applyButtons(ctx context.Context, cfg *layout.Config, full bool) (string, error) {
	if err := access.RefuseWhileSwarm("save to " + s.name().InSentence()); err != nil {
		return "", err
	}
	l, save, err := access.LoadLedger(cfg.Dir)
	if err != nil {
		return "", err
	}
	kb, err := access.OpenKeyboardTraced(s.trace, "apply")
	if err != nil {
		return "", err
	}
	defer kb.Close()
	saved, err := access.SaveDefaults(kb, l, cfg.Dir, s.version)
	if err != nil {
		return "", err
	}
	if saved != "" {
		s.logf("%s", saved)
	}
	rep, err := apply.ApplyOn(ctx, kb, cfg, l, full, access.ProgramRunning, save, s.applyFrom)
	s.applyOn, s.applyChosen = rep.On, rep.Chosen
	err = access.SaveAfter(err, save, access.ErrApplyStopped)
	for _, p := range rep.Lighting {
		s.logf("stored lighting written: profile %d", p)
	}
	for _, r := range rep.Renamed {
		s.logf("profile %d renamed to %s", r.Profile, r.Name)
	}
	for _, n := range rep.Notes {
		s.logf("note: %s", n)
	}
	return summary(rep), err
}

func summary(rep apply.Report) string {
	count := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	parts := []string{
		count(len(rep.Uploaded), "picture", "pictures") + " sent",
		fmt.Sprintf("%d unchanged", len(rep.Skipped)),
	}
	if n := len(rep.Restored); n > 0 {
		parts = append(parts, count(n, "original button", "original buttons")+" restored")
	}
	if n := len(rep.Notes); n > 0 {
		parts = append(parts, count(n, "note", "notes")+" in the log")
	}
	return strings.Join(parts, ", ") + "."
}

var errDefaultsStopped = errors.New("stopped between two profiles; the ledger is saved")

func (s *Supervisor) defaultsWork(ctx context.Context, job DefaultsJob, doubt bool) (string, bool, error) {
	n := s.name()
	what := map[DefaultsJob]string{
		WriteBack: "restore the default settings",
		Keep:      "keep " + n.InSentence() + " as it is",
		SaveAgain: "save the default settings",
		Reset:     "factory reset " + n.InSentence(),
	}[job]
	if err := access.RefuseWhileSwarm(what); err != nil {
		return "", false, err
	}
	version := s.version
	if version == "" {
		version = "dev"
	}
	info := defaults.Info{Taken: time.Now(), Version: version}
	switch job {
	case WriteBack:
		l, save, err := access.LoadLedger(s.dir)
		if err != nil {
			return "", false, err
		}
		kb, err := access.OpenKeyboardTraced(s.trace, "defaults")
		if err != nil {
			return "", false, err
		}
		defer kb.Close()
		rep, err := apply.RestoreDefaults(ctx, kb, l, save, s.dir, info, doubt, s.applyFrom)
		s.applyOn = rep.On
		err = access.SaveAfter(err, save, errDefaultsStopped)
		for _, p := range rep.Written {
			s.logf("default settings restored: profile %d", p)
		}
		for _, p := range rep.Kept {
			s.logf("default settings already on the KB7: profile %d", p)
		}
		for _, n := range rep.Notes {
			s.logf("note: %s", n)
		}
		if err != nil {
			return "", rep.Began, err
		}
		return defaultsSummary(rep, n), rep.Began, nil
	case Keep:
		l, save, err := access.LoadLedger(s.dir)
		if err != nil {
			return "", false, err
		}
		read := func() (*defaults.Snapshot, error) {
			kb, err := access.OpenKeyboardTraced(s.trace, "defaults")
			if err != nil {
				return nil, err
			}
			defer kb.Close()
			return apply.ReadDefaults(kb)
		}
		taken, err := apply.KeepAsIs(l, s.dir, info, read)
		if err != nil {
			return "", false, err
		}
		if taken {
			s.logf("%s", savedLine(s.dir, productName))
		}
		if err := save(); err != nil {
			return "", false, fmt.Errorf("saving the ledger: %w", err)
		}
		return n.AtStart() + " stays as it is.", false, nil
	case SaveAgain:
		kb, err := access.OpenKeyboardTraced(s.trace, "defaults")
		if err != nil {
			return "", false, err
		}
		defer kb.Close()
		kept, err := apply.SaveDefaultsAgain(kb, s.dir, info)
		if err != nil {
			return "", false, err
		}
		if kept != "" {
			s.logf("the default settings saved before are kept in %s", kept)
		}
		return savedLine(s.dir, n), false, nil
	case Reset:
		l, save, err := access.LoadLedger(s.dir)
		if err != nil {
			return "", false, err
		}
		kb, err := access.OpenKeyboardTraced(s.trace, "factory reset")
		if err != nil {
			return "", false, err
		}
		defer kb.Close()
		rep, err := apply.FactoryReset(ctx, kb, l, save)
		for _, n := range rep.Notes {
			s.logf("note: %s", n)
		}
		if err != nil {
			return "", rep.Began, err
		}
		return FactoryResetNoteFor(n), rep.Began, nil
	}
	return "", false, fmt.Errorf("unknown work for the defaults: %d", int(job))
}

func savedLine(dir string, n module.DeviceName) string {
	if info, err := defaults.ReadInfo(dir); err == nil && info.Kind == defaults.KindFactory {
		return access.DefaultsSavedFactory
	}
	return access.DefaultsSavedFoundOf(n.InSentence())
}

func defaultsSummary(rep apply.Report, n module.DeviceName) string {
	if len(rep.Written)+len(rep.Kept) == 0 {
		return "Commander hasn't changed " + n.InSentence() + " yet, so it saved the current settings as the default settings."
	}
	out := n.AtStart() + " has been restored to its default settings."
	switch n := len(rep.Notes); {
	case n == 1:
		out += " 1 note is in the log."
	case n > 1:
		out += fmt.Sprintf(" %d notes are in the log.", n)
	}
	return out
}
