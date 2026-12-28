// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

type replacement struct {
	manager  *Manager
	old      *plug
	next     *plug
	version  string
	before   string
	after    string
	allowed  string
	on       bool
	restore  bool
	changed  bool
	previous string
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
	restore := action == "restore"
	install := action == "install"
	return m.operate(ctx, id, action, func(ctx context.Context) error {
		s := m.updateStore()
		if install && s.Vacant(id) != nil {
			return errors.New("The plugin folder is already there or can't be checked.")
		}
		if !restore {
			if err := m.refreshList(ctx); err != nil {
				if install {
					return errors.New("Commander can't read the list of plugins.")
				}
				return errors.New(failedUpdate + "Commander can't read the list of plugins. Try again later.")
			}
		}
		m.mu.Lock()
		p := m.plugins[id]
		e, listed := m.updates.catalog.Entries[id]
		m.mu.Unlock()
		if !install && !s.Exists(Folder+"/"+id) {
			return errors.New(failedUpdate + "The plugin folder is missing.")
		}
		installed := s.Version(id)
		offer, _ := e.Choose(installed, m.o.Version)
		if !restore && (!listed || version == "" || offer.Version != version) {
			return errors.New(failedUpdate + "That version isn't on offer anymore.")
		}
		if restore && !s.HasPrevious(id) {
			return errors.New(failedUpdate + "There's no previous version.")
		}
		if err := ctx.Err(); err != nil {
			return errors.New(failedUpdate + "The update was canceled.")
		}
		var dir string
		var same func() error
		var err error
		if restore {
			dir, err = s.Restore(id)
		} else {
			dir, same, err = s.Download(ctx, id, version, e)
		}
		defer func() {
			if err := s.Clean(); err != nil {
				m.logf("plugin %s: cleanup: %v", id, err)
			}
		}()
		if err != nil {
			m.logf("plugin %s: preparing the update: %v", id, err)
			return errors.New(failedUpdate + "Commander couldn't get a checked copy of the plugin.")
		}
		r := &replacement{manager: m, old: p, restore: restore, version: version}
		if err := r.validate(id, dir, same); err != nil {
			m.logf("plugin %s: checking the new files: %v", id, err)
			return errors.New(failedUpdate + "The plugin's files didn't pass the checks.")
		}
		if ctx.Err() != nil {
			return errors.New(failedUpdate + "The update was canceled.")
		}
		if install {
			return r.install(ctx, s, id)
		}
		return r.exchange(ctx, s, installed)
	})
}

func (r *replacement) validate(id, dir string, same func() error) error {
	fp, err := Fingerprint(dir)
	if err != nil {
		return err
	}
	man := readManifest(filepath.Dir(dir), id)
	if man.Err != "" {
		return errors.New(man.Err)
	}
	version := pluginupdate.Installed(dir, id)
	if !r.restore && version != r.version {
		return errors.New("wrong plugin release record")
	}
	if same != nil {
		if err := same(); err != nil {
			return err
		}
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

func (r *replacement) exchange(ctx context.Context, s pluginupdate.Store, installed string) error {
	m := r.manager
	id := r.old.man.ID
	m.mu.Lock()
	r.allowed = m.allowed[id]
	r.changed = m.filesChanged[id]
	r.previous = m.allowed[backupConsent+id]
	r.on = m.onLocked(id)
	m.mu.Unlock()
	m.logf("plugin %s: stopping for the exchange", id)
	m.stopAndWait(r.old)
	fp, err := Fingerprint(r.old.man.Dir)
	if err != nil || ctx.Err() != nil || s.Version(id) != installed {
		m.logf("plugin %s: checking the old files: %v, %v", id, err, ctx.Err())
		r.restartOld()
		return errors.New(failedUpdate + "Commander couldn't finish checking the installed plugin.")
	}
	r.before = fp
	x, err := s.Begin(id, r.restore, installed)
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
		m.logf("plugin %s: undo failed: %v", id, undoErr)
		return errors.New(failedUpdate + "Commander couldn't put the previous version back.")
	}
	r.restartOld()
	if errors.Is(err, errNoHello) {
		return rollbackMessage(r.version, installed)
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
		if !m.trial(ctx, p) {
			return errNoHello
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

func (m *Manager) trial(ctx context.Context, p *plug) bool {
	m.logf("plugin %s: waiting for hello", p.man.ID)
	m.mu.Lock()
	m.startLocked(p)
	run := p.run
	m.mu.Unlock()
	select {
	case ok := <-run.hello:
		return ok
	case <-run.done:
		return false
	case <-ctx.Done():
		return false
	case <-time.After(20 * time.Second):
		return false
	}
}
