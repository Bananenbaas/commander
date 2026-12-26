// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	kindFailed = "failed action"

	failedWithin = 10 * time.Second
	maxReason    = 200
)

var errSaidFailed = errors.New("the plugin says the action failed")

type ranAction struct {
	at     time.Time
	report func(error)
}

func (p *plug) ranLocked(id string, at time.Time, report func(error)) {
	if p.ran == nil {
		p.ran = map[string]ranAction{}
	}
	p.ran[id] = ranAction{at, report}
}

func (m *Manager) failed(p *plug, body json.RawMessage) {
	f, err := readFields(body)
	var id string
	if err != nil || f.into("id", &id) != nil {
		m.logOnce(p, "failed", "a failed action that cannot be read; ignored")
		return
	}
	now := m.o.Now()
	m.mu.Lock()
	known := offered(p, id, actionsOf)
	last, ran := p.ran[id]
	delete(p.ran, id)
	m.mu.Unlock()
	name := short(id)
	if !known {
		m.logOnce(p, "failed id "+name, fmt.Sprintf("action %q is not in its hello; ignored", name))
		return
	}
	if !ran || now.Sub(last.at) > failedWithin {
		m.logOnce(p, "failed late "+name, fmt.Sprintf("action %q failed, but no press of the last %v waits for that; ignored", name, failedWithin))
		return
	}
	r := reader{m: m, p: p, kind: kindFailed, id: id, f: f}
	r.onlyKnows("id", "reason")
	what := fmt.Sprintf("action %q failed", name)
	if reason := r.text("reason", maxReason); reason != "" {
		what += ": " + reason
	}
	m.logf("plugin %s: %s", p.man.ID, what)
	if last.report != nil {
		last.report(fmt.Errorf("plugin %s, action %s: %w", p.man.ID, name, errSaidFailed))
	}
}
