// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bytes"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	viewGap     = 500 * time.Millisecond
	slowestView = 1
	fastestView = 10
)

type shownOn struct {
	values []layout.PluginValue
	rate   int
}

type viewSent struct {
	last []byte
	at   time.Time
	wait *time.Timer
}

func (m *Manager) View(device string, shown []layout.PluginValue, perSecond int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.inView[device] = shownOn{values: shown, rate: min(max(perSecond, slowestView), fastestView)}
	for _, p := range m.plugins {
		m.sendViewLocked(p)
	}
}

func (m *Manager) viewOfLocked(p *plug) []byte {
	values := map[string]int{}
	for _, on := range m.inView {
		for _, v := range on.values {
			if v.Plugin == p.man.ID && offered(p, v.Value, valuesOf) {
				values[v.Value] = max(values[v.Value], on.rate)
			}
		}
	}
	return viewOut(values)
}

func (m *Manager) sendViewLocked(p *plug) {
	if p.out == nil || !p.greeted || !p.offers.View || p.view.wait != nil {
		return
	}
	msg := m.viewOfLocked(p)
	if bytes.Equal(msg, p.view.last) {
		return
	}
	if wait := viewGap - time.Since(p.view.at); wait > 0 {
		m.viewLaterLocked(p, wait)
		return
	}
	select {
	case p.out <- msg:
		p.view.last, p.view.at = msg, time.Now()
	default:
		m.viewLaterLocked(p, viewGap)
	}
}

func (m *Manager) viewLaterLocked(p *plug, wait time.Duration) {
	out := p.out
	p.view.wait = time.AfterFunc(wait, func() {
		defer panics.Log()
		m.mu.Lock()
		defer m.mu.Unlock()
		if p.out == out {
			p.view.wait = nil
			m.sendViewLocked(p)
		}
	})
}

func (p *plug) forgetView() {
	if p.view.wait != nil {
		p.view.wait.Stop()
	}
	p.view = viewSent{}
}
