// SPDX-License-Identifier: GPL-2.0-or-later

// Package supervisor runs the loop of package run for one configuration
// folder so that it can be stopped, reloaded and set aside while the buttons
// are applied, and so that an error leaves it waiting for a reload instead of
// ending it.
//
// While the folder is at rest (defaults/rest exists, see package defaults) no
// loop is started and nothing is applied, so nothing opens the keyboard; the
// requests are still carried out as far as they need no keyboard.
//
// A Supervisor holds the per-user lock and the folder's run lock from New
// until Serve returns. Requests come from its methods (Reload, Apply, Stop,
// and RestoreDefaults, PutProfilesBack, KeepAsIs and SaveDefaultsAgain for
// the defaults of the keyboard) and from the request file in the folder,
// which Serve looks for at every poll; Serve carries them out one at a time,
// in order. The loop runs on its
// own goroutine with a context of its own, so that a stop or a reload ends it
// the way Ctrl+C ends kb7screen run: held keys released, stored lighting
// sent, keyboard closed.
//
// A loop started again in the same process (a reload, after an Apply) keeps
// the profile the previous one left the keyboard on, also one chosen on the
// keyboard by hand, unless a program of switch_when_running wants another
// (see run.Resume). After a disconnect, while the keyboard did not answer or
// after the loop ended by itself, nothing is kept.
//
// The real loop compares the keyboard with the layout at the first connect
// after the supervisor was made, unless Commander never applied anything from
// the folder, and after Swarm II has closed. A keyboard
// that no longer holds the layout sets State.Changed and nothing else: what
// is done about it is for the player to ask. Changed is kept in the folder
// (defaults/changed), so it is set again after a restart.
//
// A request is looked at when Serve comes to carry it out, not when it was
// asked: keeping the keyboard as it is, and putting the layout back while
// Commander is on, are dropped when the notice they answer is gone by then.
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
	"github.com/Bananenbaas/commander/screen/internal/keys"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/request"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

// Phase is what the supervisor is doing.
type Phase int

// The phases.
const (
	// Starting: Serve has begun and loads the configuration.
	Starting Phase = iota
	// Running: the loop runs.
	Running
	// Applying: the loop is stopped while the buttons are applied, or while
	// the defaults are restored or read.
	Applying
	// Failed: no loop runs, because the configuration could not be loaded
	// or the loop ended with an error. Reload tries again.
	Failed
	// Stopped: Serve is done.
	Stopped
	// Resting: no loop runs, because Commander is at rest for this
	// keyboard: its defaults were restored, or it was kept as it is, and
	// nothing opens it until the Commander profiles are put back.
	Resting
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
	}
	return fmt.Sprintf("phase %d", int(p))
}

// State is reported to Options.OnState whenever it changes.
type State struct {
	Phase Phase
	// Run is the loop's last status; it means something only while
	// Running. Before the loop reports, and in the other phases, it is
	// {Profile: -1}.
	Run run.Status
	// Err is the last thing that went wrong, as one line for the user: the
	// load or loop error behind Failed, a reload that failed while the old
	// configuration keeps running, or an Apply or work for the defaults
	// that was refused or failed. It is cleared by a successful start,
	// reload or Apply.
	Err string
	// Note is the outcome of an Apply, such as "3 pictures sent, 9
	// unchanged.", or of work for the defaults. It is set only in the one
	// State reported when that work has finished.
	Note string
	// Rest is set while defaults/rest exists in the folder: Commander
	// leaves the keyboard alone. It is also set when that marker could not
	// be read, with Err saying so.
	Rest bool
	// RestKind says how the rest began: defaults.RestDefaults (the defaults
	// were restored), defaults.RestAsIs (the keyboard was kept as it is) or
	// defaults.RestFactory (the keyboard was factory reset); "" while not at
	// rest, and when the marker could not be read.
	RestKind string
	// Changed is set while the keyboard does not hold Commander's layout,
	// until the player has chosen what to do. It is kept in the folder, so
	// it survives a restart.
	Changed bool
	// ChangedBy says why Changed is set: defaults.ChangedFound (the
	// comparison found the keyboard changed) or defaults.ChangedUnfinished
	// (restoring the defaults or putting the profiles back did not finish,
	// or the keyboard did not answer after a factory reset); "" while
	// Changed is not set.
	ChangedBy string
	// Defaults is set on what work for the defaults reports: its Applying
	// state, and the one State with its outcome (Note or Err). It tells
	// that work apart from an Apply.
	Defaults bool
	// Progress is how far an Apply, or restoring the defaults, is on the
	// keyboard, as the work last reported it; the zero value when there is
	// nothing to tell. It is set only while Applying.
	Progress apply.Progress
	// Redraw is set while Applying sends the pictures of buttons that show
	// plugin values again (see Supervisor.Redraw): nobody asked for that
	// work, and it ends without a Note.
	Redraw bool
}

// RestNote is State.Note after an Apply asked while at rest: nothing was
// applied. It does not say "saved": an Apply asked from the tray saved
// nothing.
const RestNote = "Commander is not using the KB7. Nothing goes to it until you restore your Commander settings."

// FactoryResetNote is State.Note after a factory reset that worked.
const FactoryResetNote = "The KB7 is on factory settings"

// DefaultsJob is keyboard work for the defaults that the loop is stopped for.
type DefaultsJob int

// The jobs.
const (
	// WriteBack restores the defaults: it writes them to the keyboard.
	WriteBack DefaultsJob = iota
	// Keep keeps the keyboard as it is: it is read only when there are no
	// defaults yet, and Commander no longer counts on what it wrote.
	Keep
	// SaveAgain saves the keyboard as it is now as the defaults.
	SaveAgain
	// Reset sends the keyboard's own factory reset, which the player asked
	// for, and empties the ledger. It is no step of any other job.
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

// Options configure a Supervisor. The zero value works: the real loop, load,
// apply and defaults, and a poll of 2 s.
type Options struct {
	// Logf reports what happens; nil discards it. It is called from more
	// than one goroutine, also concurrently.
	Logf func(format string, args ...any)
	// OnState is called with every change of the State, from Serve's
	// goroutine or the loop's; the calls never overlap and come in order.
	// It must return soon and must not wait for Serve to return: a user
	// interface should hand the State to its own thread without waiting.
	// Nil: no reports.
	OnState func(State)
	// Load loads the configuration folder (layout.Load when nil).
	Load func(dir string) (*layout.Config, error)
	// Loop runs the loop until ctx ends, reporting its status (when nil:
	// run.Run, with a keystroke injector and program launcher made once in
	// New, and the lighting engine and key reader made anew for every
	// start). resume is the profile the previous loop left the keyboard on,
	// nil when there is none (see run.Resume).
	Loop func(ctx context.Context, cfg *layout.Config, resume *run.Resume, status func(run.Status)) error
	// Apply applies the buttons of cfg and returns a one-line summary (when
	// nil: refuse while Swarm II runs, open the keyboard, run apply.Apply
	// with the folder's ledger and save it). With full every picture is
	// sent again, also one the ledger says is in its slot. It stops between
	// two pictures once ctx ends, never during one. Its ctx carries a
	// reporter (apply.WithProgress): what it is told becomes State.Progress.
	Apply func(ctx context.Context, cfg *layout.Config, full bool) (string, error)
	// Defaults does job and returns a one-line summary (nil: the real one,
	// which refuses while Swarm II runs). began says that a table was sent
	// to the keyboard, also when the work failed after that: the keyboard
	// may then hold part of the defaults. Only WriteBack writes tables.
	// For Reset began says that the factory reset was sent, and its summary
	// is not used: the note is FactoryResetNote.
	// doubt: the record of the picture slots is not trusted. Going to rest
	// afterwards is the supervisor's. It stops between two profiles once ctx
	// ends, never within one. Its ctx carries a reporter, as that of Apply.
	Defaults func(ctx context.Context, job DefaultsJob, doubt bool) (summary string, began bool, err error)
	// Positions says how many positions the ledger of dir holds (nil: the
	// ledger in the folder is loaded). None means that Commander never
	// applied anything from the folder, so the keyboard holds no layout of
	// Commander's to compare it with.
	Positions func(dir string) (int, error)
	// Poll is the time between two looks for a request file (2 s when zero
	// or less).
	Poll time.Duration
	// Version is the Commander version, for defaults.toml ("dev" when
	// empty).
	Version string
	// Fill returns a loaded configuration with the buttons that show plugin
	// values as they are to be drawn now (plugin.Manager.FillConfig),
	// without changing it. Nil: no plugins; Redraw does nothing.
	Fill func(*layout.Config) *layout.Config
	// Plugin carries out a Plugin action step of the real loop's executor
	// (action.Executor.Plugin); Signals and Pressed go to the real loop as
	// run.Deps.Signals and run.Deps.Pressed. Each may be nil.
	Plugin  func(plugin, action string) error
	Signals func() map[string]bool
	Pressed func(v layout.PluginValue, button string, down bool)
}

// RedrawGap is the least time between two starts of the work Redraw asks
// for: a button's picture goes to the KB7 at most once a second.
const RedrawGap = time.Second

const defaultPoll = 2 * time.Second

// acquireUser takes the per-user lock; tests replace it.
var acquireUser = runlock.AcquireUser

// openAudio starts following the Windows audio; tests replace it.
var openAudio = func(logf func(string, ...any)) (run.Audio, io.Closer, error) {
	w, err := audio.New(logf)
	if err != nil {
		// Never wrap a nil *audio.Windows in the interface.
		return nil, nil, err
	}
	return w, w, nil
}

// noStatus is State.Run while no loop has reported.
var noStatus = run.Status{Profile: -1}

// op is a request queued for Serve.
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
	opRedraw
)

// loopRun is a running loop.
type loopRun struct {
	cfg    *layout.Config // the configuration it runs, filled (Options.Fill)
	raw    *layout.Config // the configuration as loaded
	cancel context.CancelFunc
	done   chan error // receives the loop's result
}

// applyResult is what an Apply, or work for the defaults, gives back from
// its goroutine.
type applyResult struct {
	op op // the request that was carried out
	// cfg is the configuration to start the loop with afterwards, as
	// loaded, and shown that configuration filled as it was applied. After
	// work for the defaults they are those of the loop that was stopped for
	// it, nil when none ran.
	cfg     *layout.Config
	shown   *layout.Config
	prev    State // the state before work for the defaults began
	summary string
	err     error
	// began says that work for the defaults sent a table to the keyboard,
	// or the factory reset.
	began bool
}

// Supervisor runs the loop for one configuration folder. Create it with New
// and call Serve once.
type Supervisor struct {
	dir     string
	logf    func(string, ...any)
	onState func(State)
	load    func(string) (*layout.Config, error)
	loop    func(context.Context, *layout.Config, *run.Resume, func(run.Status)) error
	apply   func(context.Context, *layout.Config, bool) (string, error)
	work    func(context.Context, DefaultsJob, bool) (string, bool, error)
	// positions says how many positions the ledger of a folder holds.
	positions func(string) (int, error)
	poll      time.Duration
	version   string       // the Commander version, for defaults.toml
	release   func() error // gives back what New took
	// audio is the computer's sound for the volume mixer, made once in New
	// and kept across reloads and applies; nil: no mixer.
	audio run.Audio
	// trace keeps the keyboard's recent calls across loops and applies, for
	// the log when the keyboard stops answering.
	trace  *device.Trace
	served atomic.Bool

	qmu   sync.Mutex
	queue []op
	wake  chan struct{} // signalled when queue grows

	smu      sync.Mutex
	state    State
	reported State      // the state as last given to OnState, its Note included
	lastRun  run.Status // the last status of the loop that runs or ran last

	// compared is set once a loop has reported a comparison of the keyboard
	// with the layout (checked); until then every new loop is asked for one
	// at its first connect (takeCheck).
	compared atomic.Bool

	// resume is the profile the next loop is to keep, nil: none, and
	// resumeName its name. Used by Serve's goroutine only.
	resume     *run.Resume
	resumeName string

	// restErr says that the rest marker could not be read, as a line for
	// State.Err; "" when it could. Commander then rests without knowing
	// whether it was asked to, and says so in every Resting state. Used by
	// Serve's goroutine only.
	restErr string

	// Used by Serve's goroutine only.
	cur       *loopRun         // nil while no loop runs
	applyDone chan applyResult // non-nil while an Apply or work for the defaults runs

	// now is the clock of the progress reports (time.Now; tests replace it)
	// and progressAt the time of the last one that became a state, guarded
	// by smu.
	now        func() time.Time
	progressAt time.Time

	// applyFrom is the profile the keyboard was on when the Apply began and
	// applyOn the one the Apply left it on, apply.NoProfile: not known. Set
	// by Serve's goroutine before the Apply starts; applyOn is then written
	// by the Apply's goroutine and read once its result has arrived. Work
	// for the defaults uses them in the same way.
	applyFrom, applyOn int

	// Plugins. fill is Options.Fill. applied is the filled configuration
	// last given to an Apply in this process, nil before one; redrawAt
	// when the last redraw began. Used by Serve's goroutine only.
	fill     func(*layout.Config) *layout.Config
	applied  *layout.Config
	redrawAt time.Time
	// redrawQueued: an opRedraw waits in the queue; redrawTimed: a timer
	// will ask for one; redrawOwed: one was dropped while the KB7 was not
	// in use, and is asked for once the loop reports it is.
	redrawQueued, redrawTimed, redrawOwed atomic.Bool
}

// Audio returns the computer's sound that the volume mixer follows, or nil
// when there is no mixer (no Windows audio, or the loop was supplied).
func (s *Supervisor) Audio() run.Audio { return s.audio }

// New takes the per-user lock, then the run lock of dir, and removes a
// request file left in dir (by a crash: nothing could take it while the lock
// was free). A lock held by another process gives an error wrapping
// runlock.ErrUserHeld (a loop runs for another folder) or runlock.ErrHeld (a
// loop runs for dir). The locks are kept until Serve returns, or Close is
// called instead of Serve.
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
	releaseUser, err := acquireUser()
	if errors.Is(err, runlock.ErrUserHeld) {
		if held, herr := runlock.Held(abs); herr == nil && held {
			return nil, fmt.Errorf("Commander or kb7screen run is already running for this folder: %w", runlock.ErrHeld)
		}
		return nil, fmt.Errorf("Commander or kb7screen run is already running for another folder: %w", err)
	}
	if err != nil {
		return nil, err
	}
	releaseDir, err := runlock.Acquire(abs)
	if err != nil {
		releaseUser()
		if errors.Is(err, runlock.ErrHeld) {
			return nil, fmt.Errorf("Commander or kb7screen run is already running for this folder: %w", err)
		}
		return nil, err
	}
	release := func() error { return errors.Join(releaseDir(), releaseUser()) }
	if err := request.Clear(abs); err != nil {
		release()
		return nil, fmt.Errorf("removing a stale request: %w", err)
	}

	s := &Supervisor{
		dir:       abs,
		logf:      o.Logf,
		onState:   o.OnState,
		load:      o.Load,
		loop:      o.Loop,
		apply:     o.Apply,
		work:      o.Defaults,
		positions: o.Positions,
		poll:      o.Poll,
		version:   o.Version,
		fill:      o.Fill,
		wake:      make(chan struct{}, 1),
		state:     State{Phase: Starting, Run: noStatus},
		now:       time.Now,
	}
	s.reported = s.state
	if s.logf == nil {
		s.logf = func(string, ...any) {}
	}
	s.trace = device.NewTrace(s.logf)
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
		inj, err := action.NewInjector()
		if err != nil {
			release()
			return nil, err
		}
		if cl, ok := inj.(io.Closer); ok {
			locks := release
			release = func() error { return errors.Join(cl.Close(), locks()) }
		}
		if a, cl, err := openAudio(s.logf); err != nil {
			if !errors.Is(err, audio.ErrUnsupported) { // off Windows there is no mixer to miss
				s.logf("the volume mixer is off: %v", err)
			}
		} else {
			s.audio = a
			locks := release
			release = func() error { return errors.Join(cl.Close(), locks()) }
		}
		s.loop = s.runLoop(&action.Executor{In: inj, L: action.NewLauncher(), Sleep: time.Sleep, Plugin: o.Plugin}, o.Signals, o.Pressed)
	}
	var once sync.Once
	var releaseErr error
	s.release = func() error {
		once.Do(func() { releaseErr = release() })
		return releaseErr
	}
	return s, nil
}

// Close gives back the locks and what else New took, when Serve was never
// called; Serve may not be called after it. While or after Serve runs it does
// nothing: Serve gives them back when it returns.
func (s *Supervisor) Close() error {
	if !s.served.CompareAndSwap(false, true) {
		return nil
	}
	return s.release()
}

// Dir returns the configuration folder, absolute.
func (s *Supervisor) Dir() string { return s.dir }

// Reload asks Serve to load the configuration again and, when that works,
// to restart the loop with it. When it fails, a running loop keeps running.
func (s *Supervisor) Reload() { s.push(opReload) }

// Apply asks Serve to load the configuration, stop the loop, apply the
// buttons and start the loop again with that configuration, also when the
// apply was refused or failed; not when the next request is a stop. Requests
// made meanwhile wait for it. While State.Changed is set every picture is
// sent again, and an apply that works ends Changed. At rest nothing is
// applied: the state then carries RestNote.
func (s *Supervisor) Apply() { s.push(opApply) }

// RestoreDefaults asks Serve to stop the loop and write the defaults to the
// keyboard. When that works Commander goes to rest: no loop is started, now
// or after a restart, until PutProfilesBack. When it fails after a table was
// sent the keyboard may hold part of the defaults: State.Changed is set with
// ChangedBy unfinished. Err says why it failed, and the loop starts again
// unless Commander was at rest already. It can be asked again, also at rest;
// the defaults are written whole each time.
func (s *Supervisor) RestoreDefaults() { s.push(opRestoreDefaults) }

// PutProfilesBack asks Serve to end the rest and apply the whole
// configuration, every picture sent again; the loop starts afterwards, as
// after any Apply. A configuration that does not load is reported and the
// rest stays. The rest is ended before the apply: an apply that fails leaves
// Commander using the keyboard with State.Changed set and ChangedBy
// unfinished, which is kept in the folder, so the player is asked again
// after a restart too.
//
// Not at rest it puts the layout back after the keyboard was found changed:
// an Apply that sends every picture again. It is carried out only while
// State.Changed is still set when Serve comes to it, and dropped otherwise:
// a second request for the same notice must not apply everything twice.
// kb7screen apply --full is the way to send every picture without a notice.
func (s *Supervisor) PutProfilesBack() { s.push(opPutProfilesBack) }

// KeepAsIs asks Serve to stop the loop and go to rest without writing to the
// keyboard: what it holds now stays, and becomes the defaults when there is
// none yet. When that fails nothing changes and the loop starts again.
//
// It answers the notice of a changed keyboard, and empties the ledger: it is
// carried out only while State.Changed is set and Commander is not at rest
// when Serve comes to it, and dropped otherwise.
func (s *Supervisor) KeepAsIs() { s.push(opKeepAsIs) }

// SaveDefaultsAgain asks Serve to stop the loop and save the keyboard as it
// is now as the defaults. Afterwards Commander is at rest or running as it
// was before.
func (s *Supervisor) SaveDefaultsAgain() { s.push(opSaveAgain) }

// FactoryReset asks Serve to stop the loop and send the keyboard's own
// factory reset, which erases everything stored on it. It is for the
// player's explicit request only: nothing in Commander asks for it by
// itself. When it worked Commander goes to rest, with RestKind
// defaults.RestFactory, Changed ends and the note is FactoryResetNote; the
// rest ends by PutProfilesBack, as any other. When it failed before the
// reset was sent nothing changes: Err says why, and the loop starts again
// unless Commander was at rest. When it failed after the reset was sent,
// what the keyboard holds is not known: State.Changed is set with ChangedBy
// unfinished, and Err says that the reset was sent.
func (s *Supervisor) FactoryReset() { s.push(opFactoryReset) }

// Stop asks Serve to stop the loop and return.
func (s *Supervisor) Stop() { s.push(opStop) }

// Redraw asks Serve to send again the KB7 pictures of the buttons that show
// plugin values, after a value changed. It is the Apply that a save of a
// picture asks for, with the configuration filled anew (Options.Fill): the
// loop stops, only the pictures that changed are sent, and the loop starts
// again. It is carried out only while the loop runs with the KB7 in use,
// not at rest and not while the KB7 was found changed, when the filled
// pictures differ from those last applied, and at most once per RedrawGap;
// asked sooner, it waits for the rest of the gap. Asked while the KB7 is
// not in use, it is done once the loop reports the KB7 in use again. It
// sets State.Redraw while it works and leaves no Note; a failure is only
// logged. Without Options.Fill it does nothing. Asking many times while one
// waits is asking once.
func (s *Supervisor) Redraw() {
	if s.fill != nil && s.redrawQueued.CompareAndSwap(false, true) {
		s.push(opRedraw)
	}
}

func (s *Supervisor) push(o op) {
	s.qmu.Lock()
	s.queue = append(s.queue, o)
	s.qmu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// stopNext reports whether the next queued request is a stop.
func (s *Supervisor) stopNext() bool {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	return len(s.queue) > 0 && s.queue[0] == opStop
}

func (s *Supervisor) pop() (op, bool) {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	if len(s.queue) == 0 {
		return 0, false
	}
	o := s.queue[0]
	s.queue = s.queue[1:]
	return o, true
}

// update changes the state with fn and reports it when fn returns true.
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
		// The outcome of work for the defaults is reported once, as Note is.
		s.state.Defaults = false
	}
}

// set replaces the state and reports it. Rest and Changed, with how the rest
// began and why the keyboard changed, are not part of what is replaced: they
// stay as they are, so that every state reported carries them.
func (s *Supervisor) set(st State) {
	s.update(func(p *State) bool {
		st.Rest, st.RestKind = p.Rest, p.RestKind
		st.Changed, st.ChangedBy = p.Changed, p.ChangedBy
		*p = st
		return true
	})
}

// markChanged sets State.Changed with reason, or ends it when reason is
// empty, and writes that through to the changed marker in the folder, so
// that the notice is up again after a restart. It must be called from the
// function given to update. A marker that cannot be written is logged: the
// state is then right until Commander restarts.
func (s *Supervisor) markChanged(st *State, reason string) {
	if st.Changed == (reason != "") && st.ChangedBy == reason {
		return
	}
	st.Changed, st.ChangedBy = reason != "", reason
	if err := defaults.SetChanged(s.dir, reason); err != nil {
		s.logf("the changed marker could not be written, so a restart forgets it: %v", err)
	}
}

// State returns the state as last reported to Options.OnState, its Note
// included; before Serve that is Starting.
func (s *Supervisor) State() State {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.reported
}

// resting reports whether Commander is at rest for this keyboard.
func (s *Supervisor) resting() bool {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.state.Rest
}

// changed reports whether the keyboard was found not to hold Commander's
// layout and the player has not chosen yet.
func (s *Supervisor) changed() bool {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.state.Changed
}

// takeCheck reports whether the loop about to start must compare the
// keyboard with the layout at its first connect: true until a comparison
// has been reported in this process. So the first connect after Commander
// starts is compared also when the loop was restarted before the keyboard
// was ever connected.
//
// It is false while the ledger of the folder holds no position: Commander
// never applied anything from it, so there is no layout of Commander's on
// the keyboard that could have been lost, and a notice about it would be
// wrong. The ledger is looked at for every loop, so the comparison comes
// once the first apply has been done. A ledger that cannot be loaded says
// nothing about the keyboard, which is compared then.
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

// ledgerPositions is the real Options.Positions: the number of positions in
// the ledger of the configuration folder dir.
func ledgerPositions(dir string) (int, error) {
	l, _, err := access.LoadLedger(dir)
	if err != nil {
		return 0, err
	}
	return l.Positions(), nil
}

// checked takes the outcome of a comparison by the loop, at the first connect
// or after Swarm II has closed. A keyboard that no longer holds the layout
// sets State.Changed, with ChangedBy found, which stays through reloads and
// restarts of the loop and of Commander until the player has chosen: an
// apply that works, restoring the defaults, or keeping the keyboard as it
// is. Nothing is written here or because of it. A comparison that found no
// difference changes nothing: it does not end a notice that is up. It is
// called from the loop's goroutine.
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

// status takes a status report of the loop.
func (s *Supervisor) status(rs run.Status) {
	if rs.Waiting == "" && rs.Profile >= 0 && s.redrawOwed.CompareAndSwap(true, false) {
		s.Redraw()
	}
	s.update(func(st *State) bool {
		s.lastRun = rs
		if st.Phase != Running || st.Run == rs {
			return false
		}
		st.Run = rs
		return true
	})
}

// progressGap is the least time between two states that differ only in how
// far a stage of the work on the keyboard is: about ten a second.
const progressGap = 100 * time.Millisecond

// progress takes a progress report of an Apply or of work for the defaults
// and makes it a state. It is called from the goroutine that does the work,
// between two keyboard calls, and returns as soon as OnState has. A report
// within progressGap of the last one is dropped unless the stage changed;
// the next one that gets through carries the count on. Outside Applying it
// changes nothing.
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

// Serve loads the configuration, starts the loop and carries out the
// requests until ctx ends, Stop is called or a stop request file arrives.
// A running Apply, and work for the defaults, is waited for in every case;
// once ctx ends, an Apply stops after the current picture and the defaults
// after the current profile. Serve then stops the loop, reports Stopped,
// gives the locks back and returns nil, or the error of giving them back.
// The loop is
// stopped and the locks given back also when Serve panics. It may be called
// once, and not after Close.
func (s *Supervisor) Serve(ctx context.Context) (err error) {
	if !s.served.CompareAndSwap(false, true) {
		return errors.New("supervisor: Serve called twice or after Close")
	}
	defer func() {
		if rerr := s.release(); rerr != nil && err == nil {
			err = fmt.Errorf("giving back the locks: %w", rerr)
		}
	}()
	defer func() {
		s.stopLoop()
		s.update(func(st *State) bool {
			st.Phase, st.Run = Stopped, noStatus
			return true
		})
	}()
	kind, err := defaults.RestKind(s.dir)
	rest := kind != ""
	if err != nil {
		// At rest then: the marker may say that the player wants the
		// keyboard left alone, and nothing may be written without asking.
		rest, kind = true, ""
		s.restErr = "Commander cannot tell whether it may use the KB7: " + oneLine(err) + "; it does not use the KB7"
		s.logf("%s", s.restErr)
	} else if rest {
		s.logf("Commander is not using the KB7 until your Commander settings are restored")
	}
	reason, err := defaults.Changed(s.dir)
	if err != nil {
		// A marker that is there says the keyboard changed, whatever it holds.
		s.logf("the changed marker could not be read, so the keyboard counts as changed: %v", err)
		reason = defaults.ChangedFound
	}
	if reason != "" {
		s.logf("the KB7 did not have your Commander settings when Commander last ran (%s); no choice was made yet", reason)
	}
	s.update(func(st *State) bool {
		st.Rest, st.RestKind = rest, kind
		st.Changed, st.ChangedBy = reason != "", reason
		return false
	})
	s.set(State{Phase: Starting, Run: noStatus})
	s.reload(ctx)
	tick := time.NewTicker(s.poll)
	defer tick.Stop()
	for !s.runQueue(ctx) {
		var loopDone <-chan error
		if s.cur != nil {
			loopDone = s.cur.done
		}
		ctxDone := ctx.Done()
		if s.applyDone != nil {
			ctxDone = nil // the Apply sees ctx itself; wait for it
		}
		select {
		case <-ctxDone:
		case <-s.wake:
		case <-tick.C:
			s.takeRequest()
		case err := <-loopDone:
			s.loopEnded(ctx, err)
		case r := <-s.applyDone:
			if _, ok := jobOf(r.op); ok {
				s.defaultsEnded(ctx, r)
			} else {
				s.applyEnded(ctx, r)
			}
		}
	}
	return nil
}

// runQueue carries out the queued requests until the queue is empty or an
// Apply or work for the defaults has begun. It returns true when Serve must
// stop: ctx has ended (and no Apply runs) or a stop was requested.
func (s *Supervisor) runQueue(ctx context.Context) bool {
	for s.applyDone == nil {
		if ctx.Err() != nil {
			return true
		}
		o, ok := s.pop()
		if !ok {
			return false
		}
		switch o {
		case opStop:
			s.logf("stopping")
			return true
		case opReload:
			s.reload(ctx)
		case opRedraw:
			s.redrawQueued.Store(false)
			s.redraw(ctx)
		case opApply, opPutProfilesBack, opRestoreDefaults, opKeepAsIs, opSaveAgain, opFactoryReset:
			if why := s.overtaken(o); why != "" {
				s.logf("%s", why)
				continue
			}
			if _, ok := jobOf(o); ok {
				s.startDefaults(ctx, o)
			} else {
				s.startApply(ctx, o)
			}
		}
	}
	return false
}

// overtaken says why request o is not carried out, "" when it is. It looks
// at the state as it is now that Serve has come to the request, which may be
// long after it was asked: an Apply or work for the defaults may have run in
// between. The two requests that answer the notice of a changed keyboard are
// dropped once that notice is gone, so that asking twice does not empty the
// ledger of a keyboard that holds the layout, or apply everything twice.
// At rest PutProfilesBack is what ends the rest and is always carried out.
func (s *Supervisor) overtaken(o op) string {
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
	}
	return ""
}

// takeRequest queues the request in the request file, if there is one.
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

// reload loads the configuration and, when that works, restarts the loop
// with it. When it fails, a running loop keeps running; otherwise the state
// becomes Failed. At rest there is no loop to restart: the configuration is
// only loaded, and a failure is reported while the rest goes on.
func (s *Supervisor) reload(ctx context.Context) {
	cfg, err := s.load(s.dir)
	if err != nil {
		msg := oneLine(err)
		if s.cur != nil {
			s.logf("Could not reload the configuration. The previous one stays: %s", msg)
			s.update(func(st *State) bool {
				st.Err = "Could not reload the configuration. The previous one stays: " + msg
				return true
			})
			return
		}
		s.logf("the configuration cannot be loaded: %s", msg)
		phase := Failed
		if s.resting() {
			phase = Resting
		}
		s.set(State{Phase: phase, Run: noStatus, Err: msg})
		return
	}
	if s.cur != nil {
		s.logf("reloading the configuration")
	}
	s.stopLoop()
	s.start(ctx, cfg, nil, "", "", false)
}

// filled is cfg as Options.Fill fills it; cfg itself without Fill.
func (s *Supervisor) filled(cfg *layout.Config) *layout.Config {
	if s.fill == nil || cfg == nil {
		return cfg
	}
	return s.fill(cfg)
}

// start starts the loop with cfg, as loaded, and shown, cfg filled (nil:
// filled now), and reports Running with errMsg and note. At rest it starts
// no loop, so that nothing opens the keyboard, and reports Resting instead.
// forDefaults says that errMsg and note are the outcome of work for the
// defaults.
func (s *Supervisor) start(ctx context.Context, cfg, shown *layout.Config, errMsg, note string, forDefaults bool) {
	if s.resting() {
		s.resume = nil
		if errMsg == "" {
			errMsg = s.restErr
		}
		s.set(State{Phase: Resting, Run: noStatus, Err: errMsg, Note: note, Defaults: forDefaults})
		return
	}
	// Running is reported first, so the loop's status reports are taken,
	// and so a panic in OnState leaves no loop behind.
	s.set(State{Phase: Running, Run: noStatus, Err: errMsg, Note: note, Defaults: forDefaults})
	s.update(func(*State) bool { s.lastRun = noStatus; return false })
	resume := s.resume
	s.resume = nil
	if resume != nil {
		s.logf("keeping %s", profileName(resume.Profile, s.resumeName))
	}
	if shown == nil {
		shown = s.filled(cfg)
	}
	lctx, cancel := context.WithCancel(ctx)
	cur := &loopRun{cfg: shown, raw: cfg, cancel: cancel, done: make(chan error, 1)}
	s.cur = cur
	go func() { cur.done <- s.loop(lctx, shown, resume, s.status) }()
}

// stopLoop stops the loop, if one runs, and waits for it to end. When the
// loop's last status showed the keyboard in use on a profile, the next loop
// resumes that profile, taken to be active (stopping a loop closes the
// keyboard without changing its profile) unless the keyboard did not
// confirm the switch to it. Otherwise (the keyboard was not
// connected, did not answer or was left to Swarm II) there is nothing to
// resume.
func (s *Supervisor) stopLoop() {
	if s.cur == nil {
		return
	}
	s.cur.cancel()
	if err := <-s.cur.done; err != nil {
		s.logf("the loop ended with an error: %v", err)
	}
	s.cur = nil
	s.resume = nil
	s.update(func(*State) bool {
		if r := s.lastRun; r.Profile >= 0 && r.Waiting == "" {
			s.resume = &run.Resume{Profile: byte(r.Profile), Active: !r.Unconfirmed}
			s.resumeName = r.Name
		}
		return false
	})
}

// profileName is profile p for the log: "profile 1 (SC)", or "profile 1"
// without a name.
func profileName(p byte, name string) string {
	if name != "" {
		return fmt.Sprintf("profile %d (%s)", p, name)
	}
	return fmt.Sprintf("profile %d", p)
}

// loopEnded takes the result of a loop that ended without being stopped.
func (s *Supervisor) loopEnded(ctx context.Context, err error) {
	s.cur.cancel()
	s.cur = nil
	s.resume = nil // in doubt: the loop did not end by a stop
	if ctx.Err() != nil {
		// Serve is stopping.
		if err != nil {
			s.logf("the loop ended with an error: %v", err)
		}
		return
	}
	msg := "Commander stopped using the KB7 unexpectedly."
	if err != nil {
		msg = oneLine(err)
	}
	s.logf("the loop stopped: %s", msg)
	s.set(State{Phase: Failed, Run: noStatus, Err: msg})
}

// startApply loads the configuration, stops the loop and starts applying
// the buttons on a goroutine of its own. When the configuration cannot be
// loaded nothing is stopped. At rest nothing is applied and nothing is
// opened: the configuration is loaded, so that a mistake in it is still
// reported, and the state says that it goes on the keyboard later.
//
// o is opApply or opPutProfilesBack. PutProfilesBack ends the rest first,
// once the configuration has loaded, and sends every picture again. An Apply
// does so too while the keyboard was found changed: the ledger's record of
// the picture slots cannot be trusted then. That is decided once the loop
// has stopped, so that a comparison it reports while stopping still counts.
func (s *Supervisor) startApply(ctx context.Context, o op) {
	cfg, err := s.load(s.dir)
	if err != nil {
		msg := "Could not save to the KB7: " + oneLine(err)
		s.logf("%s", msg)
		s.update(func(st *State) bool { st.Err = msg; return true })
		return
	}
	if s.resting() {
		if o != opPutProfilesBack {
			s.logf("Commander is not using the KB7: the buttons are not applied")
			s.set(State{Phase: Resting, Run: noStatus, Err: s.restErr, Note: RestNote})
			return
		}
		if err := defaults.SetRest(s.dir, ""); err != nil {
			msg := "Commander is still not using the KB7: " + oneLine(err)
			s.logf("%s", msg)
			s.update(func(st *State) bool { st.Err = msg; return true })
			return
		}
		s.logf("Commander uses the KB7 again")
		s.restErr = ""
		s.update(func(st *State) bool { st.Rest, st.RestKind = false, ""; return false })
	}
	s.runApply(ctx, o, cfg, s.filled(cfg))
}

// redraw carries out a Redraw: see there.
func (s *Supervisor) redraw(ctx context.Context) {
	if s.fill == nil || s.cur == nil {
		return
	}
	st := s.current()
	if st.Phase != Running || st.Rest || st.Changed {
		return
	}
	s.smu.Lock()
	inUse := s.lastRun.Waiting == "" && s.lastRun.Profile >= 0
	s.smu.Unlock()
	if !inUse {
		s.redrawOwed.Store(true)
		return
	}
	shown := s.fill(s.cur.raw)
	if !pluginPictures(s.applied, shown) {
		return
	}
	if wait := RedrawGap - s.now().Sub(s.redrawAt); wait > 0 {
		if s.redrawTimed.CompareAndSwap(false, true) {
			time.AfterFunc(wait, func() {
				s.redrawTimed.Store(false)
				s.Redraw()
			})
		}
		return
	}
	s.redrawAt = s.now()
	s.runApply(ctx, opRedraw, s.cur.raw, shown)
}

// pluginPictures reports whether the buttons that show plugin values are
// drawn differently in shown than in applied, the configuration last
// applied (nil: none yet, so any such button counts).
func pluginPictures(applied, shown *layout.Config) bool {
	type at struct {
		profile    byte
		page, slot int
	}
	before := map[at]layout.Button{}
	if applied != nil {
		for _, p := range applied.Profiles {
			for _, b := range p.Buttons {
				before[at{p.Number, b.Page, b.Position}] = b
			}
		}
	}
	for _, p := range shown.Profiles {
		for _, b := range p.Buttons {
			if b.Shows == nil {
				continue
			}
			o, ok := before[at{p.Number, b.Page, b.Position}]
			if !ok || o.Title != b.Title || o.Color != b.Color || o.Picture != b.Picture || o.Symbol != b.Symbol || o.TitleSize != b.TitleSize {
				return true
			}
		}
	}
	return false
}

// runApply stops the loop and starts applying shown, which is cfg filled,
// on a goroutine of its own; see startApply. A Redraw (o opRedraw) is
// given up when the keyboard was found changed while the loop stopped.
func (s *Supervisor) runApply(ctx context.Context, o op, cfg, shown *layout.Config) {
	s.stopLoop()
	if o == opRedraw && s.changed() {
		s.start(ctx, cfg, shown, "", "", false)
		return
	}
	full := o == opPutProfilesBack || s.changed()
	s.applyFrom, s.applyOn = apply.NoProfile, apply.NoProfile
	if s.resume != nil {
		// Apply may switch profiles: the profile is chosen again, and where
		// the keyboard is afterwards is what the Apply says (applyEnded).
		if s.resume.Active {
			s.applyFrom = int(s.resume.Profile)
		}
		s.resume.Active = false
	}
	switch {
	case o == opRedraw:
		s.logf("sending the pictures of plugin values again")
	case full:
		s.logf("applying the buttons, every picture again")
	default:
		s.logf("applying the buttons")
	}
	s.set(State{Phase: Applying, Run: noStatus, Redraw: o == opRedraw})
	s.applied = shown
	ch := make(chan applyResult, 1)
	s.applyDone = ch
	go func() {
		// The Apply tells how far it is through its context.
		summary, err := s.apply(apply.WithProgress(ctx, s.progress), shown, full)
		ch <- applyResult{op: o, cfg: cfg, shown: shown, summary: summary, err: err}
	}()
}

// applyEnded reports the outcome of an Apply and starts the loop again,
// unless Serve is stopping: its ctx has ended or the next request is a stop.
// An apply that worked put Commander's layout on the keyboard, which ends
// Changed. A PutProfilesBack that failed sets it, as unfinished: the rest has
// ended, or the layout was being put back, and the keyboard does not hold
// the layout. That is so also when the apply was refused before anything was
// sent, unlike restoring the defaults (defaultsEnded): the keyboard then
// still holds the defaults, and the error in the state says why nothing was
// put back.
func (s *Supervisor) applyEnded(ctx context.Context, r applyResult) {
	s.applyDone = nil
	if s.resume != nil && s.applyOn >= 0 {
		s.resume.Known, s.resume.On = true, byte(s.applyOn)
	}
	errMsg := ""
	if r.summary != "" {
		s.logf("apply: %s", r.summary)
	}
	if r.err != nil {
		errMsg = "Could not save to the KB7: " + oneLine(r.err)
		s.logf("%s", errMsg)
		// What the KB7 shows is not known: the next Redraw applies.
		s.applied = nil
	}
	if r.op == opRedraw {
		// Nobody asked for it: the outcome is only logged.
		errMsg, r.summary = "", ""
	}
	s.update(func(st *State) bool {
		// The work is over, also when no new state follows but Stopped.
		st.Progress = apply.Progress{}
		st.Redraw = false
		switch {
		case r.err == nil:
			s.markChanged(st, "")
		case r.op == opPutProfilesBack:
			s.markChanged(st, defaults.ChangedUnfinished)
		}
		return false
	})
	if ctx.Err() != nil || s.stopNext() {
		// Serve is stopping: the outcome goes with the Stopped state.
		s.update(func(st *State) bool {
			st.Err, st.Note = errMsg, r.summary
			return false
		})
		return
	}
	s.start(ctx, r.cfg, r.shown, errMsg, r.summary, false)
}

// jobOf returns the work for the defaults that request o asks for.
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

// startDefaults stops the loop and starts work for the defaults on a
// goroutine of its own, as startApply does for an Apply. It needs no
// configuration: the defaults are the keyboard's, not the layout's.
func (s *Supervisor) startDefaults(ctx context.Context, o op) {
	job, _ := jobOf(o)
	var cfg, shown *layout.Config
	if s.cur != nil {
		cfg, shown = s.cur.raw, s.cur.cfg
	}
	s.stopLoop()
	// The state is taken once the loop has stopped: a comparison it reports
	// while stopping still counts for the doubt below.
	prev := s.current()
	s.applyFrom, s.applyOn = apply.NoProfile, apply.NoProfile
	if (job == WriteBack || job == Reset) && s.resume != nil {
		// Writing the defaults switches through every profile, as an
		// Apply may, and where the keyboard is after a factory reset is not
		// known; reading it switches nothing.
		if s.resume.Active {
			s.applyFrom = int(s.resume.Profile)
		}
		s.resume.Active = false
	}
	// What the keyboard holds is in doubt once it was found changed, and
	// always when it is kept as something else left it.
	doubt := job == Keep || (job == WriteBack && prev.Changed)
	s.logf("%s", job)
	s.set(State{Phase: Applying, Run: noStatus, Defaults: true})
	ch := make(chan applyResult, 1)
	s.applyDone = ch
	go func() {
		summary, began, err := s.work(apply.WithProgress(ctx, s.progress), job, doubt)
		ch <- applyResult{op: o, cfg: cfg, shown: shown, prev: prev, summary: summary, began: began, err: err}
	}()
}

// current returns the state as it is, reported or not.
func (s *Supervisor) current() State {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.state
}

// defaultsEnded reports the outcome of work for the defaults. Restoring the
// defaults, keeping the keyboard as it is and a factory reset end in the
// rest when they worked: the marker is written, also when Serve is stopping,
// and no loop is started. Otherwise things go on as they were: the loop that
// was stopped starts again, or the state is Resting or Failed as before.
//
// A factory reset that failed after the reset was sent sets Changed, as
// unfinished: what the keyboard holds is then not known. When it failed
// before that, nothing was sent and nothing changes.
//
// Restoring the defaults that failed after a table was sent may have written
// some profiles: Changed is set, as unfinished, so that the player is asked
// what to do with the keyboard. When it failed before any write (Swarm II
// runs, the keyboard was not found) the keyboard is as it was and no notice
// is raised. Putting the profiles back that failed differs (applyEnded): it
// sets Changed also when nothing was sent, because the rest has ended by
// then and the keyboard still holds the defaults, not Commander's layout.
func (s *Supervisor) defaultsEnded(ctx context.Context, r applyResult) {
	s.applyDone = nil
	job, _ := jobOf(r.op)
	if s.resume != nil && s.applyOn >= 0 {
		s.resume.Known, s.resume.On = true, byte(s.applyOn)
	}
	if job == Reset && r.err == nil {
		r.summary = FactoryResetNote
	}
	if r.summary != "" {
		s.logf("default settings: %s", r.summary)
	}
	errMsg := ""
	// How the rest begins: with the defaults restored, with the keyboard
	// kept as it is, or with a factory reset.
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
			WriteBack: "Could not restore the default settings: ",
			Keep:      "Commander still uses the KB7: ",
			SaveAgain: "Could not save the default settings: ",
			Reset:     "Could not factory reset the KB7: ",
		}[job]
		if job == Reset && r.began {
			lead = "The factory reset was sent, but the KB7 did not answer afterwards: "
		}
		errMsg = lead + oneLine(r.err)
	case job != SaveAgain:
		if err := defaults.SetRest(s.dir, kind); err != nil {
			r.err = err
			errMsg = "Could not record that Commander stops using the KB7, so it still uses it: " + oneLine(err)
		} else {
			s.restErr = ""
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
		}
		return false
	})
	if ctx.Err() != nil || s.stopNext() {
		// Serve is stopping: the outcome goes with the Stopped state.
		s.update(func(st *State) bool {
			st.Err, st.Note, st.Defaults = errMsg, r.summary, true
			return false
		})
		return
	}
	if r.cfg != nil || s.resting() {
		// At rest start starts no loop and reports Resting.
		s.start(ctx, r.cfg, r.shown, errMsg, r.summary, true)
		return
	}
	// No loop ran before and none can be started: the failure that was
	// there stays, unless this work has one of its own.
	if errMsg == "" {
		errMsg = r.prev.Err
	}
	s.set(State{Phase: r.prev.Phase, Run: noStatus, Err: errMsg, Note: r.summary, Defaults: true})
}

// oneLine returns err's text on one line, for the player: the profiles that
// apply names in it are counted from 1 to 5 (apply.ForPlayer).
func oneLine(err error) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(apply.ForPlayer(err), "\n", "; ")), " ")
}

// runLoop returns the real loop: run.Run with the keyboard, the given
// executor, the plugins' signals and presses, and lighting and key input
// when the configuration has [light].
func (s *Supervisor) runLoop(exec *action.Executor, signals func() map[string]bool, pressed func(layout.PluginValue, string, bool)) func(context.Context, *layout.Config, *run.Resume, func(run.Status)) error {
	return func(ctx context.Context, cfg *layout.Config, resume *run.Resume, status func(run.Status)) error {
		deps := run.Deps{
			Open: func() (run.Keyboard, error) {
				kb, err := access.OpenKeyboardTraced(s.trace, "run")
				if err != nil {
					return nil, err
				}
				return kb, nil
			},
			Running: procs.Running,
			Exec:    exec,
			Logf:    s.logf,
			Status:  status,
			Resume:  resume,
			Audio:   s.audio,
			Trace:   s.trace,
			// Asked also without lighting: the mixer page waits for it too.
			LockHeld: keys.LockHeld,
			Check:    s.takeCheck(),
			Checked:  s.checked,
			Signals:  signals,
			Pressed:  pressed,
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
			ch, err := keys.Listen(keyCtx)
			if err != nil {
				endKeys()
				deps.Logf("ripple and key toggles are off: %v", err)
			} else {
				deps.Keys = ch
				defer stopKeys(endKeys, ch, s.logf)
			}
		}
		return run.Run(ctx, cfg, deps)
	}
}

// keyStopWait is the longest wait for the key reader to stop.
const keyStopWait = 2 * time.Second

// stopKeys ends the key reader and waits for its channel to close, so that
// the next start can listen again: only one reader may run at a time.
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

// applyButtons is the real Apply: it refuses while Swarm II runs, takes the
// defaults of a keyboard it never wrote to, applies the buttons of cfg with
// the folder's ledger and saves the ledger, also when the apply failed. When
// the defaults cannot be saved, nothing is written. With full every picture
// is sent again.
func (s *Supervisor) applyButtons(ctx context.Context, cfg *layout.Config, full bool) (string, error) {
	if err := access.RefuseWhileSwarm("save to the KB7"); err != nil {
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
	s.applyOn = rep.On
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

// summary says in one line what an Apply did.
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
		parts = append(parts, count(n, "position", "positions")+" restored")
	}
	if n := len(rep.Notes); n > 0 {
		parts = append(parts, count(n, "note", "notes")+" in the log")
	}
	return strings.Join(parts, ", ") + "."
}

// errDefaultsStopped is reported when writing the defaults back was stopped
// and the ledger was saved.
var errDefaultsStopped = errors.New("stopped between two profiles; the ledger is saved")

// defaultsWork is the real Defaults. It refuses while Swarm II runs, and
// then, with the folder's ledger:
//
//   - WriteBack opens the keyboard and writes the defaults to it
//     (apply.RestoreDefaults), saving the ledger also when that failed;
//   - Keep releases what the ledger holds without writing to the keyboard,
//     which it opens and reads only when there are no defaults yet
//     (apply.KeepAsIs);
//   - SaveAgain opens the keyboard and saves it as it is now as the
//     defaults (apply.SaveDefaultsAgain);
//   - Reset opens the keyboard and sends its factory reset, which empties
//     and saves the ledger (apply.FactoryReset).
//
// It gives no summary with an error. began is that of the report of
// apply.RestoreDefaults or apply.FactoryReset; Keep and SaveAgain write
// nothing to the keyboard.
func (s *Supervisor) defaultsWork(ctx context.Context, job DefaultsJob, doubt bool) (string, bool, error) {
	what := map[DefaultsJob]string{
		WriteBack: "restore the default settings",
		Keep:      "keep the KB7 as it is",
		SaveAgain: "save the default settings",
		Reset:     "factory reset the KB7",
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
		return defaultsSummary(rep), rep.Began, nil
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
			s.logf("%s", savedLine(s.dir))
		}
		if err := save(); err != nil {
			return "", false, fmt.Errorf("saving the ledger: %w", err)
		}
		return "The KB7 stays as it is", false, nil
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
		return savedLine(s.dir), false, nil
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
		return FactoryResetNote, rep.Began, nil
	}
	return "", false, fmt.Errorf("unknown work for the defaults: %d", int(job))
}

// savedLine says that the defaults in dir were saved, with their kind, as in
// "Default settings saved (factory settings)".
func savedLine(dir string) string {
	if info, err := defaults.ReadInfo(dir); err == nil && info.Kind == defaults.KindFactory {
		return access.DefaultsSavedFactory
	}
	return access.DefaultsSavedFound
}

// defaultsSummary says in one line what restoring the defaults did. A report
// without a profile, written or found holding its defaults, is that of a
// keyboard Commander never wrote to: its defaults were saved and nothing was
// written.
func defaultsSummary(rep apply.Report) string {
	if len(rep.Written)+len(rep.Kept) == 0 {
		return "Nothing was changed on the KB7. Commander never changed it, so it was saved as its default settings."
	}
	out := "Default settings restored on the KB7"
	switch n := len(rep.Notes); {
	case n == 1:
		out += ", 1 note in the log"
	case n > 1:
		out += fmt.Sprintf(", %d notes in the log", n)
	}
	return out
}
