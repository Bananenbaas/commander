// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

const featureConfirm = "confirm"

const maxConfirms = 256

const maxDangers = 10 * maxOffers

var (
	errNoHello    = errors.New("the plugin has not said yet what it offers")
	errNotOffered = errors.New("the plugin does not offer this action")
	errNotReading = errors.New("the plugin does not read what Commander sends")
)

type notConfirmed struct{}

var errNotConfirmed = notConfirmed{}

func (notConfirmed) Error() string { return "a dangerous action that was not confirmed" }

func (notConfirmed) Is(target error) bool { return target == action.ErrNotHeld }

type ConfirmStore interface {
	LoadConfirms() (map[string][]string, error)
	SaveConfirms(plugin string, actions []string) error
}

type dangers struct {
	ids     []string
	known   map[string]bool
	endless bool
	forGood bool
}

func (d *dangers) has(id string) bool { return d != nil && (d.endless || d.known[id]) }

func (d *dangers) add(id string) (added bool) {
	if d.known[id] || d.forGood {
		return false
	}
	if len(d.ids) == maxDangers {
		d.endless = true
		return false
	}
	if d.known == nil {
		d.known = map[string]bool{}
	}
	d.ids, d.known[id] = append(d.ids, id), true
	return true
}

func (m *Manager) dangersLocked(plugin string) *dangers {
	d := m.dangerous[plugin]
	if d == nil {
		d = &dangers{}
		m.dangerous[plugin] = d
	}
	return d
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
	var all []string
	m.mu.Lock()
	for id, actions := range kept {
		d := m.dangersLocked(id)
		if slices.Contains(actions, action.EveryID) {
			d.endless, d.forGood = true, true
			all = append(all, id)
		}
		for _, a := range actions {
			d.add(a)
		}
	}
	m.mu.Unlock()
	slices.Sort(all)
	for _, id := range all {
		if id == action.EveryID {
			m.logf("plugins: more plugins with dangerous actions than Commander keeps; every action of every plugin has to be held")
			return
		}
		m.logf("plugins: more dangerous actions than Commander keeps for %s; every action of it has to be held", short(id))
	}
}

func (m *Manager) dangerousLocked(plugin, id string) bool {
	return m.dangerous[plugin].has(id) || m.dangerous[action.EveryID].has(id)
}

func (m *Manager) heldLocked(plugin string) []string {
	d := m.dangerous[plugin]
	if every := m.dangerous[action.EveryID]; every != nil && every.endless || d != nil && d.endless {
		return []string{action.EveryID}
	}
	if d == nil {
		return nil
	}
	ids := slices.Clone(d.ids)
	if p := m.plugins[plugin]; len(ids) > maxConfirms && p != nil && p.offers != nil {
		marked := map[string]bool{}
		for _, a := range p.offers.Actions {
			marked[a.ID] = a.Confirm
		}
		ids = slices.DeleteFunc(ids, func(id string) bool { return marked[id] })
	}
	if len(ids) > maxConfirms {
		return []string{action.EveryID}
	}
	return ids
}

func dangersIn(hello fields) (ids []string) {
	list, _ := hello.entries("actions")
	for _, raw := range list {
		f, err := readFields(raw)
		if err != nil || !f.confirms() {
			continue
		}
		for _, raw := range f["id"] {
			var id string
			if json.Unmarshal(raw, &id) == nil && action.ValidID(id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (m *Manager) dangersOfRefused(p *plug, msg []field) {
	var ids []string
	for _, f := range msg {
		if f.name != "hello" {
			continue
		}
		if hello, err := readFields(f.raw); err == nil {
			ids = append(ids, dangersIn(hello)...)
		}
	}
	if len(ids) > 0 {
		m.noteDangers(p, ids)
		m.markOffers(p)
	}
}

func (m *Manager) markLocked(p *plug, actions []Named) (changed bool) {
	for i := range actions {
		a := &actions[i]
		if dangerous := m.dangerousLocked(p.man.ID, a.ID); a.Confirm != dangerous {
			a.Confirm, changed = dangerous, true
		}
	}
	return changed
}

func (m *Manager) markActions(p *plug, actions []Named) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.markLocked(p, actions)
}

func (m *Manager) markOffers(p *plug) {
	m.mu.Lock()
	changed := p.offers != nil && m.markLocked(p, p.offers.Actions)
	m.mu.Unlock()
	if changed {
		m.changed()
	}
}

func (m *Manager) noteDangers(p *plug, ids []string) {
	id := p.man.ID
	full := false
	m.mu.Lock()
	d := m.dangersLocked(id)
	for _, a := range ids {
		if d.add(a) {
			full = full || len(d.ids) > maxConfirms
			p.owed = p.owed || len(d.ids) <= maxConfirms
		}
	}
	endless := d.endless && !d.forGood
	save := p.owed && m.o.Confirms != nil
	kept := slices.Clone(d.ids[:min(len(d.ids), maxConfirms)])
	m.mu.Unlock()
	if endless {
		m.logOnce(p, "confirms endless", fmt.Sprintf("more than %d dangerous actions since Commander started; every action of it has to be held until Commander starts again", maxDangers))
	}
	if full {
		m.logOnce(p, "confirms", fmt.Sprintf("more than %d dangerous actions; the rest is not remembered after Commander stops", maxConfirms))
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
	dangerous = m.dangerousLocked(a.Plugin, a.Action)
	switch {
	case p == nil:
		notNow = ErrUnknown
	case p.out == nil, dangerous && !m.onLocked(a.Plugin):
		notNow = ErrNotOn
	case !p.greeted:
		notNow = errNoHello
	case p.deaf:
		notNow = errNotReading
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

func (m *Manager) Action(a action.Plugin, confirmed bool, report func(error)) error {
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
	if !full {
		p.ranLocked(a.Action, m.o.Now(), report)
	}
	m.mu.Unlock()
	if full {
		m.logFull(p)
		return fmt.Errorf("plugin %s, action %s: %w", a.Plugin, a.Action, errNotReading)
	}
	return nil
}

func (m *Manager) notReading(p *plug, out chan []byte, err error) {
	m.mu.Lock()
	now := p.out == out
	if now {
		p.deaf = true
	}
	m.mu.Unlock()
	if now {
		m.logOnce(p, "input", fmt.Sprintf("no longer reads what Commander sends: %v", err))
	}
}
