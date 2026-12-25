// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"fmt"
)

func (m *Manager) value(p *plug, body json.RawMessage) {
	var v valueIn
	if err := json.Unmarshal(body, &v); err != nil {
		m.logOnce(p, "value", "a value that cannot be read; ignored")
		return
	}
	m.mu.Lock()
	known := offered(p, v.ID, valuesOf)
	dir := p.man.Dir
	m.mu.Unlock()
	id := short(v.ID)
	if !known {
		m.logOnce(p, "value id "+id, fmt.Sprintf("value %q is not in its hello; ignored", id))
		return
	}
	var nv Value
	if v.Color != nil {
		c, err := parseColor(*v.Color)
		if err != nil {
			m.logOnce(p, "color "+short(*v.Color), fmt.Sprintf("value %q: %s; the button's color is used", id, err))
		} else {
			nv.Color = &c
		}
	}
	switch {
	case v.Picture != nil:
		path, err := inside(dir, *v.Picture)
		if err != nil {
			m.logOnce(p, "picture "+short(*v.Picture), fmt.Sprintf("value %q: picture refused: %s", id, err))
			return
		}
		nv.Picture = path
	case v.Text != nil:
		nv.Text = cleanText(*v.Text, maxText)
	default:
		m.logOnce(p, "value empty "+id, fmt.Sprintf("value %q has neither text nor picture; ignored", id))
		return
	}
	m.mu.Lock()
	old, had := p.values[v.ID]
	same := had && sameValue(old, nv)
	if !same && p.out != nil {
		if offered(p, v.ID, valuesOf) {
			p.values[v.ID] = nv
		} else {
			same = true
		}
	}
	m.mu.Unlock()
	if !same {
		m.changed()
	}
}

func sameValue(a, b Value) bool {
	if a.Text != b.Text || a.Picture != b.Picture || (a.Color == nil) != (b.Color == nil) {
		return false
	}
	return a.Color == nil || *a.Color == *b.Color
}
