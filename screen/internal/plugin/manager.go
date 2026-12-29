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
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"

	"github.com/Bananenbaas/commander/screen/internal/panics"
	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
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
	filesUnreadable   = "Commander can't read the plugin's files."
	filesInUse        = "Another program is using the plugin's files."
	StatusFiles       = "Could not start. " + filesUnreadable
	StatusFilesInUse  = "Could not start. " + filesInUse + " Close that program, then turn the plugin off and on again."
	StatusChanged     = "Off. The plugin's files changed since you turned it on. Turn it on again if you trust the new files."
	StatusAsks        = "Off. Commander needs your permission to run this plugin. Turn it on again if you trust it."
)

const (
	RestartWait = 5 * time.Second
	Window      = 5 * time.Minute
	Restarts    = 3
	Grace       = 2 * time.Second
)

const exitNotice = 100 * time.Millisecond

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
	Load() (allowed map[string]string, ignored []string, err error)
	Save(id, fingerprint string) error
}

type Options struct {
	Dir                        string
	UpdateSource               pluginupdate.Source
	Version                    string
	Consent                    ConsentStore
	Confirms                   ConfirmStore
	Logf                       func(format string, args ...any)
	OnChange                   func()
	OnValues                   func()
	RestartWait, Window, Grace time.Duration
	Restarts                   int
	Now                        func() time.Time
}

type Info struct {
	ID         string   `json:"id"`
	Listed     bool     `json:"listed"`
	Installed  string   `json:"installed"`
	Name       string   `json:"name"`
	On         bool     `json:"on"`
	Asked      bool     `json:"asked"`
	Status     string   `json:"status"`
	Unfinished bool     `json:"unfinished,omitempty"`
	Log        string   `json:"log"`
	Values     []Named  `json:"values"`
	Actions    []Named  `json:"actions"`
	Signals    []Named  `json:"signals"`
	Held       []string `json:"held,omitempty"`
	Off        string   `json:"off,omitempty"`
	Unseen     string   `json:"unseen,omitempty"`
}

type Manager struct {
	o       Options
	updates updateState

	mu           sync.Mutex
	plugins      map[string]*plug
	entries      map[string]Entry
	settingsErr  error
	allowed      map[string]string
	asks         bool
	filesChanged map[string]bool
	closed       bool
	valuesAt     time.Time
	valuesWait   *time.Timer
	inView       map[string]shownOn
	dangerous    map[string]*dangers
}

type plug struct {
	man        Manifest
	release    releaseInfo
	status     string
	files      string
	lastLog    string
	offers     *helloIn
	icons      *iconSet
	greeted    bool
	owed       bool
	view       viewSent
	values     map[string]Value
	signals    map[string]bool
	ran        map[string]ranAction
	run        *runner
	latest     *runner
	out        chan []byte
	deaf       bool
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
	stop  chan struct{}
	done  chan struct{}
	hello chan bool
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
	return &Manager{o: o, plugins: map[string]*plug{}, entries: map[string]Entry{}, allowed: map[string]string{}, filesChanged: map[string]bool{}, inView: map[string]shownOn{}, dangerous: map[string]*dangers{}}
}

func (m *Manager) logf(format string, args ...any) { m.o.Logf(format, args...) }

func (m *Manager) changed() {
	if m.o.OnChange != nil {
		m.o.OnChange()
	}
}

func (m *Manager) Start() {
	entries, err := LoadSettings(m.o.Dir)
	if err != nil {
		m.logf("plugins: %s/%s cannot be read, so every plugin stays off: %v", Folder, SettingsFile, err)
		entries = map[string]Entry{}
	}
	allowed, asks := map[string]string{}, false
	if m.o.Consent == nil {
		m.logf("plugins: there is no place to keep consents, so no plugin runs")
	} else if got, ignored, err := m.o.Consent.Load(); err != nil {
		m.logf("plugins: the consents cannot be read, so no plugin runs (switched on: %s): %v", idList(onIDs(entries)), err)
	} else {
		allowed, asks = got, true
		if len(ignored) > 0 {
			m.logf("plugins: the consents of %s were given by another Windows user, on another PC or were changed since; those plugins ask again", idList(ignored))
		}
		entries = m.scrub(entries, allowed)
	}
	m.mu.Lock()
	m.entries, m.settingsErr = entries, err
	m.allowed, m.asks = allowed, asks
	m.mu.Unlock()
	if !m.recoverUpdates() {
		return
	}
	m.loadConfirms()
	m.Refresh()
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

func onIDs(entries map[string]Entry) []string {
	var ids []string
	for id, e := range entries {
		if e.On {
			ids = append(ids, id)
		}
	}
	return ids
}

func (m *Manager) scrub(entries map[string]Entry, allowed map[string]string) map[string]Entry {
	out := make(map[string]Entry, len(entries))
	had := false
	var ask []string
	for id, e := range entries {
		had = had || e.Asked
		out[id] = Entry{On: e.On, Seen: e.Seen, New: e.New}
		if e.On && e.Asked && allowed[id] == "" {
			ask = append(ask, id)
		}
	}
	if len(ask) > 0 {
		m.logf("plugins: the yes of an older Commander for %s counts for nothing; those plugins ask again when they are switched on", idList(ask))
	}
	if had {
		if err := SaveSettings(m.o.Dir, out); err != nil {
			m.logf("plugins: the yes of older Commanders stays in %s/%s, where it counts for nothing: %v", Folder, SettingsFile, err)
		}
	}
	return out
}

func (m *Manager) Refresh() {
	if !m.updates.gate.TryRLock() {
		return
	}
	defer m.updates.gate.RUnlock()
	found, err := Find(m.o.Dir)
	releases := make(map[string]releaseInfo, len(found))
	for _, man := range found {
		releases[man.ID] = m.releaseInfo(man.ID)
	}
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
		info := releases[man.ID]
		p := m.plugins[man.ID]
		if p == nil {
			p = &plug{man: man, status: StatusOff, values: map[string]Value{}, signals: map[string]bool{}, logged: map[string]bool{}}
			p.release = info
			m.plugins[man.ID] = p
			if m.onLocked(man.ID) {
				start = append(start, p)
			} else if m.entries[man.ID].On && m.asks {
				p.status = StatusAsks
			}
			continue
		}
		p.release = info
		if !alive(p.latest) {
			p.man = man
		}
	}
	for id, p := range m.plugins {
		if !seen[id] && !alive(p.latest) {
			delete(m.plugins, id)
		}
	}
	for _, p := range start {
		m.startLocked(p)
	}
	m.mu.Unlock()
	m.readFilesOfOff()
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

func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Info, 0, len(m.plugins))
	for _, p := range m.plugins {
		_, listed := m.updates.catalog.Entries[p.man.ID]
		in := Info{
			Listed: listed, Installed: p.release.installed,
			ID: p.man.ID, Name: p.man.Name, On: m.onLocked(p.man.ID), Asked: m.allowedLocked(p.man.ID),
			Status: p.status, Log: p.lastLog,
			Values: []Named{}, Actions: []Named{}, Signals: []Named{}, Held: m.heldLocked(p.man.ID),
			Off: whyOff(p.status), Unseen: m.unseenLocked(p),
		}
		if p.man.ID == m.updates.broken {
			in.Unfinished = true
			in.Status = unfinished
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

func (m *Manager) onLocked(id string) bool {
	return m.entries[id].On && m.allowedLocked(id) && id != m.updates.broken
}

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
	if !m.updates.gate.TryRLock() {
		return nil, errBusy
	}
	defer m.updates.gate.RUnlock()
	m.mu.Lock()
	p := m.plugins[id]
	if p == nil || m.closed {
		m.mu.Unlock()
		return nil, ErrUnknown
	}
	if id == m.updates.broken {
		m.mu.Unlock()
		return nil, errors.New(unfinished)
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
			return nil, filesError(id, err)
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
			if m.plugins[id] == p && !alive(p.latest) {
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
	p.stopLocked()
	wait := p.latest
	if !on {
		p.status = StatusOff
		m.logf("plugin %s: switched off", id)
	} else if p.status == StatusChanged || p.status == StatusAsks {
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

func (p *plug) stopLocked() {
	if p.run != nil {
		close(p.run.stop)
		p.run = nil
	}
}

func (m *Manager) startLocked(p *plug) {
	r := &runner{stop: make(chan struct{}), done: make(chan struct{}), hello: make(chan bool, 1)}
	p.run, p.latest = r, r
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
		if !ran {
			r.notify(false)
		}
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
	p.values, p.signals, p.ran, p.out = map[string]Value{}, map[string]bool{}, nil, nil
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
		return false, "", filesCause(err)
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
		p.files = fp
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
	p.loggedFull, p.hellos, p.icons = false, 0, nil
	p.greeted, p.deaf = false, false
	p.forgetView()
	m.mu.Unlock()
	m.setStatus(p, r, StatusRunning)

	go func() {
		defer panics.Log()
		writeLines(stdin, out, func(err error) { m.notReading(p, out, err) })
	}()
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
			if got && !hello {
				r.notify(true)
			}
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
		go func() { defer panics.Log(); drain(lines) }()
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
		p.out, p.greeted = nil, false
		p.forgetView()
	}
	id, n := p.man.ID, p.logLim.dropped
	p.logLim.dropped = 0
	m.mu.Unlock()
	m.logDropped(id, n)
	close(out)
}

func (m *Manager) wait(id string, cmd *exec.Cmd, errDone <-chan struct{}, quiet bool) (err error, killed bool) {
	deadline := time.Now().Add(m.o.Grace)
	select {
	case <-errDone:
	case <-time.After(m.o.Grace):
	}
	exited := make(chan error, 1)
	go func() { defer panics.Log(); exited <- cmd.Wait() }()
	select {
	case err = <-exited:
	case <-time.After(max(time.Until(deadline), exitNotice)):
		m.logf("plugin %s: did not end within %v; killing it", id, m.o.Grace)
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

func writeLines(w io.WriteCloser, out <-chan []byte, failed func(error)) {
	ok := true
	for b := range out {
		if ok {
			if _, err := w.Write(b); err != nil {
				ok = false
				failed(err)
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
	id := p.man.ID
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
		m.logf("plugin %s: %s", id, msg)
	case first:
		m.logf("plugin %s: more kinds of message than it can log once each; the rest are not logged", id)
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
	msg, err := readObject(ln)
	if err != nil || !json.Valid(ln) {
		return false, badNotJSON
	}
	if len(msg) != 1 {
		m.dangersOfRefused(p, msg)
		m.logOnce(p, "shape", "a message is one object with one key; ignored")
		return false, ""
	}
	switch kind, body := msg[0].name, msg[0].raw; kind {
	case "hello":
		return m.hello(p, body)
	case "value":
		m.value(p, body)
	case "signal":
		m.signal(p, body)
	case "failed":
		m.failed(p, body)
	case "log":
		m.log(p, body)
	default:
		m.logOnce(p, "kind "+short(kind), fmt.Sprintf("unknown message %q; ignored", short(kind)))
	}
	return false, ""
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
		m.valuesChanged()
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

func (p *plug) sendLocked(b []byte) (sent bool) {
	select {
	case p.out <- b:
		return true
	default:
		return false
	}
}

func (m *Manager) logFull(p *plug) {
	m.logOnce(p, "full", "does not read what Commander sends; messages are dropped")
}

func (m *Manager) send(id string, b []byte) error {
	m.mu.Lock()
	p := m.plugins[id]
	if p == nil || p.out == nil {
		m.mu.Unlock()
		return ErrNotOn
	}
	full := !p.sendLocked(b)
	m.mu.Unlock()
	if full {
		m.logFull(p)
	}
	return nil
}

func (m *Manager) Press(plugin, value, button string, down bool) {
	m.send(plugin, pressOut(down, value, button))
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
