// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"fmt"
)

const (
	OffChanged = "changed"
	OffAsks    = "asks"
	noFiles    = "unreadable"
)

func whyOff(status string) string {
	switch status {
	case StatusChanged:
		return OffChanged
	case StatusAsks:
		return OffAsks
	}
	return ""
}

func (m *Manager) unseenLocked(p *plug) string {
	seen := m.entries[p.man.ID].Seen
	switch {
	case whyOff(p.status) == "" || p.files == seen && seen != "":
		return ""
	case p.files != "":
		return p.files
	case seen == "":
		return noFiles
	}
	return ""
}

func (m *Manager) readFilesOfOff() {
	m.mu.Lock()
	dirs := map[*plug]string{}
	for _, p := range m.plugins {
		if whyOff(p.status) != "" {
			dirs[p] = p.man.Dir
		}
	}
	m.mu.Unlock()
	for p, dir := range dirs {
		files, err := Fingerprint(dir)
		if err != nil {
			m.logOnce(p, "files of a plugin that is off", fmt.Sprintf("its files cannot be fingerprinted: %v", err))
			continue
		}
		m.sawFiles(p, files)
	}
}

func (m *Manager) sawFiles(p *plug, files string) (changed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	changed = p.files != files
	p.files = files
	return changed
}

func (m *Manager) Seen(id, files string) error {
	m.mu.Lock()
	p := m.plugins[id]
	if p == nil || m.closed {
		m.mu.Unlock()
		return ErrUnknown
	}
	if files == "" || files != m.unseenLocked(p) {
		m.mu.Unlock()
		return nil
	}
	next, err := m.settingsLocked()
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("reading %s/%s: %w", Folder, SettingsFile, err)
	}
	e := next[id]
	e.Seen = files
	next[id] = e
	if err := SaveSettings(m.o.Dir, next); err != nil {
		m.mu.Unlock()
		return fmt.Errorf("saving %s/%s: %w", Folder, SettingsFile, err)
	}
	m.entries, m.settingsErr = next, nil
	m.mu.Unlock()
	m.changed()
	return nil
}
