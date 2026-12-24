// SPDX-License-Identifier: GPL-2.0-or-later

package light

import (
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

const (
	MaxPressAge = 5 * time.Second
	MaxPresses  = 32
)

const maxRepeatGap = 1100 * time.Millisecond

var modifiers = map[action.Key]bool{
	action.LCtrl: true, action.RCtrl: true, action.LShift: true, action.RShift: true,
	action.LAlt: true, action.RAlt: true, action.LWin: true, action.RWin: true,
}

type toggle struct {
	name    string
	trigger action.Key
	mods    map[action.Key]bool
	hold    time.Duration
}

type pendingHold struct {
	profile byte
	name    string
	trigger action.Key
	downAt  time.Time
}

type Engine struct {
	stacks     map[byte]*Stack
	start      time.Time
	active     byte
	states     map[byte]map[string]bool
	toggles    map[byte][]toggle
	down       map[action.Key]time.Time
	pending    []pendingHold
	presses    []Press
	count      int
	brightness int
	signals    map[string]bool
	signalled  map[byte][]string
}

func IsSignal(name string) bool {
	plugin, signal, ok := strings.Cut(name, ".")
	return ok && action.ValidID(plugin) && action.ValidID(signal)
}

func (e *Engine) SetSignals(on map[string]bool) {
	e.signals = on
}

func NewEngine(stacks map[byte]*Stack, start time.Time) *Engine {
	e := &Engine{
		stacks:     map[byte]*Stack{},
		start:      start,
		states:     map[byte]map[string]bool{},
		toggles:    map[byte][]toggle{},
		down:       map[action.Key]time.Time{},
		brightness: 100,
		signalled:  map[byte][]string{},
	}
	for p, s := range stacks {
		if s == nil {
			continue
		}
		e.stacks[p] = s
		e.states[p] = map[string]bool{}
		e.Start(p)
		for _, d := range s.states {
			if IsSignal(d.Name) {
				e.signalled[p] = append(e.signalled[p], d.Name)
			}
		}
		for _, d := range s.states {
			if d.Toggle == nil || len(d.Toggle.Keys) == 0 {
				continue
			}
			n := len(d.Toggle.Keys) - 1
			e.toggles[p] = append(e.toggles[p], toggle{d.Name, d.Toggle.Keys[n], keySet(d.Toggle.Keys[:n]), d.Hold})
		}
	}
	return e
}

func (e *Engine) Lit(p byte) bool { return e.stacks[p] != nil }

func (e *Engine) SetActive(p byte) {
	e.active = p
	e.pending = nil
}

func (e *Engine) Key(k action.Key, down bool, at time.Time) {
	if !down {
		delete(e.down, k)
		e.release(k, at)
		return
	}
	last, held := e.down[k]
	e.down[k] = at
	if held && at.Sub(last) <= maxRepeatGap {
		return
	}
	if led, ok := LEDOfKey(k); ok {
		e.presses = append(e.presses, Press{LED: led, At: at.Sub(e.start), N: e.count})
		e.count++
		e.prune(at)
	}
	e.dropPendingOf(k)
	mods := map[action.Key]bool{}
	for d := range e.down {
		if d != k && modifiers[d] {
			mods[d] = true
		}
	}
	e.flipToggles(k, mods, false)
	e.holdToggles(k, mods, at)
}

func (e *Engine) holdToggles(k action.Key, mods map[action.Key]bool, at time.Time) {
	for _, tg := range e.toggles[e.active] {
		if tg.hold <= 0 || tg.trigger != k || !sameSet(tg.mods, mods) {
			continue
		}
		e.dropPending(e.active, tg.name)
		e.pending = append(e.pending, pendingHold{e.active, tg.name, k, at})
	}
}

func (e *Engine) dropPendingOf(k action.Key) {
	kept := e.pending[:0]
	for _, h := range e.pending {
		if h.trigger != k {
			kept = append(kept, h)
		}
	}
	e.pending = kept
}

func (e *Engine) dropPending(p byte, name string) {
	for i, h := range e.pending {
		if h.profile == p && h.name == name {
			e.pending = append(e.pending[:i], e.pending[i+1:]...)
			return
		}
	}
}

func (e *Engine) release(k action.Key, at time.Time) {
	kept := e.pending[:0]
	for _, h := range e.pending {
		if h.trigger != k {
			kept = append(kept, h)
			continue
		}
		for _, tg := range e.toggles[h.profile] {
			if tg.name == h.name && at.Sub(h.downAt) >= tg.hold {
				e.states[h.profile][h.name] = !e.states[h.profile][h.name]
			}
		}
	}
	e.pending = kept
}

func (e *Engine) Sent(c action.Chord) {
	if len(c.Keys) == 0 {
		return
	}
	n := len(c.Keys) - 1
	e.flipToggles(c.Keys[n], keySet(c.Keys[:n]), true)
}

func (e *Engine) flipToggles(k action.Key, mods map[action.Key]bool, tap bool) {
	st := e.states[e.active]
	for _, tg := range e.toggles[e.active] {
		if (tap || tg.hold <= 0) && tg.trigger == k && sameSet(tg.mods, mods) {
			st[tg.name] = !st[tg.name]
		}
	}
}

func keySet(keys []action.Key) map[action.Key]bool {
	m := make(map[action.Key]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func sameSet(a, b map[action.Key]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func (e *Engine) Flip(p byte, name string) bool {
	st := e.states[p]
	v, ok := st[name]
	if !ok {
		return false
	}
	st[name] = !v
	return true
}

func (e *Engine) Start(p byte) {
	s := e.stacks[p]
	if s == nil {
		return
	}
	for _, d := range s.states {
		e.states[p][d.Name] = d.Start
	}
}

func (e *Engine) SetBrightness(pct int) {
	e.brightness = min(max(pct, 0), 100)
}

func (e *Engine) FPS() int {
	if s := e.stacks[e.active]; s != nil {
		return s.FPS()
	}
	return DefaultFPS
}

func (e *Engine) Payload(at time.Time) *proto.LightPayload {
	s := e.stacks[e.active]
	if s == nil {
		return nil
	}
	e.prune(at)
	return e.payload(s, at.Sub(e.start), &Input{Presses: e.presses, States: e.statesOf(e.active)})
}

func (e *Engine) statesOf(p byte) map[string]bool {
	names := e.signalled[p]
	if len(names) == 0 {
		return e.states[p]
	}
	out := make(map[string]bool, len(e.states[p]))
	for k, v := range e.states[p] {
		out[k] = v
	}
	for _, n := range names {
		out[n] = e.signals[n]
	}
	return out
}

func (e *Engine) Rest(p byte) *proto.LightPayload {
	s := e.stacks[p]
	if s == nil {
		return nil
	}
	return e.payload(s, 0, &Input{States: map[string]bool{}})
}

func (e *Engine) payload(s *Stack, t time.Duration, in *Input) *proto.LightPayload {
	return renderPayload(s, t, in, e.scale)
}

func renderPayload(s *Stack, t time.Duration, in *Input, scale func(uint8) byte) *proto.LightPayload {
	out := new(proto.LightPayload)
	for i, c := range s.Render(t, in) {
		proto.SetLED(out, i, scale(c.R), scale(c.G), scale(c.B))
	}
	return out
}

func (e *Engine) Scaled(p *proto.LightPayload) *proto.LightPayload {
	out := new(proto.LightPayload)
	for i, v := range p {
		out[i] = e.scale(v)
	}
	return out
}

func (e *Engine) scale(v uint8) byte { return byte(int(v) * e.brightness / 100) }

func (e *Engine) prune(at time.Time) {
	now := at.Sub(e.start)
	i := 0
	for i < len(e.presses) && now-e.presses[i].At > MaxPressAge {
		i++
	}
	if n := len(e.presses) - MaxPresses; n > i {
		i = n
	}
	if i > 0 {
		e.presses = append(e.presses[:0], e.presses[i:]...)
	}
}
