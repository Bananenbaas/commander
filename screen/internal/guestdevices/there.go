// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const sameLineAfter = time.Minute

type there struct {
	c     *core
	units map[guest.Place]layout.Unit
	spots map[string]*spot
}

type spot struct {
	at     guest.Place
	isLost bool
	others []guest.Place
}

func newThere(c *core) there {
	return there{c: c, units: map[guest.Place]layout.Unit{}, spots: map[string]*spot{}}
}

func (t *there) found(w found) (id string, ok bool) {
	if _, twice := t.units[w.at]; twice {
		return w.f.Key, true
	}
	what := fmt.Sprintf("%s (%s, %s, %s)", w.f.Name, w.f.Key, w.f.USB, w.f.Access)
	u, _, err := layout.TakeUnit(unitOf(w.f))
	if err != nil {
		t.c.rarely("bad "+w.f.Key, "%s is left out: %v", w.at.Unit, err)
		return "", false
	}
	t.units[w.at] = u
	s := t.spots[u.ID]
	if s != nil && !s.isLost && s.at.Run == w.at.Run {
		s.others = append(s.others, w.at)
		t.c.rarely("waits "+u.ID, "%s is %s too, and waits until %s goes", w.at.Unit, what, s.at.Unit)
		return u.ID, true
	}
	t.c.rarely("found "+u.ID, "%s is %s", w.at.Unit, what)
	t.puts(w.at, nil)
	return u.ID, true
}

func (t *there) puts(at guest.Place, others []guest.Place) {
	u := t.units[at]
	t.spots[u.ID] = &spot{at: at, others: others}
	t.c.do(put{u, at})
}

func (t *there) gone(at guest.Place) {
	u, known := t.units[at]
	if !known {
		return
	}
	delete(t.units, at)
	s := t.spots[u.ID]
	switch {
	case s == nil:
	case s.at != at:
		s.others = slices.DeleteFunc(s.others, func(other guest.Place) bool { return other == at })
	case len(s.others) > 0:
		t.puts(s.others[0], s.others[1:])
	default:
		t.takes(u.ID)
	}
}

func (t *there) takes(id string) {
	delete(t.spots, id)
	t.c.do(take{id})
}

func (t *there) loses(id string) {
	t.spots[id] = &spot{isLost: true}
	t.c.do(lose{id, device.Refusal{Kind: device.Failed}})
}

func (t *there) listed(run int) {
	for _, id := range slices.Sorted(maps.Keys(t.spots)) {
		switch s := t.spots[id]; {
		case !s.isLost && s.at.Run >= run:
		case !t.c.isLeftOut(id):
			t.takes(id)
		case !s.isLost:
			t.loses(id)
		}
	}
	maps.DeleteFunc(t.units, func(at guest.Place, _ layout.Unit) bool { return at.Run < run })
}

func (t *there) takesAll() {
	for _, id := range slices.Sorted(maps.Keys(t.spots)) {
		t.takes(id)
	}
	clear(t.units)
}

type rarely map[string]*said

type said struct {
	at   time.Time
	left int
}

func (c *core) rarely(what, format string, args ...any) {
	s := c.log[what]
	if s != nil && c.now.Sub(s.at) < sameLineAfter {
		s.left++
		return
	}
	text := fmt.Sprintf(format, args...)
	if s != nil && s.left > 0 {
		text += fmt.Sprintf("; %d lines like this were left out", s.left)
	}
	c.log[what] = &said{at: c.now}
	c.note("%s", text)
}
