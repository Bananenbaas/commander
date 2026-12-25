// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

const featureConfirm = "confirm"

const maxConfirms = 256

var (
	errNoHello      = errors.New("the plugin has not said yet what it offers")
	errNotOffered   = errors.New("the plugin does not offer this action")
	errNotConfirmed = errors.New("a dangerous action that was not confirmed")
)

type ConfirmStore interface {
	LoadConfirms() (map[string][]string, error)
	SaveConfirms(plugin string, actions []string) error
}

func (m *Manager) loadConfirms() {
	if m.o.Confirms == nil {
		return
	}
	kept, err := m.o.Confirms.LoadConfirms()
	if err != nil {
		m.logf("plugins: which actions are dangerous cannot be read; each plugin says it again in its hello: %v", err)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, actions := range kept {
		m.dangerous[id] = slices.Clone(actions)
	}
}

func (m *Manager) markDangerous(p *plug, actions []Named) {
	id := p.man.ID
	full := false
	m.mu.Lock()
	kept := m.dangerous[id]
	for i := range actions {
		known := slices.Contains(kept, actions[i].ID)
		switch {
		case known:
			actions[i].Confirm = true
		case !actions[i].Confirm:
		case len(kept) == maxConfirms:
			full = true
		default:
			kept = append(kept, actions[i].ID)
			p.owed = true
		}
	}
	m.dangerous[id] = kept
	save := p.owed && m.o.Confirms != nil
	kept = slices.Clone(kept)
	m.mu.Unlock()
	if full {
		m.logOnce(p, "confirms", fmt.Sprintf("more than %d dangerous actions; the rest is not remembered after this run", maxConfirms))
	}
	if !save {
		return
	}
	err := m.o.Confirms.SaveConfirms(id, kept)
	if err != nil {
		m.logOnce(p, "confirms not kept", fmt.Sprintf("its dangerous actions cannot be kept; that is tried again at its next hello: %v", err))
	}
	m.mu.Lock()
	p.owed = err != nil
	m.mu.Unlock()
}

func (m *Manager) dangerLocked(a action.Plugin) (dangerous bool, notNow error) {
	p := m.plugins[a.Plugin]
	dangerous = slices.Contains(m.dangerous[a.Plugin], a.Action)
	if p != nil && p.offers != nil {
		dangerous = dangerous || slices.ContainsFunc(p.offers.Actions, func(n Named) bool { return n.ID == a.Action && n.Confirm })
	}
	switch {
	case p == nil:
		notNow = ErrUnknown
	case p.out == nil, dangerous && !m.onLocked(a.Plugin):
		notNow = ErrNotOn
	case !p.greeted:
		notNow = errNoHello
	case !offered(p, a.Action, actionsOf):
		notNow = errNotOffered
	}
	if notNow != nil {
		notNow = fmt.Errorf("plugin %s, action %s: %w", a.Plugin, a.Action, notNow)
	}
	return dangerous, notNow
}

func (m *Manager) Danger(a action.Plugin) (dangerous bool, notNow error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dangerLocked(a)
}

func (m *Manager) Action(a action.Plugin, confirmed bool) error {
	m.mu.Lock()
	dangerous, notNow := m.dangerLocked(a)
	if notNow == nil && dangerous && !confirmed {
		notNow = fmt.Errorf("plugin %s, action %s: %w", a.Plugin, a.Action, errNotConfirmed)
	}
	if notNow != nil {
		m.mu.Unlock()
		return notNow
	}
	p := m.plugins[a.Plugin]
	full := !p.sendLocked(actionOut(a.Action))
	m.mu.Unlock()
	if full {
		m.logFull(p)
	}
	return nil
}
