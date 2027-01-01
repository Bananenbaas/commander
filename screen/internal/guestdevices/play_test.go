// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/module"
)

const (
	keyboard uint16 = 0xff02
	mouse    uint16 = 0xff01
	pad      uint16 = 0xff04
	reader   uint16 = 0xff03
	headset  uint16 = 0x0510
)

var errNo = errors.New("no")

type play struct {
	*testing.T
	c     *core
	now   time.Time
	wake  time.Time
	did   []string
	notes []string
	seen  []uint16
	run   int
}

func newPlay(t *testing.T) *play {
	return &play{T: t, c: newCore("devices.exe"), now: time.Unix(1000, 0)}
}

func text(d deed) string {
	switch d := d.(type) {
	case look:
		return "look"
	case start:
		return "start"
	case again:
		return "again"
	case skip:
		return fmt.Sprintf("skip %q", d.numbers)
	case list:
		return "list"
	case end:
		return "end"
	case put:
		return fmt.Sprintf("put %s %d.%s", d.unit.ID, d.at.Run, d.at.Unit)
	case take:
		return "take " + d.id
	case lose:
		return fmt.Sprintf("lose %s %d", d.id, d.why.Kind)
	case tell:
		return fmt.Sprintf("tell %q", d.missing)
	case fileDone:
		return "done"
	}
	return ""
}

func (p *play) happens(what happened) {
	p.Helper()
	for _, d := range p.c.step(p.now, what) {
		switch d := d.(type) {
		case wakeAt:
			p.wake = d.at
		case note:
			p.notes = append(p.notes, d.text)
		default:
			p.did = append(p.did, text(d))
		}
	}
}

func (p *play) passes(d time.Duration) {
	p.Helper()
	for end := p.now.Add(d); ; {
		if p.wake.IsZero() || p.wake.After(end) {
			p.now = end
			return
		}
		if p.wake.After(p.now) {
			p.now = p.wake
		}
		was := p.wake
		p.happens(tick{})
		if p.wake.Equal(was) {
			p.Fatalf("after the timer something is still due: %q", p.did)
		}
	}
}

func (p *play) want(what string, want ...string) {
	p.Helper()
	if !slices.Equal(p.did, want) {
		p.Errorf("%s: %q, want %q", what, p.did, want)
	}
	p.did = nil
}

func (p *play) sees(products ...uint16) {
	p.Helper()
	p.seen = products
	var l []device.Plugged
	for _, n := range products {
		l = append(l, device.Plugged{Vendor: 0x1532, Product: n, Path: fmt.Sprint(n)})
	}
	p.happens(plugged{l, nil})
}

func (p *play) changes(products ...uint16) {
	p.Helper()
	p.happens(pluggedChanged{})
	p.passes(changeWait)
	p.sees(products...)
	p.passes(changeAgain)
	p.sees(products...)
}

func (p *play) becomes(phase module.Phase, cause guest.Cause, off bool) {
	p.Helper()
	p.happens(became{guest.Now{Phase: phase, Cause: cause, Off: off}})
}

func (p *play) runs() {
	p.Helper()
	p.run++
	p.becomes(module.Starting, "", false)
	p.becomes(module.Running, "", false)
}

func (p *play) lists() { p.Helper(); p.happens(listed{p.run, nil}) }

func (p *play) dies(cause guest.Cause, off bool) {
	p.Helper()
	p.becomes(module.Stopping, cause, false)
	p.becomes(module.Stopped, cause, off)
}

func (p *play) at(unit guest.Unit) guest.Place { return guest.Place{Run: p.run, Unit: unit} }

func (p *play) finds(unit guest.Unit, f guest.Found) { p.Helper(); p.happens(found{p.at(unit), f}) }

func (p *play) loses(unit guest.Unit) { p.Helper(); p.happens(gone{p.at(unit)}) }

func (p *play) turns(on bool, ids ...string) {
	p.Helper()
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = on
	}
	p.happens(switched{m})
}

func (p *play) noted(part string) int { return strings.Count(strings.Join(p.notes, "\n"), part) }

var (
	theKeyboard = toy("keyboard", "keyboard", lighting("keys"))
	theMouse    = toy("mouse", "mouse", lighting("logo", "wheel"))
	thePad      = toy("pad", "keyboard", lighting("keys"))
)

const (
	keyboardID = "razer-keyboard"
	mouseID    = "razer-mouse"
	padID      = "razer-pad"
)

func inPlay(t *testing.T) *play {
	t.Helper()
	p := newPlay(t)
	p.happens(begun{})
	p.sees(keyboard)
	p.runs()
	p.finds("u1", theKeyboard)
	p.turns(true, keyboardID)
	p.lists()
	p.want("a keyboard", "look", "start", "list", "put razer-keyboard 1.u1")
	return p
}
