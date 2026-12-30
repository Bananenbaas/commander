// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"context"
	"errors"
	"maps"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/pluginupdate"
)

func (m *Manager) InstallPlugin(ctx context.Context, id, version string) error {
	return m.replacePlugin(ctx, id, version, "install")
}

func (r *replacement) checkedPlugin(id string) (*plug, error) {
	m := r.manager
	dir := filepath.Join(m.o.Dir, Folder, id)
	fp, err := Fingerprint(dir)
	if err != nil || fp != r.after {
		return nil, errors.Join(err, errors.New("plugin changed during the exchange"))
	}
	man := readManifest(filepath.Dir(dir), id)
	if err := manifestError(man); err != nil {
		return nil, err
	}
	return &plug{man: man, status: StatusOff, values: map[string]Value{}, signals: map[string]bool{}, logged: map[string]bool{}, release: m.releaseInfo(id), files: fp}, nil
}

func (m *Manager) settingsLocked() (map[string]Entry, error) {
	if m.settingsErr != nil {
		return LoadSettings(m.o.Dir)
	}
	return maps.Clone(m.entries), nil
}

func (m *Manager) forgetPlugin(id string, install bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next, err := m.settingsLocked()
	if err != nil {
		return err
	}
	delete(next, id)
	if install {
		next[id] = Entry{New: true}
	}
	if m.o.Consent != nil {
		for _, key := range []string{backupConsent + id, id} {
			if err := m.o.Consent.Save(key, ""); err != nil {
				return err
			}
		}
	}
	if err := SaveSettings(m.o.Dir, next); err != nil {
		return err
	}
	m.entries, m.settingsErr = next, nil
	delete(m.allowed, id)
	delete(m.allowed, backupConsent+id)
	delete(m.filesChanged, id)
	delete(m.inView, id)
	return nil
}

func (r *replacement) add(ctx context.Context) error {
	m, id := r.manager, r.id
	x, err := r.store.BeginInstall(id, r.after)
	if err != nil {
		m.logf("plugin %s: preparing installation: %v", id, err)
		return errors.New("Commander couldn't prepare the plugin folder.")
	}
	err = x.Apply()
	var p *plug
	if err == nil {
		p, err = r.checkedPlugin(id)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return m.undoMembership(x, err)
	}
	if err = x.Finish(); err != nil {
		err = m.holdUnfinished(id, err)
	}
	m.mu.Lock()
	m.plugins[id] = p
	m.mu.Unlock()
	return err
}

func (m *Manager) RemovePlugin(ctx context.Context, id string) error {
	if id == "" {
		return ErrUnknown
	}
	return m.operate(ctx, id, "remove", func(ctx context.Context) error {
		return m.alone(func() error { return m.remove(ctx, id) })
	})
}

func (m *Manager) remove(ctx context.Context, id string) error {
	m.mu.Lock()
	p := m.plugins[id]
	on := m.onLocked(id)
	m.mu.Unlock()
	if p == nil {
		return errors.New("The plugin isn't available.")
	}
	m.stopAndWait(p)
	err := m.moveToBackup(ctx, id)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err == nil {
		delete(m.plugins, id)
	} else if on && !m.closed && m.onLocked(id) {
		m.startLocked(p)
	}
	return err
}

func (m *Manager) moveToBackup(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s := m.updateStore()
	x, err := s.BeginRemoval(id)
	if err != nil {
		m.logf("plugin %s: preparing removal: %v", id, err)
		return errors.New("Commander can't move the plugin folder because it's linked or in use.")
	}
	if err := x.Apply(); err != nil {
		return m.undoMembership(x, err)
	}
	if err := x.Finish(); err != nil {
		return m.holdUnfinished(id, err)
	}
	return nil
}

func (m *Manager) undoMembership(x *pluginupdate.Exchange, cause error) error {
	m.logf("plugin %s: undoing the exchange: %v", x.ID, cause)
	if err := x.Undo(); err != nil {
		return m.holdUnfinished(x.ID, err)
	}
	return errors.New("Commander couldn't move the plugin folder.")
}

func (m *Manager) holdUnfinished(id string, err error) error {
	m.logf("plugin %s: unfinished exchange: %v", id, err)
	m.mu.Lock()
	m.updates.blocked = true
	m.updates.broken = id
	m.mu.Unlock()
	return errUnfinished
}
