// SPDX-License-Identifier: GPL-2.0-or-later

package guest

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"
)

type modelRust struct {
	hung     bool
	deaf     bool
	asleep   bool
	stopping bool
	noInput  bool
	greeted  bool
	kind     bool
	calls    []modelCall
	units    []*modelUnit
	writes   []modelWrite
	lines    []happened
	asked    Count
	r        *rand.Rand
	no       int
	longer   int
	run      inRun
}

type modelCall struct {
	call
	at time.Time
}

type modelUnit struct {
	name    Unit
	n       Count
	gen     Count
	open    bool
	closing bool
	resend  bool
	down    [3]bool
	said    []Event
}

type modelWrite struct {
	id    Count
	of    Use
	until time.Time
	guess time.Time
}

func (m *modelRust) chance(percent int) bool { return m.r.IntN(100) < percent }

func (m *modelRust) says(msg message) { m.lines = append(m.lines, lineRead{m.run, msg, nil}) }

func (m *modelRust) unit(name Unit) *modelUnit {
	for _, u := range m.units {
		if u.name == name {
			return u
		}
	}
	return nil
}

func (m *modelRust) event(u *modelUnit, name eventName, gen Count, data any) {
	u.n++
	e := Event{name, Use{u.name, gen}, u.n, data}
	u.said = append(u.said, e)
	m.says(e)
}

func (m *modelRust) status(u *modelUnit, s State) {
	m.event(u, "status", u.gen, Status{State: s})
}

func (m *modelRust) hears(msg message, now time.Time) {
	c, ok := msg.(call)
	if !ok {
		return
	}
	if c.name == "save" && !(m.chance(m.no)) {
		most := int64(c.within)
		if m.chance(m.longer) {
			most = maxWithin
		}
		took := m.r.Int64N(most + 1)
		guess := took
		if m.chance(m.longer) {
			guess = m.r.Int64N(took + 1)
		}
		at := func(ms int64) time.Time { return now.Add(time.Duration(ms) * time.Millisecond) }
		m.writes = append(m.writes, modelWrite{c.id, c.of, at(took), at(guess)})
	}
	m.calls = append(m.calls, modelCall{c, now})
}

func (m *modelRust) writing(now time.Time) bool {
	return slices.ContainsFunc(m.writes, func(w modelWrite) bool { return w.until.After(now) })
}

func (m *modelRust) saysLeft(now time.Time) (ms int64) {
	for _, w := range m.writes {
		if w.until.After(now) {
			ms = max(ms, w.guess.Sub(now).Milliseconds(), 1)
		}
	}
	return ms
}

func (m *modelRust) writeOf(id Count) *modelWrite {
	for i := range m.writes {
		if m.writes[i].id == id {
			return &m.writes[i]
		}
	}
	return nil
}

func (m *modelRust) writesTo(of Use, now time.Time) bool {
	return slices.ContainsFunc(m.writes, func(w modelWrite) bool { return w.of == of && w.until.After(now) })
}

func (m *modelRust) isOver(now time.Time) bool {
	return !m.hung && (m.stopping || m.noInput) && !m.writing(now)
}

func (m *modelRust) fails(id Count, code Code) { m.says(answer{id: id, fail: &Fail{Code: code}}) }

func (m *modelRust) ok(id Count, result string) { m.says(answer{id: id, result: []byte(result)}) }

func (m *modelRust) answersOne(now time.Time) bool {
	if m.hung || len(m.calls) == 0 {
		return false
	}
	i := m.r.IntN(len(m.calls))
	if unit := m.calls[i].of.Unit; unit != "" {
		i = slices.IndexFunc(m.calls, func(c modelCall) bool { return c.of.Unit == unit })
	}
	c := m.calls[i]
	if c.name == "save" {
		if w := m.writeOf(c.id); w != nil && w.until.After(now) {
			return false
		}
	}
	if c.name == "release" && m.writesTo(c.of, now) {
		return false
	}
	m.calls = slices.Delete(m.calls, i, i+1)
	if c.name != "stop" && c.name != "save" && now.Sub(c.at) >= time.Duration(c.within)*time.Millisecond {
		m.fails(c.id, CodeTooLate)
		return true
	}
	m.answersTo(c, now)
	if m.chance(m.no) && len(m.lines) > 0 {
		m.lines = append(m.lines, m.lines[len(m.lines)-1])
	}
	return true
}

func (m *modelRust) answersTo(c modelCall, now time.Time) {
	switch c.name {
	case "hello":
		m.hello(c.id)
	case "ping":
		m.ok(c.id, fmt.Sprintf(`{"units":1,"critical_ms":%d}`, m.saysLeft(now)))
	case "stop":
		m.stopping = true
		m.ok(c.id, "{}")
	case "use":
		m.opens(c)
	case "release":
		m.closes(c)
	case "save":
		if m.writeOf(c.id) == nil {
			m.fails(c.id, []Code{CodeBusy, CodeHeld, CodeTooLate}[m.r.IntN(3)])
			return
		}
		m.ok(c.id, `{"outcome":"stored"}`)
	case "sleep":
		m.asleep = true
		m.ok(c.id, "{}")
	case "wake":
		m.wakes()
		m.ok(c.id, "{}")
	case "down":
		m.ok(c.id, `{"down":false}`)
	default:
		if m.chance(m.no) {
			m.fails(c.id, CodeFailed)
			return
		}
		m.ok(c.id, "{}")
	}
}

func (m *modelRust) hello(id Count) {
	if m.chance(m.no) {
		m.fails(id, []Code{CodeOtherCopy, CodeProtocol, CodeFailed}[m.r.IntN(3)])
		return
	}
	m.greeted = true
	m.ok(id, `{"protocol":1,"version":"model","families":[]}`)
}

func (m *modelRust) wakes() {
	m.asleep = false
	for _, u := range m.units {
		u.resend = u.open
	}
}

func (m *modelRust) opens(c modelCall) {
	u := m.unit(c.of.Unit)
	switch {
	case u == nil:
		m.fails(c.id, CodeNotConnected)
	case m.chance(m.no) || u.open:
		m.fails(c.id, []Code{CodeHeld, CodeBusy, CodeNotAllowed}[m.r.IntN(3)])
	default:
		u.gen, u.open, u.closing, u.resend = c.of.Gen, true, false, true
		m.ok(c.id, "{}")
	}
}

func (m *modelRust) closes(c modelCall) {
	u := m.unit(c.of.Unit)
	switch {
	case u == nil || !u.open || u.gen != c.of.Gen:
		m.fails(c.id, CodeNotConnected)
	case m.chance(m.no):
		code := []Code{CodeBusy, CodeTooLate, CodeFailed, CodeStopping}[m.r.IntN(4)]
		u.closing = u.closing || code == CodeFailed || code == CodeStopping
		m.fails(c.id, code)
	default:
		first := m.chance(50)
		if first {
			m.ok(c.id, "{}")
		}
		m.isClosed(u)
		if !first {
			m.ok(c.id, "{}")
		}
	}
}

func (m *modelRust) isClosed(u *modelUnit) {
	u.open, u.closing, u.resend = false, false, false
	m.status(u, StateClosed)
}

func (m *modelRust) deviceActs(now time.Time) bool {
	if m.hung || !m.greeted {
		return false
	}
	if len(m.units) == 0 || len(m.units) < 3 && m.chance(5) {
		m.asked++
		u := &modelUnit{name: Unit(fmt.Sprintf("u%d", m.asked))}
		m.units = append(m.units, u)
		m.event(u, "found", 0, Found{})
		return true
	}
	i := m.r.IntN(len(m.units))
	u := m.units[i]
	switch {
	case u.closing && !m.writesTo(Use{u.name, u.gen}, now):
		m.isClosed(u)
	case u.resend && (!m.asleep || m.kind):
		u.resend = false
		m.status(u, StateReady)
	case !u.open:
		if u.gen == 0 || !m.chance(m.no) {
			return false
		}
		if m.chance(50) {
			m.status(u, StateReady)
		}
		m.event(u, "press", u.gen, Press{Control: ControlKey, Index: 1, Down: true})
	default:
		m.acts(i, u)
	}
	return true
}

func (m *modelRust) acts(i int, u *modelUnit) {
	switch n := m.r.IntN(100); {
	case n < 70:
		k := m.r.IntN(len(u.down))
		u.down[k] = !u.down[k]
		m.event(u, "press", u.gen, Press{Control: ControlKey, Index: uint16(k), Down: u.down[k]})
	case n < 80 && !m.asleep:
		m.status(u, StateReady)
	case n < 84:
		m.status(u, []State{StateHeld, StateSilent, StatePaused, StateOpening, StateStopping}[m.r.IntN(5)])
		u.resend = true
	case n < 90 && m.chance(3*m.no):
		u.n++
	case n < 94 && m.chance(3*m.no):
		m.says(u.said[max(0, len(u.said)-1-m.r.IntN(4))])
	case n < 96 && u.gen > 1 && m.chance(3*m.no):
		m.event(u, "status", u.gen-1, Status{State: StateClosed})
	case n < 97 && m.chance(m.no):
		m.event(u, "fault", u.gen, Fault{Thread: ThreadDevice})
		u.resend = true
	case n < 98 && m.chance(m.no):
		m.event(u, "gone", 0, Nothing{})
		m.units = slices.Delete(m.units, i, i+1)
	case n < 99 && m.chance(m.no):
		m.isClosed(u)
	default:
		m.event(u, "progress", u.gen, Progress{Rev: 1})
	}
}
