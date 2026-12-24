// SPDX-License-Identifier: GPL-2.0-or-later

// Package supervisor runs the loop of package run for one configuration
// folder so that it can be stopped, reloaded and set aside while the buttons
// are applied, and so that an error leaves it waiting for a reload instead of
// ending it.
//
// While the folder is at rest (devices/kb7/defaults/rest exists, see package
// defaults) no loop is started and nothing is applied, so nothing opens the
// keyboard; the requests are still carried out as far as they need no
// keyboard.
//
// While the KB7 is switched off (Options.Off, SwitchOff) there is no loop
// either, and every request that would load the configuration for the
// keyboard or open the keyboard is dropped: a reload, an Apply, the work for
// the defaults and the factory reset. The locks are kept, so kb7screen stays
// refused. SwitchOn is a reload that starts from nothing: no profile to
// resume, and the keyboard is compared with the layout again.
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
// is done about it is for the user to ask. Changed is kept in the folder
// (devices/kb7/defaults/changed), so it is set again after a restart.
//
// A save to the keyboard (an Apply) that fails after the configuration
// loaded sets State.Owed, kept in the folder as well
// (devices/kb7/defaults/owed). Commander then tries it again by itself once
// the loop reports the keyboard in use: at once for the first try, and later
// ones only when the last Apply began at least 1, 5 and then 15 minutes
// before. An Apply that works ends it, and so does the rest.
//
// While the state is Failed because the configuration could not be loaded,
// Commander reloads it by itself once the folder was changed, has stayed
// unchanged for settleTime and loads again (reloadWhenFixed). Nothing else
// reloads by itself: a change to the folder while the loop runs waits for a
// reload, a save or an Apply.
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
	// or the loop ended with an error. Reload tries again; after a load
	// error so does a change to the folder that loads (reloadWhenFixed).
	Failed
	// Stopped: Serve is done.
	Stopped
	// Resting: no loop runs, because Commander is at rest for this
	// keyboard: its defaults were restored, or it was kept as it is, and
	// nothing opens it until the Commander profiles are put back.
	Resting
	// Off: no loop runs and no work for the keyboard is carried out, because
	// the KB7 is switched off: Commander does not look for it. Rest and
	// Changed stay in the state as the folder has them.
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
	// ErrUnplug says that Err is a save that left the keyboard in upload mode
	// (keyboard.ErrUploadLeftOpen): the user must unplug it and plug it back
	// in. It is set wherever Err is, and only there.
	ErrUnplug bool
	// Note is the outcome of an Apply, such as "3 pictures sent, 9
	// unchanged.", or of work for the defaults. It is set only in the one
	// State reported when that work has finished.
	Note string
	// Rest is set while devices/kb7/defaults/rest exists in the folder:
	// Commander leaves the keyboard alone. It is also set when that marker
	// could not be read, with Err saying so.
	Rest bool
	// RestKind says how the rest began: defaults.RestDefaults (the defaults
	// were restored), defaults.RestAsIs (the keyboard was kept as it is) or
	// defaults.RestFactory (the keyboard was factory reset); "" while not at
	// rest, and when the marker could not be read.
	RestKind string
	// Changed is set while the keyboard does not hold Commander's layout,
	// until the user has chosen what to do. It is kept in the folder, so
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
	// Reloading is set while the keyboard is away because of a reload: the
	// keyboard was in use on a profile when the reload stopped the loop, and
	// the loop started with the configuration reloaded has not reported it
	// back yet. It is set in the Running state the reload begins with and
	// ends with the first status of the loop that says more than that it
	// looks for the keyboard (the keyboard in use, not answering, or left to
	// Swarm II), with any other phase, or after reloadLimit. The first start,
	// switching on and a reload while the keyboard was not in use do not set
	// it.
	Reloading bool
	// Owed is set while a save to the KB7 did not reach it: an Apply asked
	// for by a save, the tray or Try again failed after the configuration
	// loaded. Commander does it again by itself once the keyboard answers
	// (retryOwed). It is kept in the folder (devices/kb7/defaults/owed), so it
	// survives a restart, and it ends with an Apply that works and with the
	// rest.
	Owed bool
	// SaveErr says why the last save to the KB7 failed, as one line without
	// a lead (in plain words for the device's errors, deviceReason), and
	// NoAnswer that it failed because the keyboard did not answer: it timed
	// out or was disconnected. NotConnected says that it failed because no
	// KB7 was connected, or more than one, and Unsupported that Commander
	// doesn't support its firmware. All are set with Owed and cleared with
	// it.
	SaveErr      string
	NoAnswer     bool
	NotConnected bool
	Unsupported  bool
	// SaveFails counts the saves to the KB7 asked for in this process that
	// failed, the automatic ones left out: the window shows each new one in
	// its work dialog.
	SaveFails int
}

// reloadLimit is how long State.Reloading lasts at most: a keyboard that is
// not back by then was unplugged or switched off during the reload, and the
// state then says what the loop says.
const reloadLimit = 15 * time.Second

// RestNote is State.Note after an Apply asked while at rest: nothing was
// applied. It does not say "saved": an Apply asked from the tray saved
// nothing. It names the KB7 by its product's name; RestNoteFor names it as
// the user named it.
const RestNote = "Commander is not using the KB7. Nothing goes to it until you restore your Commander settings."

// RestNoteFor is RestNote with the KB7 named as n.
func RestNoteFor(n module.DeviceName) string {
	return "Commander is not using " + n.InSentence() + ". Nothing goes to it until you restore your Commander settings."
}

// FactoryResetNote is State.Note after a factory reset that worked, with
// the KB7 named by its product's name; FactoryResetNoteFor names it as the
// user named it.
const FactoryResetNote = "The KB7 is on factory settings."

// FactoryResetNoteFor is FactoryResetNote with the KB7 named as n.
func FactoryResetNoteFor(n module.DeviceName) string {
	return n.AtStart() + " is on factory settings."
}

// productName is the KB7 named by its product's name, as the texts name it
// while the user did not rename it.
var productName = module.DeviceName{Name: "KB7"}

// name is the KB7 as the texts for the user name it now: Options.Naming,
// or the product's name.
func (s *Supervisor) name() module.DeviceName {
	if s.naming != nil {
		if n := s.naming(); n.Name != "" {
			return n
		}
	}
	return productName
}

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
	// Reset sends the keyboard's own factory reset, which the user asked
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
	// afterward is the supervisor's. It stops between two profiles once ctx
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
	// Plugin carries out a Plugin action step of the real loop's executor
	// (action.Executor.Plugin); Signals goes to the real loop as
	// run.Deps.Signals. Either may be nil. The KB7 shows no plugin values
	// (docs/design/plugins.md), so nothing here redraws its pictures.
	Plugin  func(plugin, action string) error
	Signals func() map[string]bool
	// Switch is the game profile switched to by hand, shared with the
	// DisplayPad's loop: it goes to the real loop as run.Deps.Switch, and
	// its SwitchTo carries out a "Switch game profile" step of the real
	// loop's executor. Nil: only games switch the game profile.
	Switch *gameswitch.Switch
	// Off starts the supervisor with the KB7 switched off: Serve loads
	// nothing, starts no loop and reports Off, until SwitchOn.
	Off bool
	// Naming is the KB7 as the texts for the user name it now
	// (module.DeviceName): the name the user gave it, or the product's. It is
	// asked each time such a text is made, so a rename shows in the next one.
	// Nil, or a name that is empty: the product's name, "the KB7". The log
	// keeps the product's name.
	Naming func() module.DeviceName
	// Reloaded is called when Commander reloads the configuration by itself
	// (reloadWhenFixed), so that the other devices read the folder again as
	// the tray's Reload configuration has them do. It is called from Serve's
	// goroutine and must not wait for Serve. Nil: only the KB7 reloads.
	Reloaded func()
}

const defaultPoll = 2 * time.Second

// settleTime is how long the configuration folder must stay unchanged before
// Commander reloads it by itself after it could not be loaded: an editor that
// writes a file in two steps, or a user who saves several files one after
// another, is done by then.
const settleTime = 2 * time.Second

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
	opSwitchOff
	opSwitchOn
	// opRetry is an Apply that Commander asks for by itself, for a save that
	// is still owed (State.Owed). It is carried out as opApply.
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

// queued is a request in the queue. done, when not nil, is closed once Serve
// has carried the request out or dropped it, and when Serve ends before that.
type queued struct {
	op   op
	done chan struct{}
	res  *error
}

// loopRun is a running loop.
type loopRun struct {
	cfg    *layout.Config // the configuration it runs
	cancel context.CancelFunc
	done   chan error // receives the loop's result
}

// applyResult is what an Apply, or work for the defaults, gives back from
// its goroutine.
type applyResult struct {
	op op // the request that was carried out
	// cfg is the configuration to start the loop with afterward. After
	// work for the defaults it is that of the loop that was stopped for it,
	// nil when none ran.
	cfg     *layout.Config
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
	version   string                   // the Commander version, for defaults.toml
	release   func() error             // gives back what New took
	naming    func() module.DeviceName // Options.Naming; nil: the product's name
	// audio is the computer's sound for the volume mixer, made once in New
	// and kept across reloads and applies; nil: no mixer.
	audio run.Audio
	// trace keeps the keyboard's recent calls across loops and applies, for
	// the log when the keyboard stops answering.
	trace  *device.Trace
	judge  *device.Judge
	served atomic.Bool
	locks  heldLocks

	qmu   sync.Mutex
	queue []queued
	wake  chan struct{} // signalled when queue grows
	// over is set once Serve has returned, or Close was called in its place:
	// nothing carries out a request any more, so nobody is left waiting for
	// one. Guarded by qmu.
	over bool

	// off says that the KB7 is switched off (Phase Off): no loop is started
	// and no work for the keyboard is carried out. Used by Serve's goroutine
	// only, and by New before it.
	off bool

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

	// restWhy says why the rest marker could not be read, as one line; ""
	// when it could. Commander then rests without knowing whether it was
	// asked to, and says so in every Resting state (restErr). Used by Serve's
	// goroutine only.
	restWhy string

	// Used by Serve's goroutine only.
	cur       *loopRun         // nil while no loop runs
	applyDone chan applyResult // non-nil while an Apply or work for the defaults runs

	// now is the clock of the progress reports (time.Now; tests replace it)
	// and progressAt the time of the last one that became a state, guarded
	// by smu.
	now        func() time.Time
	progressAt time.Time

	// reloadAt is when the last reload that set State.Reloading began. Used
	// by Serve's goroutine only.
	reloadAt time.Time

	// retries is how many times Commander tried an owed save again by
	// itself since the user last asked for one, and triedAt when the last
	// Apply began, so that the next try waits retryGap. Used by Serve's
	// goroutine only.
	retries int
	triedAt time.Time

	// applyFrom is the profile the keyboard was on when the Apply began and
	// applyOn the one the Apply left it on, apply.NoProfile: not known. Set
	// by Serve's goroutine before the Apply starts; applyOn is then written
	// by the Apply's goroutine and read once its result has arrived. Work
	// for the defaults uses them in the same way.
	applyFrom, applyOn int
	// applyNames is the profiles the Apply renamed, so that the profile the
	// loop resumes is logged by its new name. Written by the Apply's
	// goroutine and read once its result has arrived, as applyOn.
	applyNames []apply.Rename

	// For reloadWhenFixed, all used by Serve's goroutine only. loadFailed
	// says that the state is Failed because the configuration could not be
	// loaded: set by a reload that failed with no loop running, ended by
	// every loop started and by a loop that ended. loadMark is the folder's
	// mark (markOf) as the last load of the configuration found it, good or
	// not. seen is the mark of a change not yet settled, and seenAt when it
	// was first seen. markOf takes the mark (layout.FolderMark; tests replace
	// it), reloaded is Options.Reloaded and settle is settleTime.
	loadFailed bool
	loadMark   string
	seen       string
	seenAt     time.Time
	markOf     func(string) string
	reloaded   func()
	settle     time.Duration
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
	var locks heldLocks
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
	}
	s.reported = s.state
	s.trace = device.NewTrace(s.logf)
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
		inj, err := action.NewInjector()
		if err != nil {
			locks.giveBack()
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
		exec := &action.Executor{In: inj, L: action.NewLauncher(), Sleep: time.Sleep, Plugin: o.Plugin}
		if o.Switch != nil {
			exec.Game = o.Switch.SwitchTo
		}
		s.loop = s.runLoop(exec, o.Signals, o.Switch)
	}
	s.locks = locks
	var once sync.Once
	var releaseErr error
	s.release = func() error {
		once.Do(func() {
			releaseErr = errors.Join(release(), s.locks.giveBack())
		})
		return releaseErr
	}
	return s, nil
}

type heldLocks struct {
	user, dir func() error
}

func (l *heldLocks) all() bool { return l.user != nil && l.dir != nil }

func (l *heldLocks) take(abs string) error {
	hadUser := l.user != nil
	if !hadUser {
		release, err := acquireUser()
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
	s.switchOff()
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

// Close gives back the locks and what else New took, when Serve was never
// called; Serve may not be called after it. While or after Serve runs it does
// nothing: Serve gives them back when it returns.
func (s *Supervisor) Close() error {
	if !s.served.CompareAndSwap(false, true) {
		return nil
	}
	s.endQueue()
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
// applied: the state then carries RestNote. An apply that fails after the
// configuration loaded sets State.Owed, and one that works ends it. It is
// also the user's Try again, which starts the automatic tries anew.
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
// configuration, every picture sent again; the loop starts afterward, as
// after any Apply. A configuration that does not load is reported and the
// rest stays. The rest is ended before the apply: an apply that fails leaves
// Commander using the keyboard with State.Changed set and ChangedBy
// unfinished, which is kept in the folder, so the user is asked again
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
// is now as the defaults. Afterward Commander is at rest or running as it
// was before.
func (s *Supervisor) SaveDefaultsAgain() { s.push(opSaveAgain) }

// FactoryReset asks Serve to stop the loop and send the keyboard's own
// factory reset, which erases everything stored on it. It is for the
// user's explicit request only: nothing in Commander asks for it by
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

// SwitchOff asks Serve to stop using the keyboard while Commander keeps
// running: the loop is stopped as a reload stops it, the profile it would
// resume and the comparison with the layout are forgotten, and the state
// becomes Off. From then on no loop is started and no work for the keyboard
// is carried out, so nothing opens it, until SwitchOn. It waits its turn
// behind an Apply or work for the defaults that runs, which is never cut
// short. Rest and Changed stay as they are, in the state and in the folder.
//
// The channel returned is closed once Serve has carried the request out, and
// also when Serve has ended, or ends, without doing so.
func (s *Supervisor) SwitchOff() <-chan struct{} { return s.pushWait(opSwitchOff) }

// SwitchOn asks Serve to use the keyboard again after SwitchOff, or after a
// start with Options.Off: a reload, with nothing kept from before. While the
// KB7 is not off it does nothing. The channel returned is as that of
// SwitchOff.
func (s *Supervisor) SwitchOn() <-chan struct{} { return s.pushWait(opSwitchOn) }

func (s *Supervisor) push(o op) {
	s.qmu.Lock()
	s.queue = append(s.queue, queued{op: o})
	s.qmu.Unlock()
	s.wakeUp()
}

// pushWait queues o and returns a channel that is closed once Serve is done
// with it; it is closed already when nothing serves any more.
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

// endQueue lets go of everyone who waits for a queued request: nothing
// carries one out any more.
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

// stopNext reports whether the next queued request is a stop.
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
// began and why the keyboard changed, and the owed save with why it failed,
// are not part of what is replaced: they stay as they are, so that every
// state reported carries them.
func (s *Supervisor) set(st State) {
	s.update(func(p *State) bool {
		st.Rest, st.RestKind = p.Rest, p.RestKind
		st.Changed, st.ChangedBy = p.Changed, p.ChangedBy
		st.Owed, st.SaveErr, st.NoAnswer, st.NotConnected, st.Unsupported, st.SaveFails = p.Owed, p.SaveErr, p.NoAnswer, p.NotConnected, p.Unsupported, p.SaveFails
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

// markOwed sets State.Owed, or ends it with why, and writes that through to
// the owed marker in the folder, so that the save is still owed after a
// restart. It must be called from the function given to update. Ending it
// also forgets why the save failed. A marker that cannot be written is
// logged: the state is then right until Commander restarts.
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

// noAnswer reports whether err says that the keyboard did not answer: it
// timed out or was disconnected. A keyboard that was not found, or more than
// one, is notConnected.
func noAnswer(err error) bool {
	return errors.Is(err, device.ErrTimeout) || errors.Is(err, device.ErrDisconnected)
}

// notConnected reports whether err says that no KB7 is connected, or more
// than one.
func notConnected(err error) bool {
	return errors.Is(err, device.ErrNotFound)
}

// notRespondingFor says that the KB7, named as n, does not answer: "The KB7
// isn't responding.", "My board isn't responding.".
func notRespondingFor(n module.DeviceName) string {
	return module.NotResponding(n)
}

// deviceReason is why an action on the KB7, named as n, failed, in plain
// words, for the device's errors: more than one connected, not connected, or
// not responding (timed out or disconnected). ok is false for every other
// error, which keeps its own text, and for an upload left open, also when
// its cause was one of these: that error says what happened to the
// keyboard. The device package knows no names, so the sentences are made
// here; the raw error is for the log.
func deviceReason(n module.DeviceName, err error) (reason string, ok bool) {
	switch {
	case leftOpen(err):
		return "", false
	case errors.Is(err, device.ErrMultiple):
		// "KB7" is the kind of device here, also when the user named it.
		return "More than one " + productName.Bare() + " is connected. Unplug all but one.", true
	case errors.Is(err, device.ErrNotFound):
		return n.AtStart() + " isn't connected.", true
	case noAnswer(err):
		return notRespondingFor(n), true
	}
	return "", false
}

// reasonFor is why an action on the KB7, named as n, failed, for the user,
// after a lead: deviceReason's sentence for the device's errors, whose raw
// error it logs once, else the error on one line (oneLine). A KB7 that the
// notice is about has the notice's reason.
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

// retryGaps are the least times between the start of the last Apply and an
// automatic try of an owed save: none for the first try after a save failed,
// then 1, 5 and 15 minutes, and 15 minutes from then on.
var retryGaps = []time.Duration{0, time.Minute, 5 * time.Minute, 15 * time.Minute}

// retryGap is the gap before automatic try n+1, n tries having been made.
func retryGap(n int) time.Duration {
	return retryGaps[min(n, len(retryGaps)-1)]
}

// retryOwed asks for an Apply of an owed save when it is due: the save is
// owed, the loop runs and its last status says the keyboard is in use (it
// answers), no Apply or work for the defaults runs or waits, Commander uses
// the keyboard, and retryGap has passed since the last Apply began. It is
// called by Serve's goroutine after everything Serve waits for, and the loop
// wakes Serve when it reports the keyboard in use while a save is owed.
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
		return // what waits goes first; the try comes after, if still owed
	}
	if s.retries == 0 {
		s.logf("the KB7 answers again: writing the save it does not have yet")
	} else {
		s.logf("the KB7 answers and the last try began at least %d min ago: writing the save it does not have yet", int(gap.Minutes()))
	}
	s.retries++
	// Also when the try is dropped, or ends before the Apply begins (the
	// configuration does not load): the next one waits its gap all the same.
	s.triedAt = s.now()
	s.push(opRetry)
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
// layout and the user has not chosen yet.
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
// restarts of the loop and of Commander until the user has chosen: an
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

// status takes a status report of the loop. A report that says more than
// that the loop looks for the keyboard ends State.Reloading. A report of the
// keyboard in use while a save is owed wakes Serve, which may try it again
// (retryOwed).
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

// reloadOver ends State.Reloading once it has lasted reloadLimit: the
// keyboard did not come back after the reload.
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

// loadConfig loads the configuration folder and keeps its mark as this load
// found it, so that reloadWhenFixed waits for the next change.
func (s *Supervisor) loadConfig() (*layout.Config, error) {
	s.loadMark = s.markOf(s.dir)
	return s.load(s.dir)
}

// reloadWhenFixed reloads the configuration by itself, through the same
// request as the tray's Reload configuration, once the folder that could not
// be loaded was changed and loads again. It is called by Serve's goroutine at
// every poll and does something only while all of this holds:
//
//   - the state is Failed because the configuration could not be loaded (not
//     because the loop ended with an error), so no loop runs, and Commander
//     is neither switched off nor at rest;
//   - no Apply or work for the defaults runs and no request waits;
//   - the folder changed since it was last loaded, and has not changed again
//     for settleTime since;
//   - the folder now loads.
//
// A folder that still does not load is not reloaded, and is not looked at
// again until it changes once more: nothing loops and the user is not told
// the same failure twice. A Commander that runs is never reloaded here.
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
		return // what waits goes first
	}
	m := s.markOf(s.dir)
	if m == s.loadMark {
		s.seen = "" // nothing changed since the last load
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
		return // still broken: the state already says why
	}
	s.logf("the configuration folder changed and loads again: reloading the configuration")
	s.push(opReload)
	if s.reloaded != nil {
		s.reloaded()
	}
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
	defer s.endQueue()
	defer func() {
		s.stopLoop()
		s.update(func(st *State) bool {
			st.Phase, st.Run, st.Reloading = Stopped, noStatus, false
			return true
		})
	}()
	kind, err := defaults.RestKind(s.dir)
	rest := kind != ""
	if err != nil {
		// At rest then: the marker may say that the user wants the
		// keyboard left alone, and nothing may be written without asking.
		rest, kind = true, ""
		s.restWhy = oneLine(err)
		s.logf("%s", restErrFor(productName, s.restWhy))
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
	owed, err := defaults.Owed(s.dir)
	if err != nil {
		// A marker that is there says a save is owed; trying it again only
		// writes what is saved in the folder.
		s.logf("the owed marker could not be read, so a save counts as owed: %v", err)
		owed = true
	}
	if owed && kind != "" {
		// Commander stopped using the keyboard after the save failed.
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
		// Nothing is loaded and no loop starts: the KB7 is switched off.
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
			ctxDone = nil // the Apply sees ctx itself; wait for it
		}
		select {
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

// runQueue carries out the queued requests until the queue is empty or an
// Apply or work for the defaults has begun. It returns true when Serve must
// stop: ctx has ended (and no Apply runs) or a stop was requested.
func (s *Supervisor) runQueue(ctx context.Context) bool {
	for s.applyDone == nil {
		if ctx.Err() != nil {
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

// carryOut carries out request o, which is not a stop. An Apply and work
// for the defaults have only begun when it returns.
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

// switchOff stops the loop and forgets what Commander knew of the keyboard:
// the profile the next loop would resume, and that the keyboard was compared
// with the layout. While off the keyboard may be used by hand or by other
// software, so after switching on the first connect is compared again and no
// profile is taken to be the active one.
func (s *Supervisor) switchOff() {
	if s.off {
		return
	}
	s.logf("switching off the KB7")
	s.stopLoop()
	s.off = true
	s.loadFailed = false
	s.resume, s.resumeName = nil, ""
	s.compared.Store(false)
	s.update(func(*State) bool { s.lastRun = noStatus; return false })
	s.set(State{Phase: Off, Run: noStatus})
}

// switchOn ends Off with a reload: the configuration is loaded and the loop
// started, or the state becomes Resting or Failed, as at the start of Serve.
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

// overtaken says why request o is not carried out, "" when it is. It looks
// at the state as it is now that Serve has come to the request, which may be
// long after it was asked: an Apply or work for the defaults may have run in
// between. The two requests that answer the notice of a changed keyboard are
// dropped once that notice is gone, so that asking twice does not empty the
// ledger of a keyboard that holds the layout, or apply everything twice.
// At rest PutProfilesBack is what ends the rest and is always carried out.
//
// While the KB7 is switched off nothing is carried out. That is looked at
// first, and here for every request that would open the keyboard, so that no
// request has a way around it: PutProfilesBack would otherwise end the rest
// before it applies.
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
		// Asked by Commander itself, for an owed save: not at rest, and not
		// once a save in between has worked.
		switch {
		case st.Rest:
			return "save to the KB7 again: not carried out, Commander is not using the KB7"
		case !st.Owed:
			return "save to the KB7 again: no longer needed, the KB7 has the last save"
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
	cfg, err := s.loadConfig()
	if err != nil {
		msg := oneLine(err)
		if s.cur != nil {
			s.logf("Could not reload the configuration. The previous one stays: %s", msg)
			s.update(func(st *State) bool {
				st.Err, st.ErrUnplug = asSentences("Could not reload the configuration. The previous one stays", msg), false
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
	// The keyboard is away while the new loop opens it: so when it was in
	// use, or still away because of a reload before this one.
	away := s.current().Reloading
	s.stopLoop()
	away = away || s.resume != nil
	if away {
		s.reloadAt = s.now()
	}
	s.start(ctx, cfg, "", false, "", false, away)
}

// start starts the loop with cfg and reports Running with errMsg and note.
// At rest it starts no loop, so that nothing opens the keyboard, and reports
// Resting instead. forDefaults says that errMsg and note are the outcome of
// work for the defaults. reloading is State.Reloading of the Running state.
func (s *Supervisor) start(ctx context.Context, cfg *layout.Config, errMsg string, unplug bool, note string, forDefaults, reloading bool) {
	s.loadFailed = false
	if s.off {
		// Switched off: no loop, whatever asked for one.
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
	// Running is reported first, so the loop's status reports are taken,
	// and so a panic in OnState leaves no loop behind.
	s.set(State{Phase: Running, Run: noStatus, Err: errMsg, ErrUnplug: unplug, Note: note, Defaults: forDefaults, Reloading: reloading})
	s.update(func(*State) bool { s.lastRun = noStatus; return false })
	resume := s.resume
	s.resume = nil
	if resume != nil {
		s.logf("keeping %s", profileName(resume.Profile, s.resumeName))
	}
	lctx, cancel := context.WithCancel(ctx)
	cur := &loopRun{cfg: cfg, cancel: cancel, done: make(chan error, 1)}
	s.cur = cur
	go func() { defer panics.Log(); cur.done <- s.loop(lctx, cfg, resume, s.status) }()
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
	s.loadFailed = false // Failed because of the loop, not the folder
	s.resume = nil       // in doubt: the loop did not end by a stop
	if ctx.Err() != nil {
		// Serve is stopping.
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

// startApply loads the configuration, stops the loop and starts applying
// the buttons on a goroutine of its own. When the configuration cannot be
// loaded nothing is stopped. At rest nothing is applied and nothing is
// opened: the configuration is loaded, so that a mistake in it is still
// reported, and the state says that it goes on the keyboard later.
//
// o is opApply, opRetry or opPutProfilesBack. PutProfilesBack ends the rest first,
// once the configuration has loaded, and sends every picture again. An Apply
// does so too while the keyboard was found changed: the ledger's record of
// the picture slots cannot be trusted then. That is decided once the loop
// has stopped, so that a comparison it reports while stopping still counts.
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
			msg := asSentences("Commander is still not using "+s.name().InSentence(), oneLine(err))
			s.logf("%s", msg)
			s.update(func(st *State) bool { st.Err, st.ErrUnplug = msg, false; return true })
			return
		}
		s.logf("Commander uses the KB7 again")
		s.restWhy = ""
		s.update(func(st *State) bool { st.Rest, st.RestKind = false, ""; return false })
	}
	s.stopLoop()
	s.triedAt = s.now()
	if o != opRetry {
		// Asked for by the user: the automatic tries start from the first
		// again.
		s.retries = 0
	}
	full := o == opPutProfilesBack || s.changed()
	s.applyFrom, s.applyOn, s.applyNames = apply.NoProfile, apply.NoProfile, nil
	if s.resume != nil {
		// Apply may switch profiles: the profile is chosen again, and where
		// the keyboard is afterward is what the Apply says (applyEnded).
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
	go func() {
		defer panics.Log()
		// The Apply tells how far it is through its context.
		summary, err := s.apply(apply.WithProgress(ctx, s.progress), cfg, full)
		ch <- applyResult{op: o, cfg: cfg, summary: summary, err: err}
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
//
// An Apply that worked also ends State.Owed. A save (opApply or opRetry)
// that failed sets it, with why it failed: the configuration loaded, so the
// keyboard did not take it, and Commander tries again once it answers.
func (s *Supervisor) applyEnded(ctx context.Context, r applyResult) {
	s.applyDone = nil
	if s.resume != nil && s.applyOn >= 0 {
		s.resume.Known, s.resume.On = true, byte(s.applyOn)
	}
	for _, n := range s.applyNames {
		if s.resume != nil && n.Profile == s.resume.Profile {
			s.resumeName = n.Name // the name read before the Apply is gone
		}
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
		s.retries = 0
	}
	s.update(func(st *State) bool {
		// The work is over, also when no new state follows but Stopped.
		st.Progress = apply.Progress{}
		switch {
		case r.err == nil:
			s.markChanged(st, "")
			s.markOwed(st, false, "the save worked")
		case r.op == opPutProfilesBack:
			s.markChanged(st, defaults.ChangedUnfinished)
		default:
			// A save that did not reach the keyboard: what is saved in the
			// folder is written again once the keyboard answers.
			s.markOwed(st, true, "")
			st.SaveErr, st.NoAnswer, st.NotConnected, st.Unsupported = why, noAnswer(r.err), notConnected(r.err), unsupported
			if r.op == opApply {
				st.SaveFails++
			}
		}
		return false
	})
	if ctx.Err() != nil || s.stopNext() {
		// Serve is stopping: the outcome goes with the Stopped state.
		s.update(func(st *State) bool {
			st.Err, st.ErrUnplug, st.Note = errMsg, unplug, r.summary
			return false
		})
		return
	}
	// The keyboard is away while the new loop opens it, as after a reload:
	// when it was in use before the Apply, the state says so until the loop
	// reports it back.
	away := s.resume != nil
	if away {
		s.reloadAt = s.now()
	}
	s.start(ctx, r.cfg, errMsg, unplug, r.summary, false, away)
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
	var cfg *layout.Config
	if s.cur != nil {
		cfg = s.cur.cfg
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
		defer panics.Log()
		summary, began, err := s.work(apply.WithProgress(ctx, s.progress), job, doubt)
		ch <- applyResult{op: o, cfg: cfg, prev: prev, summary: summary, began: began, err: err}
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
// some profiles: Changed is set, as unfinished, so that the user is asked
// what to do with the keyboard. When it failed before any write (Swarm II
// runs, the keyboard was not found) the keyboard is as it was and no notice
// is raised. Putting the profiles back that failed differs (applyEnded): it
// sets Changed also when nothing was sent, because the rest has ended by
// then and the keyboard still holds the defaults, not Commander's layout.
func (s *Supervisor) defaultsEnded(ctx context.Context, r applyResult) {
	s.applyDone = nil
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
			WriteBack: "Could not restore the default settings",
			Keep:      "Could not keep " + n.InSentence() + " as it is",
			SaveAgain: "Could not save the default settings",
			Reset:     "Could not factory reset " + n.InSentence(),
		}[job]
		if job == Reset && r.began {
			// The reason is for the log only.
			s.logf("The factory reset was sent, but the KB7 did not answer afterward: %s", oneLine(r.err))
			errMsg, unplug = "The factory reset was sent, but "+n.InSentence()+" isn't responding.", false
		} else {
			errMsg, unplug = asSentences(lead, s.reasonFor(n, r.err)), leftOpen(r.err)
		}
	case job != SaveAgain:
		if err := defaults.SetRest(s.dir, kind); err != nil {
			r.err = err
			errMsg = asSentences("Could not record that Commander stops using "+n.InSentence()+", so it still uses it", oneLine(err))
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
	if ctx.Err() != nil || s.stopNext() {
		// Serve is stopping: the outcome goes with the Stopped state.
		s.update(func(st *State) bool {
			st.Err, st.ErrUnplug, st.Note, st.Defaults = errMsg, unplug, r.summary, true
			return false
		})
		return
	}
	if r.cfg != nil || s.resting() {
		// At rest start starts no loop and reports Resting.
		s.start(ctx, r.cfg, errMsg, unplug, r.summary, true, false)
		return
	}
	// No loop ran before and none can be started: the failure that was
	// there stays, unless this work has one of its own.
	if errMsg == "" {
		errMsg, unplug = r.prev.Err, r.prev.ErrUnplug
	}
	s.set(State{Phase: r.prev.Phase, Run: noStatus, Err: errMsg, ErrUnplug: unplug, Note: r.summary, Defaults: true})
}

// restErr is State.Err while the rest marker could not be read, with the
// KB7 named as the user named it now; "" when it could be read.
func (s *Supervisor) restErr() string {
	if s.restWhy == "" {
		return ""
	}
	return restErrFor(s.name(), s.restWhy)
}

// restErrFor says that the rest marker could not be read, for why, with
// the KB7 named as n.
func restErrFor(n module.DeviceName, why string) string {
	return "Commander can't tell whether it may use " + n.InSentence() + ": " + why + "; it does not use " + n.InSentence()
}

// leftOpen reports whether err says a picture upload left the keyboard in
// upload mode, so that the user must unplug it and plug it back in.
func leftOpen(err error) bool {
	return errors.Is(err, keyboard.ErrUploadLeftOpen)
}

// asSentences joins a lead and the reason it failed as two sentences, as
// sentence.Join does.
func asSentences(lead, reason string) string {
	return sentence.Join(lead, reason)
}

// oneLine returns err's text on one line, for the user: the profiles that
// apply names in it are counted from 1 to 5 (apply.ForUser).
func oneLine(err error) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(apply.ForUser(err), "\n", "; ")), " ")
}

// runLoop returns the real loop: run.Run with the keyboard, the given
// executor, the plugins' signals, the game profile switched to by hand, and
// lighting and key input when the configuration has [light].
func (s *Supervisor) runLoop(exec *action.Executor, signals func() map[string]bool, sw *gameswitch.Switch) func(context.Context, *layout.Config, *run.Resume, func(run.Status)) error {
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
			Judge:   s.judge,
			// Asked also without lighting: the mixer page waits for it too.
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
	s.applyOn, s.applyNames = rep.On, rep.Renamed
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

// savedLine says that the defaults in dir were saved, with their kind, as in
// "Default settings saved (factory settings)", with the KB7 named as n.
func savedLine(dir string, n module.DeviceName) string {
	if info, err := defaults.ReadInfo(dir); err == nil && info.Kind == defaults.KindFactory {
		return access.DefaultsSavedFactory
	}
	return access.DefaultsSavedFoundOf(n.InSentence())
}

// defaultsSummary says in one line what restoring the defaults did, with the
// KB7 named as n. A report without a profile, written or found holding its
// defaults, is that of a keyboard Commander never wrote to: its defaults
// were saved and nothing was written.
func defaultsSummary(rep apply.Report, n module.DeviceName) string {
	if len(rep.Written)+len(rep.Kept) == 0 {
		return "Commander never changed " + n.InSentence() + ", so its current settings are saved as its default settings."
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
