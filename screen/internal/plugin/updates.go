// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

const checkFailed = "Could not check for plugin updates. Try again later."
const failedUpdate = "Could not update. "

var ErrBusy = errors.New("Commander is still working on another plugin. Try again when it's done.")

const listConsent = "updates/catalog"
const backupConsent = "updates/previous/"
const unfinished = "An earlier update couldn't be finished. Restart Commander to try again."

const noBackup = "Commander can't open its backup folder, so it can't install, update, or remove plugins. The reason is in the log."

const notOnOffer = "That version isn't on offer anymore."
const newerUpdate = "A newer version just came out. Select Update again to get it."
const newerInstall = "A newer version just came out. Select Install again to get it."

var errUnfinished = errors.New(unfinished)
var errNewer = errors.New("a newer version is on offer")

type updateState struct {
	one      sync.Mutex
	gate     sync.RWMutex
	holding  bool
	blocked  bool
	noBackup bool
	broken   string
	fresh    bool
	cancel   context.CancelFunc
	busy     string
	pending  pluginupdate.Archive
	catalog  pluginupdate.Catalog
	progress map[string]updateProgress
}

type updateProgress struct {
	action  string
	name    string
	message string
	newer   bool
}

type releaseInfo struct {
	installed string
	previous  string
	history   pluginupdate.History
}

const (
	FilesOurs  = "ours"
	FilesOther = "other"
)

func (r releaseInfo) wentBack() bool {
	return r.history.Back || pluginupdate.Newer(r.history.From, r.installed)
}

func (r releaseInfo) goesBack(offer string) bool {
	if r.previous == "" || r.previous == offer {
		return false
	}
	if r.installed == "" || r.previous == "unknown" {
		return !r.wentBack()
	}
	return pluginupdate.Newer(r.installed, r.previous)
}

func (r releaseInfo) filesFrom(now string) string {
	switch {
	case r.history.Files == "":
		return FilesOther
	case now == "":
		return ""
	case now == r.history.Files:
		return FilesOurs
	}
	return FilesOther
}

type AvailablePlugin struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Version        string `json:"version"`
	NeedsCommander bool   `json:"needsCommander"`
	Busy           bool   `json:"busy"`
	Error          string `json:"error"`
}

type UpdateInfo struct {
	Fresh          bool     `json:"fresh,omitempty"`
	Listed         bool     `json:"listed"`
	Installed      string   `json:"installed"`
	Available      string   `json:"available"`
	Date           string   `json:"date"`
	Changes        []string `json:"changes"`
	NeedsCommander bool     `json:"needsCommander"`
	Previous       string   `json:"previous"`
	UpdatedFrom    string   `json:"updatedFrom"`
	WentBack       bool     `json:"wentBack,omitempty"`
	Files          string   `json:"files,omitempty"`
	NewIcons       bool     `json:"newIcons"`
	Action         string   `json:"action,omitempty"`
	Busy           bool     `json:"busy"`
	Error          string   `json:"error"`
}

type Updates struct {
	Available  []AvailablePlugin     `json:"available"`
	Checking   bool                  `json:"checking,omitempty"`
	CheckError string                `json:"checkError,omitempty"`
	Checked    string                `json:"checked"`
	CheckedNow bool                  `json:"checkedNow,omitempty"`
	Holding    bool                  `json:"holding,omitempty"`
	Plugins    map[string]UpdateInfo `json:"plugins"`
}

func (m *Manager) updateStore() pluginupdate.Store {
	s := pluginupdate.New(m.o.Dir, m.o.Version, m.o.Now, m.o.Logf)
	s.IconOK = usableIcon
	s.Forget = m.forgetPlugin
	s.CheckMove = checkMove
	s.Fingerprint = Fingerprint
	if m.o.UpdateSource != nil {
		s.Source = m.o.UpdateSource
	}
	return s
}

func (m *Manager) recoverUpdates() {
	s := m.updateStore()
	id, err := s.Recover(func(id string) bool {
		if !s.Exists(Folder + "/" + id) {
			return false
		}
		fp, err := Fingerprint(filepath.Join(s.Dir, Folder, id))
		return err == nil && fp == m.allowed[id]
	})
	switch {
	case err == nil:
	case id == "":
		m.updates.noBackup = true
		m.logf("plugins: Commander can't open its backup folder, so it can't install, update, or remove plugins: %v", err)
	default:
		m.updates.blocked = true
		m.updates.broken = id
		m.logf("plugin exchange: recovery of %q failed: %v", id, err)
	}
	cached := s.Cached()
	if m.o.Consent == nil || cached.Stamp == m.allowed[listConsent] {
		m.updates.catalog = cached
	} else if cached.Stamp != "" {
		m.logf("plugins: the saved list doesn't match the last check for this user")
	}
	m.updates.progress = map[string]updateProgress{}
	if id != "" && err != nil {
		m.updates.progress[id] = updateProgress{message: unfinished}
	}
}

func (m *Manager) releaseInfo(id string) releaseInfo {
	s := m.updateStore()
	info := releaseInfo{installed: s.Version(id), history: s.History(id)}
	if s.HasPrevious(id) {
		info.previous = pluginupdate.Installed(s.Previous(id), id)
		if info.previous == "" {
			info.previous = "unknown"
		}
	}
	return info
}

func (m *Manager) offerLocked(p *plug) UpdateInfo {
	id := p.man.ID
	e, listed := m.updates.catalog.Entries[id]
	r, needs := e.Choose(p.release.installed, m.o.Version)
	h := p.release.history
	previous := ""
	if p.release.goesBack(r.Version) {
		previous = p.release.previous
	}
	step := m.updates.progress[id]
	if step.action == "" && h.Failed != "" && h.Failed == r.Version {
		step = updateProgress{action: "update", message: h.Failure}
	}
	return UpdateInfo{
		Fresh: m.entries[id].New && id != m.updates.broken, Listed: listed, Installed: p.release.installed, Available: r.Version, Date: r.Date, Changes: append([]string{}, r.Changes...),
		NeedsCommander: needs, Previous: previous, UpdatedFrom: h.From, WentBack: p.release.wentBack(), Files: p.release.filesFrom(p.files), NewIcons: h.Changed,
		Action: step.action, Busy: m.updates.busy == id, Error: step.message,
	}
}

func (m *Manager) PluginUpdates() Updates {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := Updates{
		Available:  []AvailablePlugin{},
		Checking:   m.updates.cancel != nil && m.updates.busy == "",
		CheckError: m.updates.progress[""].message,
		CheckedNow: m.updates.fresh,
		Holding:    m.updates.holding,
		Plugins:    map[string]UpdateInfo{},
	}
	if at := m.updates.catalog.Checked; !at.IsZero() {
		out.Checked = at.UTC().Format(time.RFC3339Nano)
	}
	for id, p := range m.plugins {
		out.Plugins[id] = m.offerLocked(p)
	}
	have := make(map[string]bool, len(m.plugins))
	for id := range m.plugins {
		have[strings.ToLower(id)] = true
	}
	for id, e := range m.updates.catalog.Entries {
		if have[strings.ToLower(id)] || len(e.Releases) == 0 {
			continue
		}
		r, needs := e.Choose("", m.o.Version)
		out.Available = append(out.Available, AvailablePlugin{
			ID: id, Name: e.Name, Description: e.Description, Version: r.Version,
			NeedsCommander: needs, Busy: m.updates.busy == id, Error: m.updates.progress[id].message,
		})
	}
	for id, step := range m.updates.progress {
		if step.action != "install" || step.message == "" || have[strings.ToLower(id)] {
			continue
		}
		if len(m.updates.catalog.Entries[id].Releases) == 0 {
			out.Available = append(out.Available, AvailablePlugin{ID: id, Name: step.name, Error: step.message})
		}
	}
	sort.Slice(out.Available, func(i, j int) bool {
		a, b := out.Available[i], out.Available[j]
		left, right := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if left == right {
			return a.ID < b.ID
		}
		return left < right
	})
	return out
}

func (m *Manager) Close() {
	m.waitForUpdate()
	m.mu.Lock()
	var runs []*runner
	for _, p := range m.plugins {
		p.stopLocked()
		if alive(p.latest) {
			runs = append(runs, p.latest)
		}
	}
	m.mu.Unlock()
	for _, r := range runs {
		<-r.done
	}
}

func (m *Manager) waitForUpdate() {
	m.mu.Lock()
	m.closed = true
	if m.updates.cancel != nil {
		m.updates.cancel()
	}
	m.mu.Unlock()
	m.updates.one.Lock()
	m.updates.one.Unlock()
	m.updates.gate.Lock()
	m.updates.gate.Unlock()
}

func (m *Manager) alone(work func() error) error {
	hold := func(on bool) {
		m.mu.Lock()
		m.updates.holding = on
		m.mu.Unlock()
	}
	m.updates.gate.Lock()
	defer hold(false)
	defer m.updates.gate.Unlock()
	hold(true)
	m.changed()
	return work()
}

func (m *Manager) operate(ctx context.Context, id, action string, work func(context.Context) error) error {
	if !m.updates.one.TryLock() {
		return operationError(action, ErrBusy)
	}
	defer m.updates.one.Unlock()
	m.mu.Lock()
	if m.updates.blocked {
		m.mu.Unlock()
		return operationError(action, errUnfinished)
	}
	if m.updates.noBackup && movesFolders(action) {
		m.mu.Unlock()
		return errors.New(noBackup)
	}
	missing := m.plugins[id] == nil
	if m.closed || id != "" && missing != (action == "install") {
		m.mu.Unlock()
		return operationError(action, errors.New("The plugin isn't available."))
	}
	ctx, cancel := context.WithCancel(ctx)
	m.updates.cancel = cancel
	m.updates.busy = id
	for key, step := range m.updates.progress {
		if step.newer || action == "check" && step.action == "install" {
			delete(m.updates.progress, key)
		}
	}
	step := updateProgress{action: action}
	if action == "install" {
		step.name = m.updates.catalog.Entries[id].Name
	}
	m.updates.progress[id] = step
	m.mu.Unlock()
	defer cancel()
	m.changed()
	err := work(ctx)
	quiet := errors.Is(err, errIneligible) || errors.Is(err, ErrDeferred)
	if err != nil && ctx.Err() != nil && action != "check" && !errors.Is(err, errUnfinished) {
		err = errCanceled(action)
	}
	step.newer = errors.Is(err, errNewer)
	err = operationError(action, err)
	m.mu.Lock()
	m.updates.cancel = nil
	m.updates.busy = ""
	if err == nil || quiet {
		delete(m.updates.progress, id)
	} else {
		step.message = err.Error()
		m.updates.progress[id] = step
	}
	m.mu.Unlock()
	m.changed()
	return err
}

func movesFolders(action string) bool {
	return action == "install" || action == "update" || action == "restore" || action == "remove"
}

func errCanceled(action string) error {
	switch action {
	case "install":
		return errors.New("The installation was canceled.")
	case "remove":
		return errors.New("The removal was canceled.")
	}
	return errors.New(failedUpdate + "The update was canceled.")
}

func operationError(action string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errNewer) && action == "install":
		err = errors.New(newerInstall)
	case errors.Is(err, errNewer):
		return errors.New(failedUpdate + newerUpdate)
	}
	switch {
	case action == "install" || action == "remove":
		if errors.Is(err, ErrBusy) {
			return fmt.Errorf("Could not %s. %w", action, err)
		}
		return fmt.Errorf("Could not %s. %s", action, strings.TrimPrefix(err.Error(), failedUpdate))
	case errors.Is(err, ErrBusy) && action != "check":
		return fmt.Errorf("%s%w", failedUpdate, err)
	}
	return err
}

func (m *Manager) CheckPluginUpdates(ctx context.Context) error {
	return m.operate(ctx, "", "check", func(ctx context.Context) error {
		return m.refreshList(ctx)
	})
}

func (m *Manager) refreshList(ctx context.Context) error {
	m.logf("plugins: checking for updates")
	catalog, err := m.updateStore().Check(ctx)
	if err != nil {
		m.logf("plugins: checking for updates: %v", err)
		return errors.New(checkFailed)
	}
	if m.o.Consent != nil {
		if err := m.o.Consent.Save(listConsent, catalog.Stamp); err != nil {
			m.logf("plugins: saving the check of the update list: %v", err)
			return errors.New(checkFailed)
		}
	}
	m.mu.Lock()
	m.updates.catalog = catalog
	m.updates.fresh = true
	for id, step := range m.updates.progress {
		if id != m.updates.busy && step.action != "remove" && step.action != "install" {
			delete(m.updates.progress, id)
		}
	}
	m.mu.Unlock()
	m.logf("plugins: checked %d listed plugins", len(catalog.Entries))
	return nil
}

func (m *Manager) PluginIcons(id string, use bool) error {
	if id == "" {
		return ErrUnknown
	}
	action := "keep"
	if use {
		action = "use"
	}
	return m.operate(context.Background(), id, action, func(context.Context) error {
		if err := m.updateStore().ChooseIcons(id, use); err != nil {
			m.logf("plugin %s: saving the icon choice: %v", id, err)
			return errors.New(failedUpdate + "Commander couldn't save the icon choice.")
		}
		info := m.releaseInfo(id)
		m.mu.Lock()
		if p := m.plugins[id]; p != nil {
			p.release = info
			p.icons = nil
		}
		m.mu.Unlock()
		m.logf("plugin %s: use the new icons: %t", id, use)
		return nil
	})
}
