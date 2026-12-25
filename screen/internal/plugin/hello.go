// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/action"
)

const (
	maxOffers   = 1000
	maxExamples = 20
	maxWarning  = 200
)

type Named struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Group    string   `json:"group,omitempty"`
	Example  []string `json:"example,omitempty"`
	Set      string   `json:"set,omitempty"`
	Choice   string   `json:"choice,omitempty"`
	Relative bool     `json:"relative,omitempty"`
	Confirm  bool     `json:"confirm,omitempty"`
	Warning  string   `json:"warning,omitempty"`
	Symbol   bool     `json:"symbol,omitempty"`
	Picture  bool     `json:"picture,omitempty"`
}

type helloIn struct {
	Values  []Named
	Actions []Named
	Signals []Named
	View    bool
}

const (
	kindValue  = "value"
	kindAction = "action"
	kindSignal = "signal"
)

var entryFields = map[string][]string{
	kindValue:  {"id", "name", "group", "example", "set", "choice", "relative"},
	kindAction: {"id", "name", "group", "example", "set", "choice", "relative", "confirm", "warning"},
	kindSignal: {"id", "name", "group", "example"},
}

func (m *Manager) hello(p *plug, body json.RawMessage) (bool, string) {
	f, err := readFields(body)
	var protocol *int
	if err != nil || f.into("protocol", &protocol) != nil {
		m.logOnce(p, "hello", "a hello that cannot be read; ignored")
		return false, ""
	}
	if protocol == nil || *protocol != Protocol {
		got := "none"
		if protocol != nil {
			got = fmt.Sprint(*protocol)
		}
		return false, fmt.Sprintf("%s%s, Commander speaks %d", badProtocol, got, Protocol)
	}
	r := reader{m: m, p: p, kind: "hello", f: f}
	r.onlyKnows("protocol", "values", "actions", "signals", "view")
	h := helloIn{
		Values:  m.offersOf(r, "values", kindValue),
		Actions: m.offersOf(r, "actions", kindAction),
		Signals: m.offersOf(r, "signals", kindSignal),
		View:    r.flag("view"),
	}
	m.iconsOf(p).mark(&h)
	m.markDangerous(p, h.Actions)
	if m.takeOffers(p, &h) {
		m.changed()
	}
	return true, ""
}

func (m *Manager) takeOffers(p *plug, h *helloIn) (changed bool) {
	m.mu.Lock()
	changed = !reflect.DeepEqual(p.offers, h)
	p.offers, p.greeted, p.view.last = h, true, nil
	for id := range p.values {
		if !listed(h.Values, id) {
			delete(p.values, id)
			changed = true
		}
	}
	for id := range p.signals {
		if !listed(h.Signals, id) {
			delete(p.signals, id)
			changed = true
		}
	}
	p.hellos++
	say := p.hellos <= helloLines
	m.sendViewLocked(p)
	m.mu.Unlock()
	if say {
		m.logf("plugin %s: offers %d values, %d actions, %d signals", p.man.ID, len(h.Values), len(h.Actions), len(h.Signals))
	} else {
		m.logOnce(p, "hellos", "sends hello again and again; the rest are not logged")
	}
	return changed
}

func listed(list []Named, id string) bool {
	return slices.ContainsFunc(list, func(n Named) bool { return n.ID == id })
}

func (m *Manager) offersOf(r reader, key, kind string) []Named {
	var list []json.RawMessage
	if r.f.into(key, &list) != nil {
		r.skip(key, "is not a list")
	}
	out := []Named{}
	seen := map[string]int{}
	for _, raw := range list {
		f, err := readFields(raw)
		if err != nil {
			m.logOnce(r.p, kind+" entry", fmt.Sprintf("%s in its hello that is not an object; left out", withArticle(kind)))
			continue
		}
		var id string
		_ = f.into("id", &id)
		at, twice := seen[id]
		if !action.ValidID(id) || twice {
			m.logOnce(r.p, kind+" id "+short(id), fmt.Sprintf("%s id %q is not letters, digits, - and _, or comes twice; left out", kind, short(id)))
			if twice && kind == kindAction {
				again := reader{m: m, p: r.p, kind: kind, id: id, f: f}.entry(id)
				out[at].Confirm = out[at].Confirm || again.Confirm
				out[at].Warning = cmp.Or(out[at].Warning, again.Warning)
			}
			continue
		}
		if len(out) == maxOffers {
			m.logOnce(r.p, "many "+key, fmt.Sprintf("its hello has more than %d %s; the rest is left out", maxOffers, key))
			continue
		}
		seen[id] = len(out)
		out = append(out, reader{m: m, p: r.p, kind: kind, id: id, f: f}.entry(id))
	}
	m.checkSets(r.p, kind, out)
	return inMenuOrder(out)
}

func (r reader) entry(id string) Named {
	known := entryFields[r.kind]
	r.onlyKnows(known...)
	n := Named{ID: id}
	if r.f.into("name", &n.Name) != nil {
		r.skip("name", errNotText.Error())
	}
	n.Name = cmp.Or(cleanText(n.Name, maxName), id)
	n.Group = r.text("group", maxName)
	n.Example = r.texts("example", maxExamples, maxText)
	if slices.Contains(known, "set") {
		n.Set, n.Choice, n.Relative = r.text("set", maxName), r.text("choice", maxName), r.flag("relative")
		if (n.Set == "") != (n.Choice == "") {
			r.skip("set", `and "choice" go together`)
			n.Set, n.Choice = "", ""
		}
		if n.Relative && n.Choice == "" {
			r.skip("relative", "is for a choice of a set")
			n.Relative = false
		}
	}
	if slices.Contains(known, "confirm") {
		raw, asked := r.f["confirm"]
		n.Confirm = asked && !bytes.Equal(bytes.TrimSpace(raw), []byte("false"))
		n.Warning = r.text("warning", maxWarning)
	}
	return n
}

type setKey struct{ group, set string }

func (m *Manager) checkSets(p *plug, kind string, list []Named) {
	taken := map[setKey]map[string]bool{}
	alone := func(n *Named) { n.Set, n.Choice, n.Relative = "", "", false }
	for i := range list {
		n := &list[i]
		if n.Set == "" {
			continue
		}
		k := setKey{n.Group, n.Set}
		if taken[k][n.Choice] {
			m.logOnce(p, kind+" choice "+n.Set+" "+n.Choice, fmt.Sprintf("%s %q: %q is already a choice of the set %q; it stands alone", kind, n.ID, n.Choice, n.Set))
			alone(n)
			continue
		}
		if taken[k] == nil {
			taken[k] = map[string]bool{}
		}
		taken[k][n.Choice] = true
	}
	for i := range list {
		if n := &list[i]; n.Set != "" && len(taken[setKey{n.Group, n.Set}]) == 1 {
			alone(n)
		}
	}
}

func inMenuOrder(list []Named) []Named {
	groups := map[string]int{"": 0}
	sets := map[setKey]int{}
	type spot struct{ group, line, at int }
	spots := make([]spot, len(list))
	for i, n := range list {
		if _, ok := groups[n.Group]; !ok {
			groups[n.Group] = len(groups)
		}
		spots[i] = spot{group: groups[n.Group], line: i, at: i}
		if n.Set == "" {
			continue
		}
		k := setKey{n.Group, n.Set}
		if first, ok := sets[k]; ok {
			spots[i].line = first
		} else {
			sets[k] = i
		}
	}
	slices.SortFunc(spots, func(a, b spot) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.line, b.line), cmp.Compare(a.at, b.at))
	})
	out := make([]Named, len(list))
	for i, s := range spots {
		out[i] = list[s.at]
	}
	return out
}

func offered(p *plug, id string, list func(*helloIn) []Named) bool {
	return p.offers != nil && listed(list(p.offers), id)
}

func valuesOf(h *helloIn) []Named  { return h.Values }
func actionsOf(h *helloIn) []Named { return h.Actions }
func signalsOf(h *helloIn) []Named { return h.Signals }
