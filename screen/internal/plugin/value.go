// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"encoding/json"
	"fmt"
	"hash/crc32"
	"math"
	"reflect"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	maxNumber = 1e15
	maxUnit   = 16
	valuesGap = 100 * time.Millisecond
)

func (m *Manager) value(p *plug, body json.RawMessage) {
	f, err := readFields(body)
	var id string
	var text, picture *string
	if err != nil || f.into("id", &id) != nil || f.into("text", &text) != nil || f.into("picture", &picture) != nil {
		m.logOnce(p, "value", "a value that cannot be read; ignored")
		return
	}
	m.mu.Lock()
	known := offered(p, id, valuesOf)
	dir := p.man.Dir
	m.mu.Unlock()
	name := short(id)
	if !known {
		m.logOnce(p, "value id "+name, fmt.Sprintf("value %q is not in its hello; ignored", name))
		return
	}
	r := reader{m: m, p: p, kind: kindValue, id: id, f: f}
	r.onlyKnows("id", "text", "symbol", "picture", "color", "number", "unit", "min", "max")
	var nv Value
	r.color(&nv)
	switch {
	case picture != nil:
		path, err := inside(dir, *picture)
		if err != nil {
			m.logOnce(p, "picture "+short(*picture), fmt.Sprintf("value %q: picture refused: %s", name, err))
			return
		}
		nv.Picture = path
	case text != nil:
		nv.Text = cleanText(*text, maxText)
		nv.Symbol = r.symbol(dir)
	default:
		m.logOnce(p, "value empty "+name, fmt.Sprintf("value %q has neither text nor picture; ignored", name))
		return
	}
	nv.Scale = r.scale()
	m.mu.Lock()
	old, had := p.values[id]
	changed := p.out != nil && offered(p, id, valuesOf) && !(had && reflect.DeepEqual(old, nv))
	if changed {
		p.values[id] = nv
	}
	m.mu.Unlock()
	if changed {
		m.valuesChanged()
	}
}

func (r reader) color(v *Value) {
	var s *string
	if r.f.into("color", &s) != nil {
		r.skip("color", errNotText.Error())
		return
	}
	if s == nil {
		return
	}
	c, err := parseColor(*s)
	if err != nil {
		r.m.logOnce(r.p, "color "+short(*s), fmt.Sprintf("value %q: %s; the button's color is used", short(r.id), err))
		return
	}
	v.Color = &c
}

func (r reader) number(key string) *float64 {
	var n *float64
	if r.f.into(key, &n) != nil || n != nil && math.Abs(*n) > maxNumber {
		r.skip(key, "is not a number from -1e15 to 1e15")
		return nil
	}
	return n
}

func (r reader) scale() Scale {
	s := Scale{Number: r.number("number")}
	if s.Number == nil {
		return s
	}
	s.Unit, s.Min, s.Max = r.text("unit", maxUnit), r.number("min"), r.number("max")
	if s.Min != nil && s.Max != nil && *s.Min >= *s.Max {
		r.skip("min", `is not below "max"`)
		s.Min, s.Max = nil, nil
	}
	return s
}

func (m *Manager) valuesChanged() {
	if m.o.OnValues == nil {
		return
	}
	m.mu.Lock()
	if m.closed || m.valuesWait != nil {
		m.mu.Unlock()
		return
	}
	if wait := valuesGap - time.Since(m.valuesAt); wait > 0 {
		m.valuesWait = time.AfterFunc(wait, func() {
			defer panics.Log()
			m.valuesLater()
		})
		m.mu.Unlock()
		return
	}
	m.valuesAt = time.Now()
	m.mu.Unlock()
	m.o.OnValues()
}

func (m *Manager) valuesLater() {
	m.mu.Lock()
	closed := m.closed
	m.valuesWait, m.valuesAt = nil, time.Now()
	m.mu.Unlock()
	if !closed {
		m.o.OnValues()
	}
}

func (m *Manager) Values(id string) map[string]Live {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]Live{}
	p := m.plugins[id]
	if p == nil {
		return out
	}
	for v, now := range p.values {
		l := Live{Text: now.Text, Symbol: now.Symbol, Picture: now.Picture != "", Scale: now.Scale}
		if l.Picture {
			l.Drawing = crc32.ChecksumIEEE([]byte(now.Picture))
		}
		if c := now.Color; c != nil {
			l.Color = fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
		}
		out[v] = l
	}
	return out
}
