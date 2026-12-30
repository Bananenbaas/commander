// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

var ErrDeferred = errors.New("waiting to update plugins")
var errIneligible = errors.New("plugin no longer eligible")

func (m *Manager) AutoUpdate(ctx context.Context, ready func() bool, updated func(string)) error {
	if ctx.Err() != nil || ready == nil || !ready() {
		return ErrDeferred
	}
	if err := m.CheckPluginUpdates(ctx); err != nil {
		return err
	}
	var failed error
	for _, r := range m.automaticOffers(ready) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := r.entry.Name
		err := r.run(ctx, "update")
		switch {
		case errors.Is(err, errIneligible):
			continue
		case errors.Is(err, ErrDeferred), errors.Is(err, ErrBusy), ctx.Err() != nil:
			return ErrDeferred
		case err != nil:
			failed = errors.Join(failed, err)
		case updated != nil:
			updated(name + " was updated to version " + strings.TrimPrefix(r.version, "v") + ".")
		}
	}
	return failed
}

func (m *Manager) automaticOffers(ready func() bool) []*replacement {
	m.mu.Lock()
	defer m.mu.Unlock()
	var offers []*replacement
	if m.closed || m.updates.blocked || m.updates.noBackup {
		return nil
	}
	for id, p := range m.plugins {
		if !m.onLocked(id) {
			continue
		}
		e := m.updates.catalog.Entries[id]
		release, _ := e.Choose(p.release.installed, m.o.Version)
		if release.Version != "" {
			offers = append(offers, &replacement{
				manager: m, store: m.updateStore(), id: id, version: release.Version, entry: e,
				original: p, runAtCheck: p.latest, ready: ready,
			})
		}
	}
	slices.SortFunc(offers, func(a, b *replacement) int { return strings.Compare(a.id, b.id) })
	return offers
}

func sameOffer(a, b pluginupdate.Entry, version string) bool {
	release := func(e pluginupdate.Entry) pluginupdate.Release {
		for _, r := range e.Releases {
			if r.Version == version {
				return r
			}
		}
		return pluginupdate.Release{}
	}
	x, y := release(a), release(b)
	return a.Repo == b.Repo && x.SHA256 == y.SHA256 && x.Zip == y.Zip && x.Size == y.Size
}

func (r *replacement) permitted(ctx context.Context) error {
	m, id := r.manager, r.id
	m.mu.Lock()
	p, allowed := m.plugins[id], m.allowed[id]
	var dir string
	if p != nil {
		dir = p.man.Dir
	}
	ok := p != nil && p == r.original && p.latest == r.runAtCheck && m.onLocked(id) && !m.closed && !m.filesChanged[id] && p.man.Err == ""
	m.mu.Unlock()
	if !ok {
		return errIneligible
	}
	h := r.store.History(id)
	if h.Files == "" {
		return errIneligible
	}
	if h.Back && h.From != "unknown" && !pluginupdate.Newer(r.version, h.From) ||
		h.Skipped != "" && !pluginupdate.Newer(r.version, h.Skipped) ||
		h.Failed != "" && !pluginupdate.Newer(r.version, h.Failed) {
		return errIneligible
	}
	fp, err := Fingerprint(dir)
	if err != nil || fp != allowed || h.Files != fp {
		return errIneligible
	}
	if !r.ready() || ctx.Err() != nil {
		return ErrDeferred
	}
	return nil
}

func (r *replacement) rememberFailure(ctx context.Context, err error) {
	if !r.rejected || ctx.Err() != nil || err == nil || errors.Is(err, errUnfinished) {
		return
	}
	m := r.manager
	message := err.Error()
	if !strings.HasPrefix(message, failedUpdate) {
		message = failedUpdate + message
	}
	if saveErr := r.store.RecordFailure(r.id, r.version, message); saveErr != nil {
		m.logf("plugin %s: saving failed version: %v", r.id, saveErr)
		return
	}
	h := r.store.History(r.id)
	m.mu.Lock()
	if p := m.plugins[r.id]; p != nil {
		p.release.history = h
	}
	m.mu.Unlock()
}
