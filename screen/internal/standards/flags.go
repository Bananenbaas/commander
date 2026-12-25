// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"maps"
	"path"
	"slices"
	"strings"
)

const raisedFrom = ". Raised from "

func byFinding(findings []Finding) map[key]Finding {
	m := make(map[key]Finding, len(findings))
	for _, f := range findings {
		m[f.key()] = f
	}
	return m
}

func mistakes(findings []Finding) []Finding {
	return slices.DeleteFunc(slices.Clone(findings), func(f Finding) bool { return !f.Always })
}

func tighten(entries []Exception, findings []Finding) []Exception {
	found := byFinding(findings)
	var out []Exception
	for _, e := range entries {
		f, ok := found[e.key()]
		if !ok || f.Always || !f.over() && !f.near() {
			continue
		}
		e.Number = min(e.Number, f.entry())
		out = append(out, e)
	}
	return sorted(out)
}

func take(entries []Exception, findings []Finding, reason, date string) []Exception {
	listed := byKey(tighten(entries, findings))
	for _, f := range findings {
		e, ok := listed[f.key()]
		if f.Always || byHand(f.Rule) || !f.over() && !f.near() || ok && f.Number <= e.Number {
			continue
		}
		why := reason
		if ok {
			base, _, _ := strings.Cut(e.Reason, raisedFrom)
			why = strings.TrimSuffix(base, ".") + raisedFrom + number(e.Number) + " to " + number(f.entry()) + ": " + reason
		}
		listed[f.key()] = Exception{Rule: f.Rule, Place: f.Place, What: f.What, Number: f.entry(), Reason: why, Date: date}
	}
	return sorted(slices.Collect(maps.Values(listed)))
}

type mover struct {
	list  []Exception
	found map[key]Finding
	from  map[key]string
}

func moved(entries []Exception, findings []Finding) ([]Exception, map[key]string) {
	m := mover{list: sorted(entries), found: byFinding(findings), from: map[key]string{}}
	for _, f := range findings {
		if f.Always || !f.over() {
			continue
		}
		i := slices.IndexFunc(m.list, func(e Exception) bool { return e.key() == f.key() })
		if i >= 0 && f.Number <= m.list[i].Number {
			continue
		}
		if f.Times {
			m.moveCount(f, i)
		} else if i < 0 {
			m.moveSize(f)
		}
	}
	return sorted(slices.DeleteFunc(m.list, func(e Exception) bool { return e.Number <= 0 })), m.from
}

func (m *mover) gone(e Exception) bool {
	_, there := m.found[e.key()]
	return !there
}

func (m *mover) sameThing(e Exception, f Finding) bool {
	if e.Rule != f.Rule || e.Number <= 0 || e.key() == f.key() {
		return false
	}
	kind, _, _ := strings.Cut(f.What, " ")
	was, _, _ := strings.Cut(e.What, " ")
	renamed := e.Place == f.Place && kind == was && slices.Contains([]string{"function", "width", "color"}, kind) && m.gone(e)
	return e.What == f.What || renamed
}

func (m *mover) moveSize(f Finding) {
	var fits, sameName []int
	for i, e := range m.list {
		if m.sameThing(e, f) && m.gone(e) && f.Number <= e.Number {
			fits = append(fits, i)
			if path.Base(e.Place) == path.Base(f.Place) {
				sameName = append(sameName, i)
			}
		}
	}
	if len(sameName) == 1 {
		fits = sameName
	}
	if len(fits) != 1 {
		return
	}
	e := &m.list[fits[0]]
	m.from[f.key()] = e.origin()
	e.Place, e.What, e.Number = f.Place, f.What, min(e.Number, f.entry())
}

func (m *mover) moveCount(f Finding, listed int) {
	need := f.Number
	if listed >= 0 {
		need -= m.list[listed].Number
	}
	room := map[int]float64{}
	sum := 0.0
	for i, e := range m.list {
		if left := e.Number - m.found[e.key()].Number; m.sameThing(e, f) && left > 0 {
			room[i] = left
			sum += left
		}
	}
	if sum < need {
		return
	}
	givers := slices.Sorted(maps.Keys(room))
	giver := m.list[givers[0]]
	m.from[f.key()] = giver.origin()
	for _, i := range givers {
		part := min(room[i], need)
		m.list[i].Number -= part
		need -= part
	}
	if listed >= 0 {
		m.list[listed].Number = f.Number
		return
	}
	giver.Place, giver.What, giver.Number = f.Place, f.What, f.Number
	m.list = append(m.list, giver)
}

func (e Exception) origin() string { return `"` + e.What + `" of ` + e.Place }
