// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	StatusRunning     = "Running"
	StatusStopped     = "Stopped"
	StatusOff         = "Off"
	StatusFailed      = "Could not start. The reason is in the log."
	StatusNoProgram   = "Could not start. The plugin's program file is missing."
	StatusBadManifest = "Could not start. Commander can't read the plugin's " + ManifestFile + " file."
	StatusRefused     = "Could not start. Windows won't let Commander run the plugin's program."
	StatusQuit        = "Could not start. The plugin's program quit before it finished starting."
	StatusProtocol    = "Could not start. The plugin is made for another version of Commander."
	StatusUnreadable  = "Could not start. The plugin's program sent a message Commander can't read."
	StatusChanged     = "Off. The plugin's files changed since you switched it on. Switch it on again if you trust the new files."
)

const (
	RestartWait = 5 * time.Second
	Window      = 5 * time.Minute
	Restarts    = 3
	Grace       = 2 * time.Second
)

const outQueue = 64

const (
	maxKey = 96

	logOnceMax   = 256
	maxPathShown = 200
	helloLines   = 5
	logMax       = 100
	logWindow    = 10 * time.Second
)

var (
	ErrUnknown   = errors.New("there is no such plugin")
	ErrNotOn     = errors.New("the plugin is not running")
	errNoConsent = errors.New("there is no place to keep the consent")
)

type ConsentStore interface {
	Load() (allowed map[string]string, ignored []string, takenOver bool, err error)
	Save(id, fingerprint string) error
	TakeOver(allowed map[string]string) (taken bool, err error)
}

type Options struct {
	Dir                        string
	Version                    string
	Consent                    ConsentStore
	Logf                       func(format string, args ...any)
	OnChange                   func()
	RestartWait, Window, Grace time.Duration
	Restarts                   int
	Now                        func() time.Time
}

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

type Manager struct {
	o Options

	mu           sync.Mutex
	plugins      map[string]*plug
	entries      map[string]Entry
	allowed      map[string]string
	filesChanged map[string]bool
	closed       bool
}

type plug struct {
	man        Manifest
	status     string
	lastLog    string
	offers     *helloIn
	values     map[string]Value
	signals    map[string]bool
	run        *runner
	out        chan []byte
	logged     map[string]bool
	loggedFull bool
	hellos     int
	logLim     rateWindow
	errLim     rateWindow
}

type rateWindow struct {
	start   time.Time
	count   int
	dropped int
}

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

type runner struct {
	stop chan struct{}
	done chan struct{}
}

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
	return &Manager{o: o, plugins: map[string]*plug{}, entries: map[string]Entry{}, allowed: map[string]string{}, filesChanged: map[string]bool{}}
}

func (m *Manager) logf(format string, args ...any) { m.o.Logf(format, args...) }

func (m *Manager) changed() {
	if m.o.OnChange != nil {
		m.o.OnChange()
	}
}

func (m *Manager) Start() {
	entries, err := LoadSettings(m.o.Dir)
	settingsRead := err == nil
	if err != nil {
		m.logf("plugins: %s/%s cannot be read, so every plugin stays off: %v", Folder, SettingsFile, err)
		entries = map[string]Entry{}
	}
	allowed := map[string]string{}
	takenOver := false
	if m.o.Consent == nil {
		m.logf("plugins: there is no place to keep consents, so no plugin runs")
	} else if got, ignored, over, err := m.o.Consent.Load(); err != nil {
		m.logf("plugins: the consents cannot be read, so no plugin runs (switched on: %s): %v", idList(onIDs(entries)), err)
	} else {
		allowed, takenOver = got, over
		if len(ignored) > 0 {
			m.logf("plugins: the consents of %s were given by another Windows user, on another PC or were changed since; those plugins ask again", idList(ignored))
		}
		if !takenOver && settingsRead {
			takenOver = m.takeOver(entries, allowed)
		} else if !takenOver {
			m.logf("plugins: the plugins switched on before are not taken over now, as %s/%s cannot be read; that is tried again at the next start", Folder, SettingsFile)
		}
	}
	if takenOver {
		entries = m.scrub(entries)
	}
	m.mu.Lock()
	m.entries = entries
	m.allowed = allowed
	m.mu.Unlock()
	m.Refresh()
}

func (m *Manager) takeOver(entries map[string]Entry, allowed map[string]string) bool {
	found := map[string]string{}
	for id, e := range entries {
		if !e.On || !e.Asked || allowed[id] != "" {
			continue
		}
		if !action.ValidID(id) {
			m.logf("plugins: %q in %s/%s is not a plugin id; its yes is not taken over", short(id), Folder, SettingsFile)
			continue
		}
		fp, err := Fingerprint(filepath.Join(m.o.Dir, Folder, id))
		if err != nil {
			m.logf("plugin %s: its yes is not taken over, as its files cannot be fingerprinted, so it asks again when switched on: %v", id, err)
			continue
		}
		found[id] = fp
	}
	taken, err := m.o.Consent.TakeOver(found)
	if err != nil {
		m.logf("plugins: the plugins switched on before (%s) were not taken over, so they do not run now; that is tried again at the next start: %v", idList(mapKeys(found)), err)
		return false
	}
	if !taken {
		if len(found) > 0 {
			m.logf("plugins: the yes in %s/%s of %s is not taken over, as Commander's own settings show no earlier version; those plugins ask again", Folder, SettingsFile, idList(mapKeys(found)))
		}
		return true
	}
	for id, fp := range found {
		allowed[id] = fp
	}
	m.logf("plugins: took over the yes of the plugins switched on before (%s); from now on only a yes kept with Commander's own settings counts", idList(mapKeys(found)))
	return true
}

const maxIDsLogged = 20

func idList(ids []string) string {
	if len(ids) == 0 {
		return "none"
	}
	s := slices.Clone(ids)
	sort.Strings(s)
	more := 0
	if len(s) > maxIDsLogged {
		more = len(s) - maxIDsLogged
		s = s[:maxIDsLogged]
	}
	for i := range s {
		s[i] = short(s[i])
	}
	out := strings.Join(s, ", ")
	if more > 0 {
		out += fmt.Sprintf(" and %d more", more)
	}
	return out
}

func mapKeys(m map[string]string) []string {
	return slices.Collect(maps.Keys(m))
}

func onIDs(entries map[string]Entry) []string {
	var ids []string
	for id, e := range entries {
		if e.On {
			ids = append(ids, id)
		}
	}
	return ids
}

func (m *Manager) scrub(entries map[string]Entry) map[string]Entry {
	out := make(map[string]Entry, len(entries))
	had := false
	for id, e := range entries {
		had = had || e.Asked
		out[id] = Entry{On: e.On}
	}
	if had {
		if err := SaveSettings(m.o.Dir, out); err != nil {
			m.logf("plugins: the yes of older Commanders stays in %s/%s, where it counts for nothing: %v", Folder, SettingsFile, err)
		}
	}
	return out
}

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
			if m.onLocked(man.ID) {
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

func (m *Manager) Reopen() {
	m.mu.Lock()
	m.closed = false
	for _, p := range m.plugins {
		if p.run == nil && m.onLocked(p.man.ID) {
			m.startLocked(p)
		}
	}
	m.mu.Unlock()
	m.changed()
}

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

func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Info, 0, len(m.plugins))
	for _, p := range m.plugins {
		in := Info{
			ID: p.man.ID, Name: p.man.Name, On: m.onLocked(p.man.ID), Asked: m.allowedLocked(p.man.ID),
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

func (m *Manager) allowedLocked(id string) bool { return m.allowed[id] != "" }

func (m *Manager) onLocked(id string) bool { return m.entries[id].On && m.allowedLocked(id) }

func (m *Manager) allow(id, fp string) (undo func(), err error) {
	if m.o.Consent == nil {
		m.logf("plugin %s: not switched on: %v", id, errNoConsent)
		return nil, errNoConsent
	}
	m.mu.Lock()
	prev := m.allowed[id]
	m.mu.Unlock()
	if err := m.o.Consent.Save(id, fp); err != nil {
		m.logf("plugin %s: not switched on, as the consent cannot be saved: %v", id, err)
		return nil, fmt.Errorf("saving the consent of plugin %s: %w", id, err)
	}
	m.mu.Lock()
	m.allowed[id] = fp
	m.mu.Unlock()
	undo = func() {
		m.mu.Lock()
		if m.allowed[id] == fp {
			if prev == "" {
				delete(m.allowed, id)
			} else {
				m.allowed[id] = prev
			}
		}
		m.mu.Unlock()
		if err := m.o.Consent.Save(id, prev); err != nil {
			m.logf("plugin %s: the consent of a switch-on that failed stays saved: %v", id, err)
		}
	}
	return undo, nil
}

type Question struct {
	Files   string `json:"files"`
	Changed bool   `json:"changed"`
}

func (m *Manager) SetOn(id string, on bool, yes string) (*Question, error) {
	m.mu.Lock()
	p := m.plugins[id]
	if p == nil || m.closed {
		m.mu.Unlock()
		return nil, ErrUnknown
	}
	allowed, dir := m.allowed[id], p.man.Dir
	changed := allowed != "" || m.filesChanged[id]
	m.mu.Unlock()
	undo := func() {}
	if on {
		fp, err := Fingerprint(dir)
		switch {
		case err != nil:
			m.logf("plugin %s: not switched on, as its files cannot be fingerprinted: %v", id, err)
			return nil, fmt.Errorf("fingerprinting plugin %s: %w", id, err)
		case fp == allowed:
		case fp == yes:
			u, err := m.allow(id, fp)
			if err != nil {
				return nil, err
			}
			undo = u
		default:
			if yes != "" {
				m.logf("plugin %s: not switched on, as its files changed after the question was asked; it is asked again", id)
			}
			man := readManifest(filepath.Dir(dir), id)
			m.mu.Lock()
			renamed := false
			if m.plugins[id] == p && !alive(p.run) {
				renamed = p.man.Name != man.Name
				p.man = man
				if allowed != "" && m.allowed[id] == allowed {
					delete(m.allowed, id)
					m.filesChanged[id] = true
				}
			}
			m.mu.Unlock()
			if renamed {
				m.changed()
			}
			return &Question{Files: fp, Changed: changed}, nil
		}
	}
	m.mu.Lock()
	if m.plugins[id] != p || m.closed {
		m.mu.Unlock()
		undo()
		return nil, ErrUnknown
	}
	e := m.entries[id]
	next := map[string]Entry{}
	for k, v := range m.entries {
		next[k] = v
	}
	ne := Entry{On: on, Asked: e.Asked}
	next[id] = ne
	if err := SaveSettings(m.o.Dir, next); err != nil {
		m.mu.Unlock()
		undo()
		return nil, fmt.Errorf("saving %s/%s: %w", Folder, SettingsFile, err)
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
	} else if p.status == StatusChanged {
		p.status = StatusOff
	}
	m.mu.Unlock()
	if wait != nil {
		<-wait.done
	}
	if on {
		m.mu.Lock()
		if !m.closed && p.run == nil && m.onLocked(id) {
			m.logf("plugin %s: switched on", id)
			m.startLocked(p)
		}
		m.mu.Unlock()
	}
	m.changed()
	return nil, nil
}

func (m *Manager) startLocked(p *plug) {
	r := &runner{stop: make(chan struct{}), done: make(chan struct{})}
	p.run = r
	p.lastLog = ""
	go func() { defer panics.Log(); m.supervise(p, r) }()
}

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

func (m *Manager) supervise(p *plug, r *runner) {
	defer close(r.done)
	defer m.clear(p)
	var restarts []time.Time
	everRan := false
	cause := ""
	for {
		ran, final, why := m.once(p, r)
		if ran {
			everRan = true
		}
		cause = why
		m.clear(p)
		if final != "" {
			m.mu.Lock()
			own := p.run == r
			if own {
				p.status = final
			}
			m.mu.Unlock()
			m.changed()
			return
		}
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
				if cause != "" {
					status = cause
				}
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

func (m *Manager) clear(p *plug) {
	m.mu.Lock()
	had := len(p.values) > 0 || len(p.signals) > 0
	p.values, p.signals, p.out = map[string]Value{}, map[string]bool{}, nil
	m.mu.Unlock()
	if had {
		m.changed()
	}
}

func (m *Manager) once(p *plug, r *runner) (hello bool, final, cause string) {
	m.mu.Lock()
	man := p.man
	want := m.allowed[man.ID]
	m.mu.Unlock()
	held, err := holdFiles(man.Dir)
	defer func() { release(held) }()
	fp := ""
	if err == nil {
		fp, err = fingerprintFrom(held)
	}
	if err != nil {
		m.logf("plugin %s: not started, as its files cannot be fingerprinted: %v", man.ID, err)
		return false, "", ""
	}
	if want == "" {
		m.logf("plugin %s: not started, as it was not allowed", man.ID)
		return false, StatusOff, ""
	}
	if fp != want {
		m.logf("plugin %s: not started, as its files changed since it was allowed; it stays off until it is switched on again", man.ID)
		m.mu.Lock()
		if m.allowed[man.ID] == want {
			delete(m.allowed, man.ID)
			m.filesChanged[man.ID] = true
		}
		m.mu.Unlock()
		return false, StatusChanged, ""
	}
	man = readManifest(filepath.Dir(man.Dir), man.ID)
	if man.Err != "" {
		m.logf("plugin %s: %s", man.ID, man.Err)
		switch {
		case man.NoProgram:
			return false, "", StatusNoProgram
		case man.Unreadable:
			return false, "", StatusBadManifest
		}
		return false, "", ""
	}
	cmd := exec.Command(man.Program, man.Args...)
	cmd.Dir = man.Dir
	hide(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		m.logf("plugin %s: %v", man.ID, err)
		return false, "", ""
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.logf("plugin %s: %v", man.ID, err)
		return false, "", ""
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.logf("plugin %s: %v", man.ID, err)
		return false, "", ""
	}
	err = cmd.Start()
	release(held)
	held = nil
	if err != nil {
		m.logf("plugin %s: could not start %s: %v", man.ID, man.Program, err)
		return false, "", startCause(err)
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

	go func() { defer panics.Log(); writeLines(stdin, out) }()
	errDone := make(chan struct{})
	go func() {
		defer panics.Log()
		defer close(errDone)
		m.readErr(p, stderr)
	}()
	lines := make(chan []byte)
	readErr := make(chan error, 1)
	go func() { defer panics.Log(); readLines(stdout, lines, readErr) }()

	hello = false
	stopped := false
	for {
		select {
		case <-r.stop:
			stopped = true
		case ln, ok := <-lines:
			if !ok {
				err := <-readErr
				tooLong := errors.Is(err, bufio.ErrTooLong)
				if tooLong {
					m.logf("plugin %s: wrote a line longer than %d bytes; stopping it", man.ID, MaxLine)
					cmd.Process.Kill()
				}
				m.end(p, out)
				exit, killed := m.wait(man.ID, cmd, errDone, false)
				var ee *exec.ExitError
				switch {
				case hello:
				case tooLong:
					cause = StatusUnreadable
				case err == nil && !killed && (exit == nil || errors.As(exit, &ee)):
					cause = StatusQuit
				}
				return hello, "", cause
			}
			got, bad := m.handle(p, ln)
			hello = hello || got
			if bad != "" {
				m.logf("plugin %s: %s; stopping it", man.ID, bad)
				cmd.Process.Kill()
				m.end(p, out)
				go func() { defer panics.Log(); drain(lines) }()
				m.wait(man.ID, cmd, errDone, true)
				if !hello {
					cause = badCause(bad)
				}
				return hello, "", cause
			}
			continue
		}
		break
	}
	if stopped {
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
				go func() { defer panics.Log(); drain(lines) }()
				break wait
			}
		}
		m.wait(man.ID, cmd, errDone, true)
	}
	return hello, "", ""
}

func startCause(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound):
		return StatusNoProgram
	case refusedToRun(err):
		return StatusRefused
	}
	return ""
}

const (
	badNotJSON  = "wrote a line that is not a JSON object"
	badProtocol = "speaks protocol "
)

func badCause(bad string) string {
	if bad == badNotJSON {
		return StatusUnreadable
	}
	if strings.HasPrefix(bad, badProtocol) {
		return StatusProtocol
	}
	return ""
}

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

func (m *Manager) wait(id string, cmd *exec.Cmd, errDone <-chan struct{}, quiet bool) (err error, killed bool) {
	t := time.NewTimer(m.o.Grace)
	defer t.Stop()
	select {
	case <-errDone:
	case <-t.C:
	}
	exited := make(chan error, 1)
	go func() { defer panics.Log(); exited <- cmd.Wait() }()
	select {
	case err = <-exited:
	case <-time.After(m.o.Grace):
		cmd.Process.Kill()
		killed = true
		err = <-exited
	}
	if !quiet {
		if err != nil {
			m.logf("plugin %s: ended: %v", id, err)
		} else {
			m.logf("plugin %s: ended", id)
		}
	}
	return err, killed
}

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
		m.logf("plugin %s: a standard error line was longer than %d bytes; the rest of its standard error in this run is not logged", id, MaxLine)
	}
	io.Copy(io.Discard, r)
	m.mu.Lock()
	n := p.errLim.dropped
	p.errLim.dropped = 0
	m.mu.Unlock()
	m.errDropped(id, n)
}

func (m *Manager) errDropped(id string, n int) {
	if n > 0 {
		m.logf("plugin %s: %d standard error lines dropped (more than %d in %v)", id, n, logMax, logWindow)
	}
}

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

func short(s string) string     { return cleanText(s, action.MaxIDLen) }
func shortPath(s string) string { return cleanText(s, maxPathShown) }

func (m *Manager) logDropped(id string, n int) {
	if n > 0 {
		m.logf("plugin %s: %d log messages dropped (more than %d in %v)", id, n, logMax, logWindow)
	}
}

func (m *Manager) handle(p *plug, ln []byte) (hello bool, bad string) {
	ln = bytes.TrimSpace(ln)
	if len(ln) == 0 {
		return false, ""
	}
	var msg map[string]json.RawMessage
	if err := json.Unmarshal(ln, &msg); err != nil {
		return false, badNotJSON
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
		return false, fmt.Sprintf("%s%s, Commander speaks %d", badProtocol, got, Protocol)
	}
	h.Values = m.named(p, "value", h.Values)
	h.Actions = m.named(p, "action", h.Actions)
	h.Signals = m.named(p, "signal", h.Signals)
	m.mu.Lock()
	changed := !reflect.DeepEqual(p.offers, &h)
	p.offers = &h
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

func listed(list []Named, id string) bool {
	for _, n := range list {
		if n.ID == id {
			return true
		}
	}
	return false
}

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
	if !same && p.out != nil {
		if offered(p, v.ID, valuesOf) {
			p.values[v.ID] = nv
		} else {
			same = true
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

func (m *Manager) Press(plugin, value, button string, down bool) {
	m.send(plugin, pressOut(down, value, button))
}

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
