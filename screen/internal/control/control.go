// SPDX-License-Identifier: GPL-2.0-or-later

// Package control answers the calls the window makes over the bridge and
// turns what happens in Commander into the events it sends back. It holds no
// window code and no Windows code: Commander hands it the functions it needs.
package control

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/audio"
	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/procs"
	"github.com/Bananenbaas/commander/screen/internal/run"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/supervisor"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

// replugText is the status while the keyboard does not respond, with the
// KB7 named as n: "KB7 not responding", "My board not responding".
func replugText(n module.DeviceName) string {
	return n.Bare() + " not responding"
}

func notInUseText(n module.DeviceName) string {
	return n.Bare() + " not in use by Commander"
}

// eventBuffer is the number of events that wait for the window.
const eventBuffer = 16

// HelpURL is what Help opens in the browser, the row in the window's
// sidebar (the openHelp call) and the item of the tray menu: the chooser
// of a new issue on GitHub, until Commander has a help page of its own.
const HelpURL = "https://github.com/Bananenbaas/commander/issues/new/choose"

// ProjectURL is what the GitHub mark in the foot of the window's sidebar
// opens in the browser (the openProject call): Commander's page on GitHub.
const ProjectURL = "https://github.com/Bananenbaas/commander"

// Deps is what Commander supplies. All fields are called from the bridge's
// goroutines, also concurrently.
type Deps struct {
	Version string
	// Updated is set when this run of Commander started after an update; the
	// update call then carries UpdatedText(Version).
	Updated         bool
	Dir             string
	IsFolder        func(path string) bool
	Load            func(dir string) (*layout.Config, error)
	Autostart       func() (bool, error) // is Start with Windows on
	SetAutostart    func(on bool) error
	CheckUpdates    func() (bool, error)
	SetCheckUpdates func(on bool) error // switching on also checks at once (as the tray does)
	Theme           func() (string, error)
	SetTheme        func(string) error
	CheckNow        func(ctx context.Context) error   // the check asked in the window, which answers there and shows no balloon; nil = it checked, an error = it failed or was skipped
	Offered         func() (tag, url string, ok bool) // the update on offer, if any
	Install         func(ctx context.Context) error   // installs the offered update after the confirmation box; nil = installed or declined, an error = it failed, in the words of the notification
	Open            func(path string) error           // opens a folder or file with its default program, or a service's help page (winsvc.HelpURL) in the browser
	Reload          func()                            // asks the supervisor to reload the configuration; nil does nothing
	Apply           func()                            // asks the supervisor to send the buttons again; nil does nothing
	LogPath         string
	// LogErr is why the log could not be opened at start, nil when it could;
	// the settings call then carries LogFailedText(LogErr) for as long as
	// this run of Commander lasts, as the log is opened only at its start.
	LogErr error
	// Portable is set for a portable Commander, which keeps its settings
	// and log in its configuration folder; Settings says so.
	Portable bool
	Logf     func(format string, args ...any) // nil discards

	// Follow is the device whose own profile changes switch the game
	// profile (gameswitch.LeadNone or LeadKB7), SetFollow saves it and
	// makes it the lead. Nil: the settings say none, and saving one is
	// refused.
	Follow    func() (string, error)
	SetFollow func(string) error

	// SideWidth is the width of the window's sidebar in CSS pixels, within
	// appdata.MinSideWidth and MaxSideWidth; SetSideWidth saves it. Nil:
	// the sidebar has appdata.DefaultSideWidth, and saving one is refused.
	SideWidth    func() (int, error)
	SetSideWidth func(int) error

	// SideStatusText says whether each device's row in the window's sidebar
	// shows its status as a word after its name; SetSideStatusText saves
	// it. Nil: the rows show no word, and saving it is refused.
	SideStatusText    func() (bool, error)
	SetSideStatusText func(bool) error

	// Mixer reads the system volume and the programs with sound; ok is
	// false when there is no audio now. nil: there is no mixer.
	Mixer func() (system audio.Session, programs []audio.Session, ok bool, err error)
	// Running lists every running process; nil: none.
	Running func() ([]procs.Proc, error)

	// DefaultsInfo says what the defaults of the keyboard are; ok is false
	// when there are none yet. It reads the folder, never the keyboard.
	DefaultsInfo func() (info defaults.Info, ok bool, err error)
	// RestoreDefaults, PutProfilesBack, KeepAsIs, SaveDefaultsAgain and
	// FactoryReset ask the supervisor for what their names say; the outcome
	// comes with the state. FactoryReset is handed over only by the call the
	// window makes after the user confirmed it. Each of these six may be
	// nil: its call then answers that it is not available.
	RestoreDefaults   func()
	PutProfilesBack   func()
	KeepAsIs          func()
	SaveDefaultsAgain func()
	FactoryReset      func()
	// SaveToKB7 asks the supervisor to save to the KB7 again, as the tray's
	// Save to the KB7 does: the window's Try again after a save that did not
	// reach it. Nil: the saveToKB7 call answers that it is not available.
	SaveToKB7 func()

	// Mouse is the G703 of a Commander whose G703 is not a device module
	// (the tests); nil: there is none, the three calls answer that they are
	// not available and state() lists no mouse. With the G703's module in
	// Modules it is not used: the module's instance hands out its mouse.Owner
	// while it is on.
	Mouse *mouse.Owner

	// ServiceState reads a Windows service of the table of winsvc, which
	// needs no administrator rights. SwitchService switches one off (on
	// false) or back on by starting Commander with administrator rights for
	// that one change (RGB Fusion only off); nil means the change was made,
	// an error that it was not: winsvc.ErrRefused when the user refused Windows' permission
	// prompt, a *winsvc.SwitchError with the step and the Windows error when
	// the switch failed. Only the switchService call uses it, and the window
	// makes that call only from its buttons. Either nil: the two calls
	// answer that they are not available.
	ServiceState  func(name string) (winsvc.State, error)
	SwitchService func(name string, on bool) error

	// PadReload asks the DisplayPad's loop to read the configuration
	// again, after a save of the DisplayPad; nil: Commander has no
	// DisplayPad loop, its calls are refused and state() lists none. The
	// same holds while Modules has the DisplayPad's module off.
	PadReload func()

	// Modules are the device modules built in: which are on and the names
	// given to their devices. Nil: every device Commander has is on and
	// named by its product, and the state lists no modules.
	Modules *module.Registry

	// Plugins are Commander's plugins; nil: none, setPlugin is refused and
	// the lists are empty.
	Plugins Plugins

	// BatteryTray is the device whose battery has an icon in the
	// notification area, by id; "" is off. SetBatteryTray saves it and
	// shows or takes away the icon. BatteryDevices are the devices Commander
	// offers for it: those whose battery it read, and the one chosen. Each
	// may be nil: the setting is then Off and offers nothing.
	BatteryTray    func() (string, error)
	SetBatteryTray func(id string) error
	BatteryDevices func() []BatteryDevice
	// BatteryLevel is what the batteries' reader knows of device id's
	// battery: a read of the mouse for its page gives no level while it
	// charges, so the page takes it from here then. Nil: not known.
	BatteryLevel func(id string) battery.Level
	// BatteryOwnIcon says whether that battery icon is one of its own next
	// to Commander's; false is Commander's icon turning into the battery.
	// SetBatteryOwnIcon saves it and changes the icons at once. Nil without
	// the setting.
	BatteryOwnIcon    func() (bool, error)
	SetBatteryOwnIcon func(own bool) error

	// LogDetail is the level of Commander's log (appdata.LogNormal or
	// LogDetailed); SetLogDetail saves it and puts the log at it at once.
	// Nil: the settings say Normal and saving one is refused.
	LogDetail    func() (string, error)
	SetLogDetail func(level string) error
	// LogLimit is the most the logs may take together in MB and whether
	// "No limit" is on; SetLogLimit and SetLogNoLimit save one of them and
	// apply it at once. LogsSize is what the logs take now, in bytes. Nil:
	// the settings say the default and saving is refused; nil LogsSize
	// counts nothing.
	LogLimit      func() (mb int, none bool, err error)
	SetLogLimit   func(mb int) error
	SetLogNoLimit func(none bool) error
	LogsSize      func() int64

	FolderHasSettings func(dir string) (bool, error)
	ChangeFolder      func(dir string) error
	SetLogFolder      func(dir string) (string, error)
}

// Service answers the window's calls and queues its events.
type Service struct {
	d Deps

	logMu   sync.Mutex
	logPath string

	mu     sync.Mutex // guards st, defaultsErr, pending and closed; never held across Load or a send
	st     supervisor.State
	closed bool
	// defaultsErr is the error of the last state that carried one of work for
	// the defaults, kept for as long as the states that follow carry the
	// same text; "" otherwise. The supervisor marks only one state, and
	// only the newest state reaches the window: the loop's next status
	// report, with the same error and no mark, may overtake it.
	defaultsErr string
	// unplugOver: the KB7 was in use again since the error that unplugging
	// it solves (supervisor.State.ErrUnplug) came, so the window no longer
	// advises it; see noteUnplug.
	unplugOver bool
	// savedNote is the note of the last save to the KB7 that worked, until
	// new work on the KB7 starts; savedCount counts those saves in this
	// process. See noteSaved.
	savedNote  string
	savedCount int
	// pending is the newest State the worker has not turned into an event
	// yet, valid while hasPending.
	pending    supervisor.State
	hasPending bool

	// What is known of the mouse, also guarded by mu: whether the last
	// check or mouse call found it, whether one ever did in this process,
	// and whether a check runs.
	mouseConnected bool
	mouseSeen      bool
	mouseChecking  bool
	mouseRefusal   device.Refusal
	mouseAgain     *time.Timer

	// serviceMu lets one service switch run at a time.
	serviceMu sync.Mutex
	// svcMu guards svcRunning, the services a switch runs for, and
	// svcUntil, the time until which a service that was switched is left
	// alone (serviceSettle). now is the clock of that guard: time.Now, and a
	// fake one in tests.
	svcMu      sync.Mutex
	svcRunning map[string]bool
	svcUntil   map[string]time.Time
	svcStarts  map[string]bool
	now        func() time.Time

	// What the DisplayPad's loop reported last, and whether it was ever
	// connected in this process; also guarded by mu.
	pad     displaypad.Status
	padSeen bool

	board     gigabyte.Status
	boardSeen bool

	// kb7Seen: Commander reached the KB7 in this process (see kb7Known);
	// also guarded by mu.
	kb7Seen bool

	// pluginMark is the plugins as the last state event that PluginsChanged
	// queued saw them, as JSON; also guarded by mu.
	pluginMark string

	wake    chan struct{} // capacity 1: SetState signals the worker
	done    chan struct{} // closed by Close
	stopped chan struct{} // closed when the worker has returned

	// bmu guards the batch of saves: between saveBegin and saveEnd the
	// reloads and applies that saves ask for are kept and done once, the
	// strongest of them, so saving several tabs is one apply.
	bmu        sync.Mutex
	batching   bool
	batched    store.Change
	batchTimer *time.Timer

	// qmu serializes pushes to events. It cannot block: under it, a send
	// is only tried without waiting, and a full queue is made room in
	// by receiving without waiting.
	qmu    sync.Mutex
	events chan bridge.Message

	// mixMu guards mixErr, the mixer read error logged last ("" when the
	// last read worked or there was no audio): a failure that repeats every
	// second is logged once.
	mixMu  sync.Mutex
	mixErr string

	// work is the work that runs, which the window hears of in "work"
	// events (work.go); its mutex is its own.
	work *workList
}

// New returns a Service over d and starts its worker; Close stops it.
func New(d Deps) *Service {
	if d.IsFolder == nil {
		d.IsFolder = isFolder
	}
	s := &Service{
		d:       d,
		logPath: d.LogPath,
		st:      supervisor.State{Run: run.Status{Profile: -1}},
		events:  make(chan bridge.Message, eventBuffer),
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
		stopped: make(chan struct{}),

		svcRunning: map[string]bool{},
		svcUntil:   map[string]time.Time{},
		svcStarts:  map[string]bool{},
		now:        time.Now,
	}
	s.work = newWorkList(s.push)
	panics.Go(s.worker)
	mark := folderMark(d.Dir)
	tick := time.NewTicker(watchEvery)
	go func() { defer panics.Log(); s.watch(mark, tick) }()
	return s
}

// watchEvery is how often the configuration folder is looked at for changes
// made outside Commander.
var watchEvery = 2 * time.Second

// watch queues a "state" event when a file of the configuration folder
// changes, so the window shows a file edited by hand, added or removed
// without being asked. It only looks at names, sizes and times. last is the
// folder as New found it: taken there and not here, so that a file written
// before this goroutine first runs still counts as a change.
func (s *Service) watch(last string, t *time.Ticker) {
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
		}
		m := folderMark(s.d.Dir)
		if m == last {
			continue
		}
		last = m
		s.mu.Lock()
		if !s.closed {
			s.pending, s.hasPending = s.st, true
		}
		s.mu.Unlock()
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
}

// folderMark is layout.FolderMark: two marks differ when a TOML file of the
// configuration folder was added, removed or written.
func folderMark(dir string) string { return layout.FolderMark(dir) }

// Close stops the worker; later SetState and Show calls do nothing. It does
// not wait for a Load that is in progress, but it waits for the ticker of
// the "work" events, which sends nothing after. It may be called more than
// once.
func (s *Service) Close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		if s.mouseAgain != nil {
			s.mouseAgain.Stop()
		}
		close(s.done)
	}
	s.mu.Unlock()
	s.work.close()
}

// Events is the channel Serve writes to the window.
func (s *Service) Events() chan bridge.Message { return s.events }

// batchLimit ends a batch of saves whose saveEnd never came (the window
// went away in between), so what was written is not left unapplied.
const batchLimit = time.Minute

// saveBegin starts a batch of saves, see bmu. A batch still open is ended
// first.
func (s *Service) saveBegin() {
	s.saveEnd()
	s.bmu.Lock()
	defer s.bmu.Unlock()
	s.batching, s.batched = true, store.NoChange
	s.batchTimer = time.AfterFunc(batchLimit, func() { defer panics.Log(); s.saveEnd() })
}

// saveEnd ends the batch and does what its saves asked for.
func (s *Service) saveEnd() {
	s.bmu.Lock()
	change, was := s.batched, s.batching
	s.batching, s.batched = false, store.NoChange
	if s.batchTimer != nil {
		s.batchTimer.Stop()
		s.batchTimer = nil
	}
	s.bmu.Unlock()
	if was {
		s.act(change)
	}
}

// changed has Commander reload or apply after a save, now or, in a batch,
// at its end.
func (s *Service) changed(c store.Change) {
	s.bmu.Lock()
	if s.batching {
		s.batched = max(s.batched, c)
		s.bmu.Unlock()
		return
	}
	s.bmu.Unlock()
	s.act(c)
}

func (s *Service) act(c store.Change) {
	switch s.noUpload(c) {
	case store.Reload:
		if s.d.Reload != nil {
			s.d.Reload()
		}
	case store.Apply:
		if s.d.Apply != nil {
			s.d.Apply()
		}
	}
}

func (s *Service) logf(format string, args ...any) {
	if s.d.Logf != nil {
		s.d.Logf(format, args...)
	}
}

// SetState records the supervisor state and has the worker queue a "state"
// event for the window. It returns at once, whatever Load does: only the
// latest state is kept for the worker, so a burst of states becomes one event.
func (s *Service) SetState(st supervisor.State) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.st = st
	if kb7Reached(st) || kb7Refused(st) {
		s.kb7Seen = true
	}
	switch {
	case st.Defaults && st.Err != "":
		s.defaultsErr = st.Err
	case st.Err != s.defaultsErr:
		// The error changed or went: what comes next is not the defaults'.
		s.defaultsErr = ""
	}
	s.noteUnplug(st)
	s.noteSaved(st)
	s.pending, s.hasPending = st, true
	s.mu.Unlock()
	s.work.setKB7(kb7Work(st))
	select {
	case s.wake <- struct{}{}:
	default: // the worker is already signalled
	}
}

// errorFrom says whose error st carries: errorFromDefaults when the state
// marks it as that of work for the defaults, or when it is still the text
// of the last error that was marked so; "" otherwise.
func (s *Service) errorFrom(st supervisor.State) string {
	if st.Err == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if st.Defaults || st.Err == s.defaultsErr {
		return errorFromDefaults
	}
	return ""
}

func (s *Service) worker() {
	defer close(s.stopped)
	for {
		select {
		case <-s.done:
			return
		case <-s.wake:
		}
		s.mu.Lock()
		st, ok := s.pending, s.hasPending
		s.hasPending = false
		s.mu.Unlock()
		if !ok {
			continue
		}
		data, err := json.Marshal(s.state(st))
		if err != nil {
			s.logf("control: state event: %v", err)
			continue
		}
		select {
		case <-s.done:
			return
		default:
		}
		s.push(bridge.Message{Event: "state", Data: data})
	}
}

// Show queues a "show" event: bring the window to the front.
func (s *Service) Show() {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if !closed {
		s.push(bridge.Message{Event: "show"})
	}
}

// UpdateFound queues an "update" event with what the update call answers
// now: a check found an update, or an install cleared the offer, and the
// window shows it without asking.
func (s *Service) UpdateFound() {
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return
	}
	data, err := json.Marshal(s.update())
	if err != nil {
		s.logf("control: update event: %v", err)
		return
	}
	s.push(bridge.Message{Event: "update", Data: data})
}

// push queues m; when the queue is full the oldest event is dropped.
func (s *Service) push(m bridge.Message) {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	for {
		select {
		case s.events <- m:
			return
		default:
		}
		select {
		case <-s.events:
		default:
		}
	}
}

// DropEvents empties the event queue. Commander calls it when a new window
// connects: what was queued while no window was there (a "show" among it)
// is stale, and the new page asks for the state itself.
func (s *Service) DropEvents() {
	s.qmu.Lock()
	defer s.qmu.Unlock()
	for {
		select {
		case <-s.events:
		default:
			return
		}
	}
}

// ProgressText is the line for how far the work on the keyboard is, as the
// window's progress bar, its title bar and the tray tooltip show it; "" when
// p reports nothing or a stage this Commander has no line for. A count names
// the picture or profile being worked on, which is one more than those done.
// It names the KB7 by its product's name; ProgressTextFor names it as n.
func ProgressText(p apply.Progress) string {
	return ProgressTextFor(p, kb7ProductName)
}

// ProgressTextFor is ProgressText with the KB7 named as n
// (module.DeviceName): "Sending pictures to My board: 7 of 13".
func ProgressTextFor(p apply.Progress, n module.DeviceName) string {
	at := min(p.Done+1, p.Total)
	switch p.Stage {
	case apply.StagePictures:
		return fmt.Sprintf("Sending pictures to %s: %d of %d", n.InSentence(), at, p.Total)
	case apply.StageButtons:
		return fmt.Sprintf("Saving buttons: profile %d of %d", at, p.Total)
	case apply.StageStored:
		return "Saving lighting and names"
	case apply.StageDefaults:
		return fmt.Sprintf("Restoring default settings: profile %d of %d", at, p.Total)
	case apply.StageFinishing:
		return "Finishing"
	}
	return ""
}

// StatusText is what Commander is doing, in words, for the tray tooltip and
// the window. While it works on the keyboard and the work has reported how
// far it is, that is the line of ProgressText. It names the KB7 by its
// product's name; StatusTextFor names it as n.
func StatusText(st supervisor.State) string {
	return StatusTextFor(st, kb7ProductName)
}

// StatusTextFor is StatusText with the KB7 named as n (module.DeviceName):
// "KB7 not connected" and "Saving to the KB7", or "My board not connected"
// and "Saving to My board" for a KB7 the user named My board.
func StatusTextFor(st supervisor.State, n module.DeviceName) string {
	switch st.Phase {
	case supervisor.Starting:
		return "Starting"
	case supervisor.Running:
		switch {
		case st.Reloading:
			// The keyboard is away because of a reload, not unplugged.
			return "Working on " + n.InSentence()
		case st.Run.Waiting == "keyboard":
			return n.Bare() + " not connected"
		case st.Run.Waiting == "Swarm II":
			return "Waiting for Swarm II to close"
		case st.Run.Waiting == run.WaitReplug, st.Run.Waiting == run.WaitIncomplete:
			return replugText(n)
		case st.Run.Waiting == run.WaitFirmware:
			return notInUseText(n)
		case st.Run.Waiting != "":
			return "Waiting for " + st.Run.Waiting
		case st.Run.Name != "":
			return st.Run.Name
		case st.Run.Profile >= 0:
			// Commander counts the profiles from 0, the user from 1.
			return fmt.Sprintf("Profile %d", st.Run.Profile+1)
		}
		return "Starting"
	case supervisor.Applying:
		if text := ProgressTextFor(st.Progress, n); text != "" {
			return text
		}
		if st.Defaults {
			// Work for the defaults: nothing may be put on the keyboard.
			return "Working on " + n.InSentence()
		}
		return "Saving to " + n.InSentence()
	case supervisor.Failed:
		return n.Bare() + " error"
	case supervisor.Stopped:
		return "Stopped"
	case supervisor.Resting:
		// What is on the keyboard while Commander leaves it alone: its
		// defaults, which were restored, whatever something else left on
		// it, or what a factory reset left.
		switch st.RestKind {
		case defaults.RestAsIs:
			return notInUseText(n)
		case defaults.RestFactory:
			return n.Bare() + " on factory settings"
		}
		return n.Bare() + " on default settings"
	}
	return st.Phase.String()
}

type keyboardInfo struct {
	Connected bool   `json:"connected"`
	Waiting   string `json:"waiting"`
	Profile   int    `json:"profile"`
	Name      string `json:"name"`
	Game      string `json:"game"` // the active game profile, "" for Desktop
	// Rest: Commander leaves the keyboard alone until the Commander
	// profiles are put back.
	Rest bool `json:"rest"`
	// RestKind says how that began: defaults.RestDefaults (the defaults were
	// restored), defaults.RestAsIs (the keyboard was kept as it is),
	// defaults.RestFactory (the keyboard was factory reset) or "".
	RestKind string `json:"restKind"`
	// Changed: the keyboard no longer has the Commander profiles, and the
	// user has not chosen yet what to do.
	Changed bool `json:"changed"`
	// ChangedBy says why: defaults.ChangedFound, defaults.ChangedUnfinished
	// or "" (see supervisor.State.ChangedBy).
	ChangedBy string `json:"changedBy"`
	// Owed: a save did not reach the KB7, and Commander writes it once the
	// KB7 answers (supervisor.State.Owed); never at rest. Left out while
	// false, as are the five after it while empty.
	Owed bool `json:"owed,omitempty"`
	// SaveError is why the last save to the KB7 failed, as one line without
	// a lead, NoAnswer that it failed because the KB7 did not answer,
	// NotConnected that no KB7 was connected, or more than one, and
	// Unsupported that Commander doesn't support its firmware.
	SaveError    string `json:"saveError,omitempty"`
	NoAnswer     bool   `json:"noAnswer,omitempty"`
	NotConnected bool   `json:"notConnected,omitempty"`
	Unsupported  bool   `json:"unsupported,omitempty"`
	// SaveFails counts the saves asked for that failed since Commander
	// started: the window's work dialog shows each new one.
	SaveFails int `json:"saveFails,omitempty"`
	// Unplug is UnplugTextFor while the error is one that unplugging the KB7
	// solves and the KB7 has not been in use since (Service.unplugAdvice);
	// left out otherwise.
	Unplug string `json:"unplug,omitempty"`
	// Saved is the outcome of the last save to the KB7 that worked, as one
	// line (SavedTextFor), until new work on the KB7 starts; SavedCount
	// counts those saves, so the window tells a new one from the one it
	// showed. Both are left out while empty.
	Saved      string `json:"saved,omitempty"`
	SavedCount int    `json:"savedCount,omitempty"`
	// ScreenOff is the screen timeout the KB7 has, in minutes, as the loop
	// read or wrote it since the keyboard was opened; 0 while not known.
	ScreenOff int `json:"screenOff"`
	// ScreenFailed is run.ScreenReadFailed, run.ScreenWriteFailed or "":
	// what failed of the screen timeout since the keyboard was opened.
	ScreenFailed string `json:"screenFailed"`
}

// kb7Info is what devices/kb7/settings.toml saves.
type kb7Info struct {
	// ScreenOffAfter is the saved screen timeout in minutes; 0 when none
	// is saved and the KB7 is left as it is.
	ScreenOffAfter int `json:"screenOffAfter"`
	// Places is how many game profiles the KB7 holds, and InUse how many
	// are on it, for the count on its page (docs/design/one-profile.md).
	Places int `json:"places"`
	InUse  int `json:"inUse"`
}

type profileInfo struct {
	Number  int    `json:"number"`
	Name    string `json:"name"`
	File    string `json:"file"`
	Buttons int    `json:"buttons"`
	Lit     bool   `json:"lit"`
}

type gameInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Program string `json:"program"`
	KB7     *int   `json:"kb7"`
	File    string `json:"file"`
}

type desktopInfo struct {
	Name string `json:"name"`
	KB7  int    `json:"kb7"`
}

// progressInfo is how far the work on the keyboard is. Total is 0 for a
// stage without a count; Text is the line of ProgressText.
type progressInfo struct {
	Stage string `json:"stage"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Text  string `json:"text"`
}

// errorFromDefaults is stateInfo.ErrorFrom for an error of work for the
// defaults.
const errorFromDefaults = "defaults"

// deviceInfo is a device of the sidebar.
type deviceInfo struct {
	ID        string `json:"id"`        // "kb7", "g703"
	Name      string `json:"name"`      // "KB7", "G703", or the name the user gave it
	Known     bool   `json:"known"`     // it has a place in the sidebar
	Connected bool   `json:"connected"` // Commander reaches it
	// Renamed: Name is the one the user gave the device, which texts use
	// without "the" (docs/UI-TEXT.md); left out for the product's name.
	Renamed bool `json:"renamed,omitempty"`
	// Status and Tone are the line under a device module's entry and its
	// color ("connected" and "ok", "not connected" and "warm"); left out
	// for the KB7, which is not a module yet and whose line the window
	// makes.
	Status string `json:"status,omitempty"`
	Tone   string `json:"tone,omitempty"`
	// Held: another program has the device and Commander cannot use it
	// (Base Camp, for the DisplayPad). The window marks its row with the
	// warning triangle and the words its page gives for it.
	Held       bool     `json:"held,omitempty"`
	Refused    []string `json:"refused,omitempty"`
	Unanswered bool     `json:"unanswered,omitempty"`
}

// moduleInfo is a device module built in, for Settings and the device's
// page.
type moduleInfo struct {
	ID string `json:"id"`
	// Name is the device's name: the one the user gave it, else
	// Product.
	Name    string `json:"name"`
	Product string `json:"product"` // the product's type name: "DisplayPad"
	Lead    string `json:"lead"`    // the device page's lead line
	On      bool   `json:"on"`
	Renamed bool   `json:"renamed"` // the user gave it a name
	// Buttons: the device has buttons per game profile, which buttons
	// can be moved or copied to.
	Buttons bool `json:"buttons"`
}

type stateInfo struct {
	Version string `json:"version"`
	Phase   string `json:"phase"`
	Status  string `json:"status"`
	Failed  bool   `json:"failed"`
	Error   string `json:"error"`
	// ErrorFrom says whose Error it is: errorFromDefaults for the outcome
	// of work for the defaults, for as long as that error stays (see
	// Service.errorFrom), "" for anything else and without an error. The
	// window uses it to show an error only where it belongs.
	ErrorFrom string `json:"errorFrom"`
	// Progress is set while Commander works on the keyboard and the work
	// has said how far it is, and left out otherwise.
	Progress *progressInfo `json:"progress,omitempty"`
	// Reloading is set while the KB7 is away because Commander reloaded
	// its configuration (supervisor.State.Reloading), and left out
	// otherwise. The window holds the page meanwhile, as while Applying.
	Reloading bool         `json:"reloading,omitempty"`
	Keyboard  keyboardInfo `json:"keyboard"`
	// Devices are the devices of the sidebar: the KB7 first, while it is
	// switched on and known, then the other device modules that are on, in
	// their order (the G703, the DisplayPad). Making them never opens a
	// device.
	Devices   []deviceInfo  `json:"devices"`
	Folder    string        `json:"folder"`
	LoadError string        `json:"loadError"`
	Profiles  []profileInfo `json:"profiles"`
	Games     []gameInfo    `json:"games"`
	Desktop   desktopInfo   `json:"desktop"`
	KB7       kb7Info       `json:"kb7"`
	// DisplayPad is there when Commander has a DisplayPad loop.
	DisplayPad  *padInfo   `json:"displaypad,omitempty"`
	Motherboard *boardInfo `json:"motherboard,omitempty"`
	// Modules are the device modules built in, switched on or off; left
	// out without Deps.Modules.
	Modules []moduleInfo `json:"modules,omitempty"`
	// Plugins are the plugins found, with their status.
	Plugins []plugin.Info `json:"plugins"`
	// ActiveGame is the game profile that is active now and the device that
	// says so; null while no device follows the game profiles.
	ActiveGame *activeGameInfo `json:"activeGame"`
}

// load is the configuration folder as the window shows it. While the KB7
// is in the window, a folder whose layouts are still in its root shows as
// its first save will write it (store.Load): the KB7's settings per game
// profile, its names from the game profiles. Otherwise it is the folder on
// disk.
func (s *Service) load() (*layout.Config, error) {
	cfg, err := s.d.Load(s.d.Dir)
	if err != nil || !cfg.Legacy || !s.kb7Open() {
		return cfg, err
	}
	return store.Load(s.d.Dir)
}

// profileNameOf is the name the window shows for KB7 profile n: the name of
// the game profile on it (Desktop, else the first in the sidebar's order),
// else the profile's own name on the keyboard; "" for none.
func profileNameOf(cfg *layout.Config, n byte) string {
	if cfg.DesktopProfile() == n {
		return gameswitch.DesktopName(cfg.Desktop)
	}
	for _, g := range cfg.Games {
		if g.KB7 != nil && *g.KB7 == n {
			return g.Name
		}
	}
	for _, p := range cfg.Profiles {
		if p.Number == n {
			return p.Name
		}
	}
	return ""
}

// state is what the window gets for the supervisor's state st. While the
// KB7 is not listed (kb7Listed) nothing of it is in there: the phase, the
// status, the error and the progress are empty, the keyboard is the zero
// one on no profile, and there are no profiles. The game profiles keep the
// KB7 profile they name: the window sends it back as it is.
func (s *Service) state(st supervisor.State) stateInfo {
	kb7 := s.kb7Listed(st)
	out := stateInfo{
		Version:  s.d.Version,
		Keyboard: keyboardInfo{Profile: -1},
		Devices:  []deviceInfo{},
		Folder:   s.d.Dir,
		Profiles: []profileInfo{},
		Games:    []gameInfo{},
		Desktop:  desktopInfo{Name: "Desktop"},
		Plugins:  s.pluginList(),
	}
	if kb7 {
		out.Phase = st.Phase.String()
		name := s.kb7Naming()
		out.Status = StatusTextFor(st, name)
		out.Failed = st.Phase == supervisor.Failed
		out.Reloading = st.Phase == supervisor.Running && st.Reloading
		out.Error = st.Err
		out.Keyboard = keyboardInfo{
			Connected: st.Phase == supervisor.Running && st.Run.Waiting == "",
			Waiting:   st.Run.Waiting,
			Profile:   st.Run.Profile,
			Name:      st.Run.Name,
			Game:      st.Run.Game,
			Rest:      st.Rest,
			RestKind:  st.RestKind,
			Changed:   st.Changed,
			ChangedBy: st.ChangedBy,
			SaveFails: st.SaveFails,
			Unplug:    s.unplugAdvice(st, name),
		}
		out.Keyboard.Saved, out.Keyboard.SavedCount = s.savedLine(name)
		if !st.Rest {
			// At rest nothing goes to the keyboard, and nothing is owed.
			out.Keyboard.Owed, out.Keyboard.SaveError, out.Keyboard.NoAnswer, out.Keyboard.NotConnected, out.Keyboard.Unsupported = st.Owed, st.SaveErr, st.NoAnswer, st.NotConnected, st.Unsupported
		}
		out.ErrorFrom = s.errorFrom(st)
		if out.Keyboard.Connected {
			out.Keyboard.ScreenOff, out.Keyboard.ScreenFailed = st.Run.ScreenOff, st.Run.ScreenFailed
		}
		entry := deviceInfo{ID: deviceKB7, Name: name.Name, Renamed: name.Given, Known: true, Connected: out.Keyboard.Connected}
		if kb7Refused(st) {
			entry.refuse(name, st.Run.Refusal)
		}
		out.Devices = append(out.Devices, entry)
		if text := ProgressTextFor(st.Progress, name); text != "" && st.Phase == supervisor.Applying {
			out.Progress = &progressInfo{Stage: st.Progress.Stage, Done: st.Progress.Done, Total: st.Progress.Total, Text: text}
		}
	}
	if s.mouseOwner() != nil {
		out.Devices = append(out.Devices, s.mouseEntry(s.mouseNow()))
	}
	var pad displaypad.Status
	padOn := s.padOn()
	if padOn {
		s.mu.Lock()
		ps, seen := s.pad, s.padSeen
		s.mu.Unlock()
		out.Devices = append(out.Devices, s.padEntry(ps, seen))
		pi := padState(s.d.Dir, ps)
		out.DisplayPad = &pi
		pad = ps
	}
	if _, m, ok := s.boardOwner(); ok {
		s.mu.Lock()
		st, seen := s.board, s.boardSeen
		s.mu.Unlock()
		out.Devices = append(out.Devices, s.boardEntry(m, st, seen))
		bi := boardState(s.d.Dir, st, m)
		out.Motherboard = &bi
	}
	out.ActiveGame = activeGame(out.Keyboard, kb7, pad, padOn)
	out.Modules = s.modules()
	cfg, err := s.load()
	if err != nil {
		out.LoadError = err.Error()
		return out
	}
	if kb7 {
		for _, p := range cfg.Profiles {
			out.Profiles = append(out.Profiles, profileInfo{
				Number: int(p.Number), Name: profileNameOf(cfg, p.Number), File: p.File,
				Buttons: len(p.Buttons), Lit: p.Light != nil,
			})
		}
		// By slot, as the keyboard has them; the folder lists them by file name.
		sort.SliceStable(out.Profiles, func(i, j int) bool { return out.Profiles[i].Number < out.Profiles[j].Number })
		out.KB7.ScreenOffAfter = cfg.KB7.ScreenOffAfter
		p := s.kb7PlacesOf(cfg, nil)
		out.KB7.Places, out.KB7.InUse = p.Max, len(p.Taken)
	}
	for _, g := range cfg.Games {
		gi := gameInfo{ID: gameID(cfg, g), Name: g.Name, Program: g.Program, File: g.File}
		if g.KB7 != nil {
			n := int(*g.KB7)
			gi.KB7 = &n
		}
		out.Games = append(out.Games, gi)
	}
	out.Desktop.KB7 = int(cfg.DesktopProfile())
	if cfg.Desktop != nil && cfg.Desktop.Name != "" {
		out.Desktop.Name = cfg.Desktop.Name
	}
	return out
}

type settingsInfo struct {
	StartWithWindows bool   `json:"startWithWindows"`
	CheckUpdates     bool   `json:"checkUpdates"`
	Theme            string `json:"theme"`
	// Follow is the device whose own profile changes switch the game
	// profile: gameswitch.LeadNone or LeadKB7.
	Follow string `json:"follow"`
	// FollowDevices are the devices offered for it besides None.
	FollowDevices []followDevice `json:"followDevices"`
	Folder        string         `json:"folder"`
	LogPath       string         `json:"logPath"`
	Portable      bool           `json:"portable"`
	// BatteryTray is the device of the battery icon, "" for Off;
	// BatteryDevices are the devices offered besides Off.
	BatteryTray    string          `json:"batteryTray"`
	BatteryDevices []BatteryDevice `json:"batteryDevices"`
	// BatteryOwnIcon says that the battery has an icon of its own; without
	// it Commander's icon turns into the battery.
	BatteryOwnIcon bool `json:"batteryOwnIcon"`
	// LogDetail is the level of the log: "normal" or "detailed".
	LogDetail string `json:"logDetail"`
	// LogLimitMB is the most the logs may take together, in MB; LogNoLimit
	// says "No limit" is on, which keeps the value for when it is cleared.
	// LogUsedMB is what they take now in whole MB, 0 under 1 MB.
	LogLimitMB int  `json:"logLimitMB"`
	LogNoLimit bool `json:"logNoLimit"`
	LogUsedMB  int  `json:"logUsedMB"`
	// SideWidth is the width of the window's sidebar in CSS pixels, with
	// the limits a drag keeps to and the default a double click puts back.
	SideWidth        int `json:"sideWidth"`
	SideWidthMin     int `json:"sideWidthMin"`
	SideWidthMax     int `json:"sideWidthMax"`
	SideWidthDefault int `json:"sideWidthDefault"`
	// SideStatusText says that each device's row in the sidebar shows its
	// status as a word after its name.
	SideStatusText bool `json:"sideStatusText"`
	// LogError is the sentence for a log that could not be opened, as the
	// tray's balloon says it; absent while the log works.
	LogError string `json:"logError,omitempty"`
}

// LogFailedText is the sentence that says the log could not be written, with
// the reason err gives. The tray's balloon and the window's Settings say it
// alike.
func LogFailedText(err error) string { return "The log can't be written: " + err.Error() }

type updateInfo struct {
	Current   string `json:"current"`
	Available string `json:"available"`
	URL       string `json:"url"`
	// Updated is the sentence for a Commander that started after an update,
	// as the tray's balloon says it; absent otherwise.
	Updated string `json:"updated,omitempty"`
}

// UpdatedText is the sentence that says Commander started after an update to
// version v. The tray's balloon and the window's Updates page say it alike.
func UpdatedText(v string) string { return "Commander updated to " + v }

func validTheme(t string) bool { return t == "system" || t == "light" || t == "dark" }

func (s *Service) settings() (settingsInfo, error) {
	auto, err := s.d.Autostart()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	upd, err := s.d.CheckUpdates()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	theme, err := s.d.Theme()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	if !validTheme(theme) {
		theme = "system"
	}
	battery, devices, err := s.batterySetting()
	if err != nil {
		return settingsInfo{}, fmt.Errorf("settings: %w", err)
	}
	own := false
	if s.d.BatteryOwnIcon != nil {
		if own, err = s.d.BatteryOwnIcon(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	follow := gameswitch.LeadNone
	if s.d.Follow != nil {
		if follow, err = s.d.Follow(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		if !gameswitch.ValidLead(follow) {
			follow = gameswitch.LeadNone
		}
	}
	detail := appdata.LogNormal
	if s.d.LogDetail != nil {
		if detail, err = s.d.LogDetail(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		if detail != appdata.LogDetailed {
			detail = appdata.LogNormal
		}
	}
	limit, none := appdata.DefaultLogLimitMB, false
	if s.d.LogLimit != nil {
		if limit, none, err = s.d.LogLimit(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	used := 0
	if s.d.LogsSize != nil {
		used = appdata.RoundMB(s.d.LogsSize())
	}
	side := appdata.DefaultSideWidth
	if s.d.SideWidth != nil {
		if side, err = s.d.SideWidth(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
		side = appdata.ClampSideWidth(side)
	}
	words := false
	if s.d.SideStatusText != nil {
		if words, err = s.d.SideStatusText(); err != nil {
			return settingsInfo{}, fmt.Errorf("settings: %w", err)
		}
	}
	logError := ""
	if s.d.LogErr != nil {
		logError = LogFailedText(s.d.LogErr)
	}
	return settingsInfo{LogError: logError, StartWithWindows: auto, CheckUpdates: upd, Theme: theme, Follow: s.followed(follow), FollowDevices: s.followDevices(), Folder: s.d.Dir, LogPath: s.currentLogPath(),
		Portable: s.d.Portable, BatteryTray: battery, BatteryDevices: devices, BatteryOwnIcon: own,
		LogDetail: detail, LogLimitMB: limit, LogNoLimit: none, LogUsedMB: used,
		SideWidth: side, SideWidthMin: appdata.MinSideWidth, SideWidthMax: appdata.MaxSideWidth, SideWidthDefault: appdata.DefaultSideWidth,
		SideStatusText: words}, nil
}

// validLogDetail reports whether l is a level of the log.
func validLogDetail(l string) bool { return l == appdata.LogNormal || l == appdata.LogDetailed }

func (s *Service) update() updateInfo {
	u := updateInfo{Current: s.d.Version}
	if tag, url, ok := s.d.Offered(); ok {
		u.Available, u.URL = tag, url
	}
	if s.d.Updated {
		u.Updated = UpdatedText(s.d.Version)
	}
	return u
}

// noArgs reports whether args hold nothing but, at most, an empty object.
func noArgs(args json.RawMessage) bool {
	a := bytes.TrimSpace(args)
	return len(a) == 0 || string(a) == "null" || string(a) == "{}"
}

// kb7Calls are the calls that work on the KB7 alone: its profiles, buttons,
// lighting, screen, mixer and default settings. They are refused while the
// KB7 is not listed. deviceProfile and saveDeviceProfile are the DisplayPad's
// too, by their device. placeButton and saveDeviceProfiles refuse their KB7
// side themselves. The previews and imports only draw or copy a file, and
// the game profiles are every device's: those are not refused.
var kb7Calls = map[string]bool{
	"deviceProfile": true, "saveDeviceProfile": true,
	"deviceLight": true, "saveDeviceLight": true, "lightFrames": true,
	"mixer":       true,
	"profileInfo": true, "duplicateProfile": true, "newProfile": true, "deleteProfile": true,
	"saveScreen": true,
	"defaults":   true, "restoreDefaults": true, "putProfilesBack": true, "keepAsIs": true, "saveDefaultsAgain": true, "factoryReset": true,
	"saveToKB7": true,
}

// Handle answers one call; it is a bridge.Handler. The call is running work
// until it is answered (work.go).
func (s *Service) Handle(ctx context.Context, call string, args json.RawMessage) (out any, err error) {
	end := s.work.begin(deviceArg(args), call)
	defer end()
	return s.logged(call, args, func() (any, error) {
		if kb7Calls[call] && !isPad(args) {
			return s.kb7Call(call, func() (any, error) { return s.handle(ctx, call, args) })
		}
		return s.handle(ctx, call, args)
	})
}

// logged runs a call and writes its log lines. A call that panics is logged
// as that, never as one that worked; the panic goes on unchanged.
func (s *Service) logged(call string, args json.RawMessage, run func() (any, error)) (out any, err error) {
	began := time.Now()
	returned := false
	defer func() {
		if !returned {
			s.logPanic(call, time.Since(began))
			return
		}
		s.logCall(call, time.Since(began), out, err)
	}()
	detailAsked(call, args)
	defer func() {
		if returned {
			detailAnswered(call, out, err)
		}
	}()
	out, err = run()
	returned = true
	return out, err
}

// handle answers one call, after Handle's check of the KB7's.
func (s *Service) handle(ctx context.Context, call string, args json.RawMessage) (any, error) {
	switch call {
	case "alive":
		// The window's check that Commander answers; it reads nothing.
		return nil, nil
	case "state":
		s.mu.Lock()
		st := s.st
		s.mu.Unlock()
		// The window asks for the state when it opens: the sidebar learns
		// from a check whether the mouse is there.
		s.checkMouse()
		if s.d.Plugins != nil {
			s.d.Plugins.Refresh() // a plugin folder added since
		}
		return s.state(st), nil
	case "settings":
		return s.settings()
	case "saveSettings":
		var a struct {
			StartWithWindows *bool   `json:"startWithWindows"`
			CheckUpdates     *bool   `json:"checkUpdates"`
			Theme            *string `json:"theme"`
			BatteryTray      *string `json:"batteryTray"`
			BatteryOwnIcon   *bool   `json:"batteryOwnIcon"`
			Follow           *string `json:"follow"`
			LogDetail        *string `json:"logDetail"`
			LogLimitMB       *int    `json:"logLimitMB"`
			LogNoLimit       *bool   `json:"logNoLimit"`
			SideWidth        *int    `json:"sideWidth"`
			SideStatusText   *bool   `json:"sideStatusText"`
		}
		if !noArgs(args) {
			if err := json.Unmarshal(args, &a); err != nil {
				return nil, fmt.Errorf("saveSettings: bad arguments: %w", err)
			}
		}
		if a.Theme != nil && !validTheme(*a.Theme) {
			return nil, fmt.Errorf("saveSettings: unknown theme %q", *a.Theme)
		}
		if a.BatteryTray != nil {
			if err := s.checkBatteryTray(*a.BatteryTray); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.Follow != nil && !gameswitch.ValidLead(*a.Follow) {
			return nil, fmt.Errorf("saveSettings: unknown device to follow %q", *a.Follow)
		}
		if a.Follow != nil && s.d.SetFollow == nil {
			return nil, fmt.Errorf("saveSettings: following a device is not available")
		}
		if a.BatteryOwnIcon != nil && s.d.SetBatteryOwnIcon == nil {
			return nil, fmt.Errorf("saveSettings: the battery icon is not available")
		}
		if a.LogDetail != nil && !validLogDetail(*a.LogDetail) {
			return nil, fmt.Errorf("saveSettings: unknown log detail %q", *a.LogDetail)
		}
		if a.LogDetail != nil && s.d.SetLogDetail == nil {
			return nil, fmt.Errorf("saveSettings: the log detail is not available")
		}
		if a.LogLimitMB != nil && !appdata.ValidLogLimit(*a.LogLimitMB) {
			return nil, fmt.Errorf("saveSettings: a log limit of %d MB is outside %d to %d MB", *a.LogLimitMB, appdata.MinLogLimitMB, appdata.MaxLogLimitMB)
		}
		if (a.LogLimitMB != nil && s.d.SetLogLimit == nil) || (a.LogNoLimit != nil && s.d.SetLogNoLimit == nil) {
			return nil, fmt.Errorf("saveSettings: the log limit is not available")
		}
		if a.SideWidth != nil && s.d.SetSideWidth == nil {
			return nil, fmt.Errorf("saveSettings: the sidebar's width is not available")
		}
		if a.SideStatusText != nil && s.d.SetSideStatusText == nil {
			return nil, fmt.Errorf("saveSettings: the sidebar's status words are not available")
		}
		if a.StartWithWindows != nil {
			if err := s.d.SetAutostart(*a.StartWithWindows); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.CheckUpdates != nil {
			if err := s.d.SetCheckUpdates(*a.CheckUpdates); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.Theme != nil {
			if err := s.d.SetTheme(*a.Theme); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.BatteryTray != nil {
			if err := s.saveBatteryTray(*a.BatteryTray); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.BatteryOwnIcon != nil {
			if err := s.d.SetBatteryOwnIcon(*a.BatteryOwnIcon); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.Follow != nil {
			if err := s.d.SetFollow(*a.Follow); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.LogDetail != nil {
			if err := s.d.SetLogDetail(*a.LogDetail); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.LogLimitMB != nil {
			if err := s.d.SetLogLimit(*a.LogLimitMB); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.LogNoLimit != nil {
			if err := s.d.SetLogNoLimit(*a.LogNoLimit); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.SideWidth != nil {
			// A width outside the limits is held to them.
			if err := s.d.SetSideWidth(appdata.ClampSideWidth(*a.SideWidth)); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		if a.SideStatusText != nil {
			if err := s.d.SetSideStatusText(*a.SideStatusText); err != nil {
				return nil, fmt.Errorf("saveSettings: %w", err)
			}
		}
		return s.settings()
	case "update":
		return s.update(), nil
	case "checkUpdate":
		if err := s.d.CheckNow(ctx); err != nil {
			return nil, fmt.Errorf("checkUpdate: %w", err)
		}
		return s.update(), nil
	case "installUpdate":
		if err := s.d.Install(ctx); err != nil {
			return nil, fmt.Errorf("installUpdate: %w", err)
		}
		return s.update(), nil
	case "deviceProfile":
		if isPad(args) {
			return s.padCall(call, args, s.padProfile)
		}
		return s.deviceProfile(args)
	case "saveDeviceProfile":
		if isPad(args) {
			return s.padCall(call, args, s.savePadProfile)
		}
		return s.saveDeviceProfile(args)
	case "saveDisplayPad":
		return s.padCall(call, args, s.saveDisplayPad)
	case "saveMotherboard":
		return s.saveMotherboard(ctx, args)
	case "renderLockPicture":
		return s.renderLockPicture(args)
	case "placeButton":
		return s.placeButton(args)
	case "saveDeviceProfiles":
		return s.saveDeviceProfiles(args)
	case "renderButton":
		return s.renderButton(args)
	case "importPicture":
		return s.importPicture(args)
	case "importFont":
		return s.importFont(args)
	case "lightingInfo":
		return lightingInfo(), nil
	case "deviceLight":
		return s.deviceLight(args)
	case "saveDeviceLight":
		return s.saveDeviceLight(args)
	case "lightFrames":
		return s.lightFrames(args)
	case "gameProfile":
		return s.gameProfile(args)
	case "saveBegin":
		s.saveBegin()
		return map[string]any{"ok": true}, nil
	case "saveEnd":
		s.saveEnd()
		return map[string]any{"ok": true}, nil
	case "saveGameProfile":
		return s.saveGameProfile(args)
	case "deleteGameProfile":
		return s.deleteGameProfile(args)
	case "setDefaultProfile":
		return s.setDefaultProfile(args)
	case "keptGameProfiles":
		return s.keptGameProfiles()
	case "loadGameProfile":
		return s.loadGameProfile(args)
	case "runningPrograms":
		return s.runningPrograms()
	case "mixer":
		return s.mixer(), nil
	case "profileInfo":
		return s.profileInfo(args)
	case "duplicateProfile":
		return s.duplicateProfile(args)
	case "newProfile":
		return s.newProfile()
	case "deleteProfile":
		return s.deleteProfile(args)
	case "saveScreen":
		return s.saveScreen(args)
	case "defaults":
		return s.defaultsInfo(args)
	case "restoreDefaults":
		return s.defaultsRequest(call, args, s.d.RestoreDefaults)
	case "putProfilesBack":
		return s.defaultsRequest(call, args, s.d.PutProfilesBack)
	case "keepAsIs":
		return s.defaultsRequest(call, args, s.d.KeepAsIs)
	case "saveDefaultsAgain":
		return s.defaultsRequest(call, args, s.d.SaveDefaultsAgain)
	case "factoryReset":
		if err := defaultsDevice(call, args); err != nil {
			return nil, err
		}
		if err := confirmedReset(args); err != nil {
			return nil, err
		}
		return s.defaultsRequest(call, args, s.d.FactoryReset)
	case "saveToKB7":
		return s.defaultsRequest(call, args, s.d.SaveToKB7)
	case "mouse":
		return s.mouseCall(args)
	case "saveMouse":
		return s.saveMouse(args)
	case "restoreMouseDefaults":
		return s.restoreMouseDefaults(args)
	case "service":
		return s.serviceCall(args)
	case "switchService":
		return s.switchService(args)
	case "serviceHelp":
		return s.serviceHelp(args)
	case "setDevice":
		return s.setDevice(args)
	case "renameDevice":
		return s.renameDevice(args)
	case "plugins":
		return s.pluginsCall()
	case "setPlugin":
		return s.setPlugin(args)
	case "openFolder":
		if err := s.d.Open(s.d.Dir); err != nil {
			return nil, fmt.Errorf("openFolder: %w", err)
		}
		return nil, nil
	case "openLog":
		if err := s.d.Open(s.currentLogPath()); err != nil {
			return nil, fmt.Errorf("openLog: %w", err)
		}
		return nil, nil
	case "folderInfo":
		return s.folderInfo(args)
	case "changeFolder":
		return s.changeFolder(args)
	case "changeLogFolder":
		return s.changeLogFolder(args)
	case "openHelp":
		// The window names no address: Help opens HelpURL only.
		if err := s.d.Open(HelpURL); err != nil {
			return nil, fmt.Errorf("openHelp: %w", err)
		}
		return nil, nil
	case "openProject":
		// The window names no address: the GitHub mark opens ProjectURL only.
		if err := s.d.Open(ProjectURL); err != nil {
			return nil, fmt.Errorf("openProject: %w", err)
		}
		return nil, nil
	}
	return nil, fmt.Errorf("unknown call %q", call)
}
