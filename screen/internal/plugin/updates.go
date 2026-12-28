// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

const checkFailed = "Could not check for plugin updates. Try again later."
const failedUpdate = "Could not update. "

var errBusy = errors.New(failedUpdate + "Another plugin update is in progress.")

const listConsent = "updates/catalog"
const backupConsent = "updates/previous/"
const unfinished = "An earlier update couldn't be finished. Restart Commander to try again."

type updateState struct {
	gate    sync.RWMutex
	blocked bool
	broken  string
	cancel  context.CancelFunc
	busy    string
	catalog pluginupdate.Catalog
	problem map[string]string
}

type releaseInfo struct {
	installed string
	previous  string
	history   pluginupdate.History
}

type UpdateInfo struct {
	Listed         bool     `json:"listed"`
	Installed      string   `json:"installed"`
	Available      string   `json:"available"`
	Date           string   `json:"date"`
	Changes        []string `json:"changes"`
	NeedsCommander bool     `json:"needsCommander"`
	Previous       string   `json:"previous"`
	UpdatedFrom    string   `json:"updatedFrom"`
	NewIcons       bool     `json:"newIcons"`
	Busy           bool     `json:"busy"`
	Error          string   `json:"error"`
}

type Updates struct {
	Checked string                `json:"checked"`
	Plugins map[string]UpdateInfo `json:"plugins"`
}

func (m *Manager) updateStore() pluginupdate.Store {
	s := pluginupdate.New(m.o.Dir, m.o.Version, m.o.Now, m.o.Logf)
	s.IconOK = usableIcon
	if m.o.UpdateSource != nil {
		s.Source = m.o.UpdateSource
	}
	return s
}

func (m *Manager) recoverUpdates() bool {
	s := m.updateStore()
	id, err := s.Recover(func(id string) bool {
		if !s.Exists(Folder + "/" + id) {
			return false
		}
		fp, err := Fingerprint(filepath.Join(s.Dir, Folder, id))
		return err == nil && fp == m.allowed[id]
	})
	if err != nil {
		m.updates.blocked = true
		m.logf("plugin exchange: recovery of %q failed: %v", id, err)
		if id == "" {
			return false
		}
		m.updates.broken = id
	}
	cached := s.Cached()
	if m.o.Consent == nil || cached.Stamp == m.allowed[listConsent] {
		m.updates.catalog = cached
	} else if cached.Stamp != "" {
		m.logf("plugins: the saved list doesn't match the last check for this user")
	}
	m.updates.problem = map[string]string{}
	if id != "" && err != nil {
		m.updates.problem[id] = unfinished
	}
	return true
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
	return UpdateInfo{
		Listed: listed, Installed: p.release.installed, Available: r.Version, Date: r.Date, Changes: append([]string{}, r.Changes...),
		NeedsCommander: needs, Previous: p.release.previous, UpdatedFrom: h.From, NewIcons: h.Changed,
		Busy: m.updates.busy == id, Error: m.updates.problem[id],
	}
}

func (m *Manager) PluginUpdates() Updates {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := Updates{Plugins: map[string]UpdateInfo{}}
	if at := m.updates.catalog.Checked; !at.IsZero() {
		out.Checked = at.UTC().Format(time.RFC3339Nano)
	}
	for id, p := range m.plugins {
		out.Plugins[id] = m.offerLocked(p)
	}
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
	m.updates.gate.Lock()
	m.updates.gate.Unlock()
}

func (m *Manager) operate(ctx context.Context, id string, work func(context.Context) error) error {
	if !m.updates.gate.TryLock() {
		return errBusy
	}
	defer m.updates.gate.Unlock()
	m.mu.Lock()
	if m.closed || m.updates.blocked || (id != "" && m.plugins[id] == nil) {
		m.mu.Unlock()
		return errors.New(failedUpdate + "The plugin isn't available.")
	}
	ctx, cancel := context.WithCancel(ctx)
	m.updates.cancel = cancel
	m.updates.busy = id
	delete(m.updates.problem, id)
	m.mu.Unlock()
	defer cancel()
	m.changed()
	err := work(ctx)
	m.mu.Lock()
	m.updates.cancel = nil
	m.updates.busy = ""
	if err != nil && id != "" {
		m.updates.problem[id] = err.Error()
	}
	m.mu.Unlock()
	m.changed()
	return err
}

func (m *Manager) CheckPluginUpdates(ctx context.Context) error {
	return m.operate(ctx, "", func(ctx context.Context) error {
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
	clear(m.updates.problem)
	m.mu.Unlock()
	m.logf("plugins: checked %d listed plugins", len(catalog.Entries))
	return nil
}

func (m *Manager) PluginIcons(id string, use bool) error {
	if id == "" {
		return ErrUnknown
	}
	return m.operate(context.Background(), id, func(context.Context) error {
		if err := m.updateStore().ChooseIcons(id, use); err != nil {
			m.logf("plugin %s: saving the icon choice: %v", id, err)
			return errors.New(failedUpdate + "Commander couldn't save the icon choice.")
		}
		info := m.releaseInfo(id)
		m.mu.Lock()
		p := m.plugins[id]
		p.release = info
		p.icons = nil
		m.mu.Unlock()
		m.logf("plugin %s: use the new icons: %t", id, use)
		return nil
	})
}
