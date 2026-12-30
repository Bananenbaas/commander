// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

type replacement struct {
	manager    *Manager
	store      pluginupdate.Store
	entry      pluginupdate.Entry
	id         string
	install    bool
	restore    bool
	installed  string
	old        *plug
	next       *plug
	version    string
	before     string
	after      string
	allowed    string
	on         bool
	changed    bool
	previous   string
	original   *plug
	runAtCheck *runner
	ready      func() bool
	rejected   bool
}

func (r *runner) notify(ok bool) {
	if r.hello != nil {
		select {
		case r.hello <- ok:
		default:
		}
	}
}

func (m *Manager) UpdatePlugin(ctx context.Context, id, version string) error {
	if version == "" {
		return errors.New(failedUpdate + "Choose the version on offer.")
	}
	return m.replacePlugin(ctx, id, version, "update")
}

func (m *Manager) RestorePlugin(ctx context.Context, id string) error {
	return m.replacePlugin(ctx, id, "", "restore")
}

func (m *Manager) replacePlugin(ctx context.Context, id, version, action string) error {
	if id == "" {
		return ErrUnknown
	}
	r := &replacement{manager: m, store: m.updateStore(), id: id, version: version, install: action == "install", restore: action == "restore"}
	return r.run(ctx, action)
}

func (r *replacement) run(ctx context.Context, action string) error {
	m, id := r.manager, r.id
	return m.operate(ctx, id, action, func(ctx context.Context) (result error) {
		if r.ready != nil {
			if err := r.permitted(ctx); err != nil {
				return err
			}
			r.store.Archive = &m.updates.pending
			source := r.store.Source
			r.store.Source = func(ctx context.Context, url string) (io.ReadCloser, error) {
				if err := r.permitted(ctx); err != nil {
					return nil, err
				}
				return source(ctx, url)
			}
			defer func() {
				if ctx.Err() != nil && result != nil && !errors.Is(result, ErrDeferred) && !errors.Is(result, errUnfinished) {
					result = ErrDeferred
				}
				if ctx.Err() != nil || !errors.Is(result, ErrDeferred) {
					m.updates.pending = pluginupdate.Archive{}
				}
			}()
		}
		if action == "update" {
			defer func() { r.rememberFailure(ctx, result) }()
		}
		if err := r.look(); err != nil {
			return err
		}
		if !r.restore {
			if err := r.choose(ctx); err != nil {
				return err
			}
		}
		defer func() {
			if err := r.store.Clean(); err != nil {
				m.logf("plugin %s: cleanup: %v", id, err)
			}
		}()
		if err := r.prepare(ctx); err != nil {
			return err
		}
		before := r.installed
		return m.alone(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := r.look(); err != nil {
				return err
			}
			if r.installed != before {
				m.logf("plugin %s: version %q is there now, not %q", id, r.installed, before)
				return errors.New(failedUpdate + "Commander couldn't finish checking the installed plugin.")
			}
			if r.install {
				return r.add(ctx)
			}
			return r.exchange(ctx)
		})
	})
}

func (r *replacement) look() error {
	m := r.manager
	m.mu.Lock()
	r.old = m.plugins[r.id]
	m.mu.Unlock()
	if r.install {
		if r.old != nil || r.store.Vacant(r.id) != nil {
			return errors.New("The plugin folder is already there or can't be checked.")
		}
		return nil
	}
	if r.old == nil || !r.store.Exists(Folder+"/"+r.id) {
		return errors.New(failedUpdate + "The plugin folder is missing.")
	}
	if r.restore {
		info := m.releaseInfo(r.id)
		m.mu.Lock()
		offer, _ := m.updates.catalog.Entries[r.id].Choose(info.installed, m.o.Version)
		m.mu.Unlock()
		if !info.goesBack(offer.Version) {
			return errors.New(failedUpdate + "There's no previous version.")
		}
	}
	r.installed = r.store.Version(r.id)
	return nil
}

func (r *replacement) choose(ctx context.Context) error {
	m := r.manager
	if err := m.refreshList(ctx); err != nil {
		if r.install {
			return errors.New("Commander can't read the list of plugins.")
		}
		return errors.New(failedUpdate + "Commander can't read the list of plugins. Try again later.")
	}
	m.mu.Lock()
	e, listed := m.updates.catalog.Entries[r.id]
	m.mu.Unlock()
	offer, _ := e.Choose(r.installed, m.o.Version)
	if pluginupdate.Newer(offer.Version, r.version) {
		return errNewer
	}
	if !listed || r.version == "" || offer.Version != r.version {
		return errors.New(failedUpdate + notOnOffer)
	}
	if r.ready != nil && !sameOffer(r.entry, e, r.version) {
		return ErrDeferred
	}
	r.entry = e
	return ctx.Err()
}

func (r *replacement) prepare(ctx context.Context) error {
	m := r.manager
	var dir string
	var same func() error
	var err error
	if r.restore {
		dir, err = r.store.Restore(r.id)
	} else {
		dir, same, err = r.store.Download(ctx, r.id, r.version, r.entry)
	}
	if err != nil {
		if errors.Is(err, ErrDeferred) || errors.Is(err, errIneligible) {
			return err
		}
		r.rejected = errors.Is(err, pluginupdate.ErrRejected)
		m.logf("plugin %s: preparing the update: %v", r.id, err)
		return errors.New(failedUpdate + "Commander couldn't get a checked copy of the plugin.")
	}
	if err := r.validate(r.id, dir, same); err != nil {
		r.rejected = errors.Is(err, pluginupdate.ErrRejected)
		m.logf("plugin %s: checking the new files: %v", r.id, err)
		return errors.New(failedUpdate + "The plugin's files didn't pass the checks.")
	}
	return nil
}

func manifestError(man Manifest) error {
	if man.readErr != nil {
		return man.readErr
	}
	if man.Err != "" {
		return errors.Join(pluginupdate.ErrRejected, errors.New(man.Err))
	}
	return nil
}

func (r *replacement) validate(id, dir string, same func() error) error {
	fp, err := Fingerprint(dir)
	if err != nil {
		return err
	}
	if same != nil {
		if err := same(); err != nil {
			return err
		}
	}
	man := readManifest(filepath.Dir(dir), id)
	if err := manifestError(man); err != nil {
		return err
	}
	version, err := pluginupdate.ReadRelease(dir, id)
	if err != nil {
		return err
	}
	if !r.restore && version != r.version {
		return errors.Join(pluginupdate.ErrRejected, errors.New("wrong plugin release record"))
	}
	if same != nil {
		if again, err := Fingerprint(dir); err != nil || again != fp {
			return errors.Join(err, errors.New("the files changed while they were checked"))
		}
	}
	r.after = fp
	r.version = version
	r.manager.logf("plugin %s: checked the manifest and files of %s", id, version)
	return nil
}

func (m *Manager) stopAndWait(p *plug) {
	m.mu.Lock()
	p.stopLocked()
	latest := p.latest
	m.mu.Unlock()
	if latest != nil {
		<-latest.done
	}
}

func (r *replacement) exchange(ctx context.Context) error {
	m, s, id, installed := r.manager, r.store, r.id, r.installed
	m.mu.Lock()
	r.allowed = m.allowed[id]
	r.changed = m.filesChanged[id]
	r.previous = m.allowed[backupConsent+id]
	r.on = m.onLocked(id)
	m.mu.Unlock()
	m.logf("plugin %s: stopping for the exchange", id)
	if r.ready != nil {
		if err := r.permitted(ctx); err != nil {
			return err
		}
	}
	m.stopAndWait(r.old)
	fp, err := Fingerprint(r.old.man.Dir)
	if err != nil || ctx.Err() != nil || s.Version(id) != installed || r.ready != nil && fp != r.allowed {
		m.logf("plugin %s: checking the old files: %v, %v", id, err, ctx.Err())
		r.restartOld()
		return errors.New(failedUpdate + "Commander couldn't finish checking the installed plugin.")
	}
	r.before = fp
	x, err := s.Begin(id, r.restore, installed, pluginupdate.Files{Was: r.before, Now: r.after})
	if err != nil {
		m.logf("plugin %s: preparing the exchange: %v", id, err)
		r.restartOld()
		return errors.New(failedUpdate + "Commander couldn't prepare the folders.")
	}
	err = x.Apply()
	if err == nil {
		err = r.activate(ctx)
	}
	persisted := err == nil
	if persisted {
		if err = x.Commit(); err == nil {
			m.logf("plugin %s: finished installing %s", id, r.version)
			return nil
		}
	}
	m.logf("plugin %s: rolling back: %v", id, err)
	if r.next != nil {
		m.stopAndWait(r.next)
	}
	if persisted && m.o.Consent != nil && r.allowed != "" {
		if saveErr := m.o.Consent.Save(backupConsent+id, r.previous); saveErr != nil {
			m.logf("plugin %s: restoring the previous consent: %v", id, saveErr)
		}
		if saveErr := m.o.Consent.Save(id, r.allowed); saveErr != nil {
			m.logf("plugin %s: restoring consent: %v", id, saveErr)
		}
	}
	if undoErr := x.Undo(); undoErr != nil {
		return m.holdUnfinished(id, undoErr)
	}
	r.restartOld()
	if errors.Is(err, errNoHello) {
		r.rejected = true
		message := rollbackMessage(r.version, installed)
		if r.ready != nil {
			return fmt.Errorf("%s%w", failedUpdate, message)
		}
		return message
	}
	return errors.New(failedUpdate + "Commander couldn't switch the plugin's files.")
}

func (r *replacement) restartOld() {
	m := r.manager
	id := r.old.man.ID
	m.mu.Lock()
	defer m.mu.Unlock()
	m.plugins[id] = r.old
	m.allowed[id] = r.allowed
	m.filesChanged[id] = r.changed
	m.allowed[backupConsent+id] = r.previous
	if r.on && !m.closed {
		m.logf("plugin %s: starting the original plugin", id)
		m.startLocked(r.old)
	}
}

func rollbackMessage(now, old string) error {
	show := func(v, unknown string) string {
		if v == "" {
			return unknown
		}
		return "version " + strings.TrimPrefix(v, "v")
	}
	return fmt.Errorf("%s didn't start, so Commander put %s back.", strings.Replace(show(now, "the restored version"), "version ", "Version ", 1), show(old, "the previous version"))
}

func (r *replacement) activate(ctx context.Context) error {
	m := r.manager
	id := r.old.man.ID
	p, err := r.checkedPlugin(id)
	if err != nil {
		r.rejected = errors.Is(err, pluginupdate.ErrRejected)
		return err
	}
	fp := p.files
	r.next = p
	consent := ""
	if r.before == r.allowed && (!r.restore || r.after == r.previous) {
		consent = fp
	} else if r.allowed != "" || m.entries[id].On {
		p.status = StatusChanged
	}
	m.logf("plugin %s: carrying consent over: %t", id, consent != "")
	m.mu.Lock()
	m.allowed[id] = consent
	m.filesChanged[id] = p.status == StatusChanged
	m.plugins[id] = p
	m.mu.Unlock()
	if r.on && consent != "" {
		if err := m.trial(ctx, p); err != nil {
			return err
		}
	}
	return r.persist(consent)
}

func (r *replacement) persist(consent string) error {
	m := r.manager
	id := r.old.man.ID
	if m.o.Consent == nil {
		return nil
	}
	before := ""
	if r.allowed == r.before {
		before = r.before
	}
	if before == "" && r.allowed == "" {
		if r.changed {
			return m.o.Consent.Save(id, "")
		}
		return nil
	}
	if err := m.o.Consent.Save(backupConsent+id, before); err != nil {
		return err
	}
	m.mu.Lock()
	m.allowed[backupConsent+id] = before
	m.mu.Unlock()
	if consent != r.allowed {
		if err := m.o.Consent.Save(id, consent); err != nil {
			if restoreErr := m.o.Consent.Save(backupConsent+id, r.previous); restoreErr != nil {
				m.logf("plugin %s: restoring previous consent: %v", id, restoreErr)
			}
			return err
		}
	}
	return nil
}

func (m *Manager) trial(ctx context.Context, p *plug) error {
	m.logf("plugin %s: waiting for hello", p.man.ID)
	m.mu.Lock()
	m.startLocked(p)
	run := p.run
	m.mu.Unlock()
	select {
	case ok := <-run.hello:
		if ok {
			return nil
		}
	case <-run.done:
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(m.o.HelloWait):
	}
	return errNoHello
}
