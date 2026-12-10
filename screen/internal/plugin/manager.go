// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

// The status of a plugin, as Settings shows it.
const (
	StatusRunning = "Running"
	StatusStopped = "Stopped"
	StatusOff     = "Off"
	StatusFailed  = "Could not start: the reason is in the log."
)

// The restart rule: a plugin that exits or writes something that is not
// JSON is started again after RestartWait, at most Restarts times in
// Window; after that it stays stopped.
const (
	RestartWait = 5 * time.Second
	Window      = 5 * time.Minute
	Restarts    = 3
	// Grace is how long a plugin has to end after its input was closed,
	// before it is killed.
	Grace = 2 * time.Second
)

// outQueue is the number of messages that wait for a plugin to read them;
// more are dropped.
const outQueue = 64

// What a plugin may make Commander remember or write. A real id is at most
// action.MaxIDLen characters, so a longer key is cut; the plugins that ship
// with Commander log a few lines a minute, at most.
const (
	// maxKey is the longest key of the log-once map, in characters: a
	// prefix of ours and an id cut at 64.
	maxKey = 96

	// logOnceMax is the most keys a plugin has in the log-once map.
	logOnceMax = 256
	// maxPathShown is the longest path of a plugin in an error, in characters.
	maxPathShown = 200
	// helloLines is the most "offers" lines of one plugin run; a hello may
	// come again and replaces the lists.
	helloLines = 5
	// logMax is the most `log` messages a plugin may write in each logWindow;
	// the rest of the window is dropped.
	logMax    = 100
	logWindow = 10 * time.Second
)

// Errors of SetOn and Action.
var (
	ErrUnknown  = errors.New("there is no such plugin")
	ErrNotAsked = errors.New("the plugin is switched on only after the question was answered")
	ErrNotOn    = errors.New("the plugin is not running")
)

// Options configure a Manager.
type Options struct {
	Dir     string // the configuration folder
	Version string // Commander's version, for the hello
	// Logf gets what happens, and what the plugins log; nil discards it.
	Logf func(format string, args ...any)
	// OnChange is called after anything a user can see changed: a
	// status, a log line, what a plugin offers, a value or a signal. It is
	// called without a lock held, from the Manager's goroutines, and must
	// not wait long. Nil: no calls.
	OnChange func()
	// The restart rule and the stop, for tests; zero: the constants.
	RestartWait, Window, Grace time.Duration
	Restarts                   int
	// Now is the clock of the log limit, for tests; nil: time.Now.
	Now func() time.Time
}

// Info is a plugin as the window shows it.
type Info struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	On      bool    `json:"on"`
	Asked   bool    `json:"asked"`
	Status  string  `json:"status"`
	Log     string  `json:"log"`
	Values  []Named `json:"values"`
	Actions []Named `json:"actions"`
	Signals []Named `json:"signals"`
}

// Manager runs the plugins of one configuration folder.
type Manager struct {
	o Options

	mu      sync.Mutex
	plugins map[string]*plug
	entries map[string]Entry // the settings as last read or written
	closed  bool
}

// plug is one plugin; its fields are guarded by Manager.mu.
type plug struct {
	man     Manifest
	status  string
	lastLog string
	offers  *helloIn // what its last hello offered; nil before one
	values  map[string]Value
	signals map[string]bool
	run     *runner // the goroutine that runs it; nil while off
	out     chan []byte
	logged  map[string]bool // messages logged once, at most logOnceMax
	// loggedFull: the line that says logged is full was written.
	loggedFull bool
	hellos     int // hello messages taken in this run
	// The windows of the log limit: one for `log` messages (guarded by
	// Manager.mu) and one for standard error lines (the same lock).
	logLim rateWindow
	errLim rateWindow
}

// rateWindow counts what is kept in a window of logWindow and what is
// dropped in it. The caller holds the lock that guards it.
type rateWindow struct {
	start   time.Time
	count   int
	dropped int
}

// take says whether one more entry at now is kept (at most logMax per
// window). When a new window begins, flush is the number dropped in the one
// before, which the caller must log.
func (w *rateWindow) take(now time.Time) (keep bool, flush int) {
	if w.start.IsZero() || now.Sub(w.start) >= logWindow {
		flush = w.dropped
		w.start, w.count, w.dropped = now, 0, 0
	}
	if w.count < logMax {
		w.count++
		return true, flush
	}
	w.dropped++
	return false, flush
}

// runner is the goroutine that keeps a plugin running.
type runner struct {
	stop chan struct{} // closed to stop it
	done chan struct{} // closed when it has ended
}

// alive reports whether r still runs its plugin: it was not stopped and
// did not give up.
func alive(r *runner) bool {
	if r == nil {
		return false
	}
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

// New returns a Manager for o.Dir. Nothing runs before Start.
func New(o Options) *Manager {
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.RestartWait <= 0 {
		o.RestartWait = RestartWait
	}
	if o.Window <= 0 {
		o.Window = Window
	}
	if o.Grace <= 0 {
		o.Grace = Grace
	}
	if o.Restarts <= 0 {
		o.Restarts = Restarts
	}
	return &Manager{o: o, plugins: map[string]*plug{}, entries: map[string]Entry{}}
}

func (m *Manager) logf(format string, args ...any) { m.o.Logf(format, args...) }

func (m *Manager) changed() {
	if m.o.OnChange != nil {
		m.o.OnChange()
	}
}

// Start finds the plugins and starts those that are on.
func (m *Manager) Start() {
	entries, err := LoadSettings(m.o.Dir)
	if err != nil {
		m.logf("plugins: %s/%s cannot be read, so every plugin stays off: %v", Folder, SettingsFile, err)
		entries = map[string]Entry{}
	}
	m.mu.Lock()
	m.entries = entries
	m.mu.Unlock()
	m.Refresh()
}

// Refresh looks for plugins again: a new folder is added, and one that is
// gone is dropped unless it runs. A plugin that is on and does not run is
// not started again here; switching it off and on is.
func (m *Manager) Refresh() {
	found, err := Find(m.o.Dir)
	if err != nil {
		m.logf("plugins: %v", err)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	seen := map[string]bool{}
	var start []*plug
	for _, man := range found {
		seen[man.ID] = true
		p := m.plugins[man.ID]
		if p == nil {
			p = &plug{man: man, status: StatusOff, values: map[string]Value{}, signals: map[string]bool{}, logged: map[string]bool{}}
			m.plugins[man.ID] = p
			if e := m.entries[man.ID]; e.On && e.Asked {
				start = append(start, p)
			}
			continue
		}
		if !alive(p.run) {
			p.man = man
		}
	}
	for id, p := range m.plugins {
		if !seen[id] && !alive(p.run) {
			delete(m.plugins, id)
		}
	}
	for _, p := range start {
		m.startLocked(p)
	}
	m.mu.Unlock()
	m.changed()
}

// Close stops every plugin and waits for them to end.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	var runs []*runner
	for _, p := range m.plugins {
		if p.run != nil {
			runs = append(runs, p.run)
			close(p.run.stop)
			p.run = nil
		}
	}
	m.mu.Unlock()
	for _, r := range runs {
		<-r.done
	}
}

// List is every plugin found, by id.
func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Info, 0, len(m.plugins))
	for _, p := range m.plugins {
		e := m.entries[p.man.ID]
		in := Info{
			ID: p.man.ID, Name: p.man.Name, On: e.On && e.Asked, Asked: e.Asked,
			Status: p.status, Log: p.lastLog,
			Values: []Named{}, Actions: []Named{}, Signals: []Named{},
		}
		if p.offers != nil {
			in.Values = append(in.Values, p.offers.Values...)
			in.Actions = append(in.Actions, p.offers.Actions...)
			in.Signals = append(in.Signals, p.offers.Signals...)
		}
		out = append(out, in)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// SetOn switches plugin id on or off and saves that. Switching on needs
// the question answered: answered says the user answered it now, and it
// is remembered. A plugin that is on and stopped is started again.
func (m *Manager) SetOn(id string, on, answered bool) error {
	m.mu.Lock()
	p := m.plugins[id]
	if p == nil || m.closed {
		m.mu.Unlock()
		return ErrUnknown
	}
	e := m.entries[id]
	if on && !e.Asked && !answered {
		m.mu.Unlock()
		return ErrNotAsked
	}
	next := map[string]Entry{}
	for k, v := range m.entries {
		next[k] = v
	}
	ne := Entry{On: on, Asked: e.Asked || (on && answered)}
	next[id] = ne
	if err := SaveSettings(m.o.Dir, next); err != nil {
		m.mu.Unlock()
		return fmt.Errorf("saving %s/%s: %w", Folder, SettingsFile, err)
	}
	m.entries = next
	var wait *runner
	if p.run != nil {
		wait = p.run
		close(p.run.stop)
		p.run = nil
	}
	if !on {
		p.status = StatusOff
		m.logf("plugin %s: switched off", id)
	}
	m.mu.Unlock()
	if wait != nil {
		<-wait.done
	}
	if on {
		m.mu.Lock()
		if !m.closed && p.run == nil && m.entries[id].On {
			m.logf("plugin %s: switched on", id)
			m.startLocked(p)
		}
		m.mu.Unlock()
	}
	m.changed()
	return nil
}

// startLocked starts the goroutine that runs p; m.mu is held.
func (m *Manager) startLocked(p *plug) {
	r := &runner{stop: make(chan struct{}), done: make(chan struct{})}
	p.run = r
	p.lastLog = ""
	go m.supervise(p, r)
}

// setStatus sets p's status unless r no longer runs it, and reports the
// change.
func (m *Manager) setStatus(p *plug, r *runner, status string) {
	m.mu.Lock()
	ok := p.run == r && p.status != status
	if ok {
		p.status = status
	}
	m.mu.Unlock()
	if ok {
		m.changed()
	}
}

// supervise runs p until r is stopped, with the restart rule.
func (m *Manager) supervise(p *plug, r *runner) {
	defer close(r.done)
	defer m.clear(p)
	var restarts []time.Time
	everRan := false
	for {
		if m.once(p, r) {
			everRan = true
		}
		m.clear(p)
		select {
		case <-r.stop:
			return
		default:
		}
		now := time.Now()
		kept := restarts[:0]
		for _, t := range restarts {
			if now.Sub(t) < m.o.Window {
				kept = append(kept, t)
			}
		}
		restarts = kept
		if len(restarts) >= m.o.Restarts {
			status := StatusStopped
			if !everRan {
				status = StatusFailed
			}
			m.logf("plugin %s: stopped after %d restarts in %v", p.man.ID, len(restarts), m.o.Window)
			m.setStatus(p, r, status)
			return
		}
		m.setStatus(p, r, StatusStopped)
		t := time.NewTimer(m.o.RestartWait)
		select {
		case <-r.stop:
			t.Stop()
			return
		case <-t.C:
		}
		restarts = append(restarts, time.Now())
		m.logf("plugin %s: starting it again", p.man.ID)
	}
}

// clear forgets p's values and signals, which are off while it does not
// run.
func (m *Manager) clear(p *plug) {
	m.mu.Lock()
	had := len(p.values) > 0 || len(p.signals) > 0
	p.values, p.signals, p.out = map[string]Value{}, map[string]bool{}, nil
	m.mu.Unlock()
	if had {
		m.changed()
	}
}

// once starts p's program and talks to it until it ends or r is stopped.
// It reports whether the plugin got as far as its hello.
func (m *Manager) once(p *plug, r *runner) bool {
	m.mu.Lock()
	man := p.man
	m.mu.Unlock()
	if man.Err != "" {
		m.logf("plugin %s: %s", man.ID, man.Err)
		return false
	}
	cmd := exec.Command(man.Program, man.Args...)
	cmd.Dir = man.Dir
	hide(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		m.logf("plugin %s: %v", man.ID, err)
		return false
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.logf("plugin %s: %v", man.ID, err)
		return false
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.logf("plugin %s: %v", man.ID, err)
		return false
	}
	if err := cmd.Start(); err != nil {
		m.logf("plugin %s: could not start %s: %v", man.ID, man.Program, err)
		return false
	}
	m.logf("plugin %s: started %s", man.ID, man.Program)
	out := make(chan []byte, outQueue)
	out <- helloOut(m.o.Version)
	m.mu.Lock()
	p.out = out
	p.logged = map[string]bool{}
	p.loggedFull, p.hellos = false, 0
	m.mu.Unlock()
	m.setStatus(p, r, StatusRunning)

	go writeLines(stdin, out)
	errDone := make(chan struct{})
	go func() {
		defer close(errDone)
		m.readErr(p, stderr)
	}()
	lines := make(chan []byte)
	readErr := make(chan error, 1)
	go readLines(stdout, lines, readErr)

	hello := false
	stopped := false
	for {
		select {
		case <-r.stop:
			stopped = true
		case ln, ok := <-lines:
			if !ok {
				err := <-readErr
				if errors.Is(err, bufio.ErrTooLong) {
					m.logf("plugin %s: wrote a line longer than %d bytes; stopping it", man.ID, MaxLine)
					cmd.Process.Kill()
				}
				m.end(p, out)
				m.wait(man.ID, cmd, errDone, false)
				return hello
			}
			got, bad := m.handle(p, ln)
			hello = hello || got
			if bad != "" {
				m.logf("plugin %s: %s; stopping it", man.ID, bad)
				cmd.Process.Kill()
				m.end(p, out)
				go drain(lines)
				m.wait(man.ID, cmd, errDone, true)
				return hello
			}
			continue
		}
		break
	}
	if stopped {
		// Its input is closed; it has Grace to end by itself.
		m.end(p, out)
		t := time.NewTimer(m.o.Grace)
		defer t.Stop()
	wait:
		for {
			select {
			case _, ok := <-lines:
				if !ok {
					break wait
				}
			case <-t.C:
				m.logf("plugin %s: did not end within %v; killing it", man.ID, m.o.Grace)
				cmd.Process.Kill()
				go drain(lines)
				break wait
			}
		}
		m.wait(man.ID, cmd, errDone, true)
	}
	return hello
}

// end stops the messages to p's program: its input is closed once the
// ones queued are written.
func (m *Manager) end(p *plug, out chan []byte) {
	m.mu.Lock()
	if p.out == out {
		p.out = nil
	}
	n := p.logLim.dropped
	p.logLim.dropped = 0
	m.mu.Unlock()
	m.logDropped(p.man.ID, n)
	close(out)
}

// wait waits for the program to end, killing it when it does not within
// Grace, and logs how it ended. quiet leaves out the line of a stop that
// was asked for.
func (m *Manager) wait(id string, cmd *exec.Cmd, errDone <-chan struct{}, quiet bool) {
	t := time.NewTimer(m.o.Grace)
	defer t.Stop()
	select {
	case <-errDone:
	case <-t.C:
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	var err error
	select {
	case err = <-exited:
	case <-time.After(m.o.Grace):
		cmd.Process.Kill()
		err = <-exited
	}
	if !quiet {
		if err != nil {
			m.logf("plugin %s: ended: %v", id, err)
		} else {
			m.logf("plugin %s: ended", id)
		}
	}
}

// writeLines writes the messages of out to w and closes w once out is
// closed. After a write fails the rest are dropped.
func writeLines(w io.WriteCloser, out <-chan []byte) {
	ok := true
	for b := range out {
		if ok {
			if _, err := w.Write(b); err != nil {
				ok = false
			}
		}
	}
	w.Close()
}

// readLines sends the lines of r without their line ends, then closes lines
// after putting the reason the reading ended into errc (nil at the end).
func readLines(r io.Reader, lines chan<- []byte, errc chan<- error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), MaxLine)
	for sc.Scan() {
		lines <- append([]byte(nil), sc.Bytes()...)
	}
	errc <- sc.Err()
	close(lines)
}

func drain(lines <-chan []byte) {
	for range lines {
	}
}

// readErr logs what a plugin writes to its standard error, line by line.
// At most logMax lines per logWindow reach the log; the others are read and
// dropped, so the pipe is always drained.
func (m *Manager) readErr(p *plug, r io.Reader) {
	id := p.man.ID
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), MaxLine)
	for sc.Scan() {
		t := cleanText(sc.Text(), maxLogLine)
		if t == "" {
			continue
		}
		now := m.o.Now()
		m.mu.Lock()
		keep, dropped := p.errLim.take(now)
		m.mu.Unlock()
		m.errDropped(id, dropped)
		if keep {
			m.logf("plugin %s (error output): %s", id, t)
		}
	}
	if errors.Is(sc.Err(), bufio.ErrTooLong) {
		// Written once per run, and not counted against the limit.
		m.logf("plugin %s: a standard error line was longer than %d bytes; the rest of its standard error in this run is not logged", id, MaxLine)
	}
	io.Copy(io.Discard, r)
	m.mu.Lock()
	n := p.errLim.dropped
	p.errLim.dropped = 0
	m.mu.Unlock()
	m.errDropped(id, n)
}

// errDropped logs how many standard error lines of plugin id were dropped;
// none: no line.
func (m *Manager) errDropped(id string, n int) {
	if n > 0 {
		m.logf("plugin %s: %d standard error lines dropped (more than %d in %v)", id, n, logMax, logWindow)
	}
}

// once logs msg the first time key comes up for the current process of p.
// The key is cut and p remembers at most logOnceMax keys;
// once it is full, new keys are not logged, and one line says so.
func (m *Manager) logOnce(p *plug, key, msg string) {
	key = cleanText(key, maxKey)
	m.mu.Lock()
	seen := p.logged[key]
	room := len(p.logged) < logOnceMax
	if !seen && room {
		p.logged[key] = true
	}
	first := !seen && !room && !p.loggedFull
	if first {
		p.loggedFull = true
	}
	m.mu.Unlock()
	switch {
	case seen:
	case room:
		m.logf("plugin %s: %s", p.man.ID, msg)
	case first:
		m.logf("plugin %s: more kinds of message than it can log once each; the rest are not logged", p.man.ID)
	}
}

// short is an id or other string a plugin chose, cut before it goes into a
// key, an error or a log line; shortPath is the same for a path.
func short(s string) string     { return cleanText(s, action.MaxIDLen) }
func shortPath(s string) string { return cleanText(s, maxPathShown) }

// logDropped logs how many `log` messages of plugin id were dropped; none:
// no line.
func (m *Manager) logDropped(id string, n int) {
	if n > 0 {
		m.logf("plugin %s: %d log messages dropped (more than %d in %v)", id, n, logMax, logWindow)
	}
}

// handle acts on one line of a plugin. hello says the line was a hello
// that was taken; bad, when not "", is why the plugin must be stopped.
func (m *Manager) handle(p *plug, ln []byte) (hello bool, bad string) {
	ln = bytes.TrimSpace(ln)
	if len(ln) == 0 {
		return false, ""
	}
	var msg map[string]json.RawMessage
	if err := json.Unmarshal(ln, &msg); err != nil {
		return false, "wrote a line that is not a JSON object"
	}
	if len(msg) != 1 {
		m.logOnce(p, "shape", "a message is one object with one key; ignored")
		return false, ""
	}
	for kind, body := range msg {
		switch kind {
		case "hello":
			return m.hello(p, body)
		case "value":
			m.value(p, body)
		case "signal":
			m.signal(p, body)
		case "log":
			m.log(p, body)
		default:
			m.logOnce(p, "kind "+short(kind), fmt.Sprintf("unknown message %q; ignored", short(kind)))
		}
	}
	return false, ""
}

func (m *Manager) hello(p *plug, body json.RawMessage) (bool, string) {
	var h helloIn
	if err := json.Unmarshal(body, &h); err != nil {
		m.logOnce(p, "hello", "a hello that cannot be read; ignored")
		return false, ""
	}
	if h.Protocol == nil || *h.Protocol != Protocol {
		got := "none"
		if h.Protocol != nil {
			got = fmt.Sprint(*h.Protocol)
		}
		return false, fmt.Sprintf("speaks protocol %s, Commander speaks %d", got, Protocol)
	}
	h.Values = m.named(p, "value", h.Values)
	h.Actions = m.named(p, "action", h.Actions)
	h.Signals = m.named(p, "signal", h.Signals)
	m.mu.Lock()
	changed := !reflect.DeepEqual(p.offers, &h)
	p.offers = &h
	// The lists are replaced: what is no longer offered is forgotten.
	for id := range p.values {
		if !listed(h.Values, id) {
			delete(p.values, id)
			changed = true
		}
	}
	for id := range p.signals {
		if !listed(h.Signals, id) {
			delete(p.signals, id)
			changed = true
		}
	}
	p.hellos++
	say := p.hellos <= helloLines
	m.mu.Unlock()
	if say {
		m.logf("plugin %s: offers %d values, %d actions, %d signals", p.man.ID, len(h.Values), len(h.Actions), len(h.Signals))
	} else {
		m.logOnce(p, "hellos", "sends hello again and again; the rest are not logged")
	}
	if changed {
		m.changed()
	}
	return true, ""
}

// listed reports whether list has id.
func listed(list []Named, id string) bool {
	for _, n := range list {
		if n.ID == id {
			return true
		}
	}
	return false
}

// named keeps the entries of a hello list with a valid id, once each, and
// gives each a name.
func (m *Manager) named(p *plug, what string, list []Named) []Named {
	out := []Named{}
	seen := map[string]bool{}
	for _, n := range list {
		if !action.ValidID(n.ID) || seen[n.ID] {
			m.logOnce(p, what+" id "+short(n.ID), fmt.Sprintf("%s id %q is not letters, digits, - and _, or comes twice; left out", what, short(n.ID)))
			continue
		}
		seen[n.ID] = true
		name := cleanText(n.Name, maxName)
		if name == "" {
			name = n.ID
		}
		out = append(out, Named{ID: n.ID, Name: name})
	}
	return out
}

// offered reports whether p's hello lists id in the list what picks.
func offered(p *plug, id string, list func(*helloIn) []Named) bool {
	if p.offers == nil {
		return false
	}
	for _, n := range list(p.offers) {
		if n.ID == id {
			return true
		}
	}
	return false
}

func valuesOf(h *helloIn) []Named  { return h.Values }
func actionsOf(h *helloIn) []Named { return h.Actions }
func signalsOf(h *helloIn) []Named { return h.Signals }

func (m *Manager) value(p *plug, body json.RawMessage) {
	var v valueIn
	if err := json.Unmarshal(body, &v); err != nil {
		m.logOnce(p, "value", "a value that cannot be read; ignored")
		return
	}
	m.mu.Lock()
	known := offered(p, v.ID, valuesOf)
	dir := p.man.Dir
	m.mu.Unlock()
	id := short(v.ID)
	if !known {
		m.logOnce(p, "value id "+id, fmt.Sprintf("value %q is not in its hello; ignored", id))
		return
	}
	var nv Value
	if v.Color != nil {
		c, err := parseColor(*v.Color)
		if err != nil {
			m.logOnce(p, "color "+short(*v.Color), fmt.Sprintf("value %q: %s; the button's color is used", id, err))
		} else {
			nv.Color = &c
		}
	}
	switch {
	case v.Picture != nil:
		path, err := inside(dir, *v.Picture)
		if err != nil {
			m.logOnce(p, "picture "+short(*v.Picture), fmt.Sprintf("value %q: picture refused: %s", id, err))
			return
		}
		nv.Picture = path
	case v.Text != nil:
		nv.Text = cleanText(*v.Text, maxText)
	default:
		m.logOnce(p, "value empty "+id, fmt.Sprintf("value %q has neither text nor picture; ignored", id))
		return
	}
	m.mu.Lock()
	old, had := p.values[v.ID]
	same := had && sameValue(old, nv)
	// A hello may have come since the check above: offered again.
	if !same && p.out != nil {
		if offered(p, v.ID, valuesOf) {
			p.values[v.ID] = nv
		} else {
			same = true // dropped by that hello: nothing stored, nothing changed
		}
	}
	m.mu.Unlock()
	if !same {
		m.changed()
	}
}

func sameValue(a, b Value) bool {
	if a.Text != b.Text || a.Picture != b.Picture || (a.Color == nil) != (b.Color == nil) {
		return false
	}
	return a.Color == nil || *a.Color == *b.Color
}

func (m *Manager) signal(p *plug, body json.RawMessage) {
	var s signalIn
	if err := json.Unmarshal(body, &s); err != nil {
		m.logOnce(p, "signal", "a signal that cannot be read; ignored")
		return
	}
	m.mu.Lock()
	known := offered(p, s.ID, signalsOf)
	changed := known && p.out != nil && p.signals[s.ID] != s.On
	if changed {
		p.signals[s.ID] = s.On
	}
	m.mu.Unlock()
	if !known {
		m.logOnce(p, "signal id "+short(s.ID), fmt.Sprintf("signal %q is not in its hello; ignored", short(s.ID)))
		return
	}
	if changed {
		m.changed()
	}
}

func (m *Manager) log(p *plug, body json.RawMessage) {
	var text string
	if err := json.Unmarshal(body, &text); err != nil {
		m.logOnce(p, "log", "a log message that is not a text; ignored")
		return
	}
	text = cleanText(text, maxLogLine)
	if text == "" {
		return
	}
	now := m.o.Now()
	m.mu.Lock()
	keep, dropped := p.logLim.take(now)
	if keep {
		p.lastLog = text
	}
	m.mu.Unlock()
	m.logDropped(p.man.ID, dropped)
	if !keep {
		return
	}
	m.logf("plugin %s: %s", p.man.ID, text)
	m.changed()
}

// send queues b for plugin id when it runs; a full queue drops it.
func (m *Manager) send(id string, b []byte) error {
	m.mu.Lock()
	p := m.plugins[id]
	if p == nil || p.out == nil {
		m.mu.Unlock()
		return ErrNotOn
	}
	select {
	case p.out <- b:
		m.mu.Unlock()
		return nil
	default:
	}
	m.mu.Unlock()
	m.logOnce(p, "full", "does not read what Commander sends; messages are dropped")
	return nil
}

// Press tells plugin that a button showing its value was pressed (down)
// or released; button is "<device>/<game profile>/<place>". A plugin that
// does not run is not told.
func (m *Manager) Press(plugin, value, button string, down bool) {
	m.send(plugin, pressOut(down, value, button))
}

// Action asks plugin to carry out its action id. It fails when the plugin
// does not run; it does not wait for the plugin.
func (m *Manager) Action(plugin, id string) error {
	m.mu.Lock()
	p := m.plugins[plugin]
	known := p != nil && offered(p, id, actionsOf)
	m.mu.Unlock()
	if p == nil {
		return fmt.Errorf("plugin %s: %w", plugin, ErrUnknown)
	}
	if !known {
		m.logOnce(p, "action id "+id, fmt.Sprintf("action %q is not in its hello; it is sent all the same", id))
	}
	if err := m.send(plugin, actionOut(id)); err != nil {
		return fmt.Errorf("plugin %s: %w", plugin, err)
	}
	return nil
}

// Signals are the signals that are on, as lighting states named
// "<plugin>.<signal>". A plugin that is off or stopped has none on.
func (m *Manager) Signals() map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]bool{}
	for id, p := range m.plugins {
		if p.out == nil {
			continue
		}
		for s, on := range p.signals {
			if on {
				out[id+"."+s] = true
			}
		}
	}
	return out
}
