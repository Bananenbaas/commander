// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/audio"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type Session = audio.Session

type Audio interface {
	Sessions() (system Session, programs []Session, err error)
	SetSystemLevel(level int) error
	SetProgramLevel(id string, level int) error
	Changes() <-chan struct{}
}

type mixerKeyboard interface {
	WriteMixerList(b []byte) error
	SendFrame(f [64]byte) error
}

const maxPrograms = proto.MaxMixerRows - 1

const mixBackoff = 5 * time.Second

const mixSettle = 600 * time.Millisecond

const levelGap = 50 * time.Millisecond

const (
	mixRead = iota
	mixSet
	mixWrite
	mixKinds
)

type mixer struct {
	audio   Audio
	changes <-chan struct{}
	dirty   bool
	after   time.Time
	settled time.Time
	owed    bool
	first   map[string]int
	reads   int
	shown   []string
	list    []string
	sent    [3]*[64]byte
	isNews  bool
	muted   bool
	levels  []int
	logged  [mixKinds]bool
}

func (m *mixer) forget() {
	m.sent, m.levels, m.isNews = [3]*[64]byte{}, nil, true
}

func (l *loop) resetMixer() {
	m := &l.mix
	m.list = nil
	m.forget()
	m.dirty = m.audio != nil
}

func (l *loop) drainChanges() {
	m := &l.mix
	for m.changes != nil {
		select {
		case _, ok := <-m.changes:
			if !ok {
				m.changes = nil
				return
			}
			m.dirty = true
		default:
			return
		}
	}
}

func (l *loop) mixLog(kind int, format string, args ...any) {
	if !l.mix.logged[kind] {
		l.mix.logged[kind] = true
		l.logf(format, args...)
	}
}

func (l *loop) mixerKB() (mixerKeyboard, bool) {
	if l.mix.audio == nil || l.kb == nil || l.paused {
		return nil, false
	}
	mk, ok := l.kb.(mixerKeyboard)
	return mk, ok
}

func (l *loop) mixStep(ctx context.Context) {
	m := &l.mix
	mk, ok := l.mixerKB()
	if !ok || !m.dirty || l.now().Before(m.after) || l.lightsFirst() || l.locked() {
		return
	}
	m.dirty = false
	sys, progs, err := m.audio.Sessions()
	if err != nil {
		l.mixLog(mixRead, "reading the volumes: %v; the mixer page waits for the next change", err)
		return
	}
	m.logged[mixRead] = false
	progs = l.pickPrograms(progs)
	if err := l.sendMixer(mk, sys, progs); err != nil {
		m.list = nil
		m.forget()
		if errors.Is(err, keyboard.ErrStreamStalled) || errors.Is(err, device.ErrDisconnected) || errors.Is(err, device.ErrClosed) {
			l.logf("writing the mixer page: %v; opening the keyboard again", err)
			l.drop(ctx)
			return
		}
		m.dirty, m.after = true, l.now().Add(mixBackoff)
		l.mixLog(mixWrite, "writing the mixer page: %v; trying again in %v", err, mixBackoff)
		return
	}
	m.logged[mixWrite] = false
}

func (l *loop) mixDue() (time.Duration, bool) {
	if _, ok := l.mixerKB(); !ok || !l.mix.dirty {
		return 0, false
	}
	until := l.mix.after.Sub(l.now())
	return until, until > 0
}

func (l *loop) pickPrograms(progs []Session) []Session {
	m := &l.mix
	if m.first == nil {
		m.first = map[string]int{}
	}
	m.reads++
	for _, p := range progs {
		if _, ok := m.first[p.ID]; !ok {
			m.first[p.ID] = m.reads
		}
	}
	seen := func(a, b Session) int {
		return cmp.Or(cmp.Compare(m.first[a.ID], m.first[b.ID]), cmp.Compare(a.ID, b.ID))
	}
	var picked, rest []Session
	for _, p := range progs {
		if p.Active && slices.Contains(m.shown, p.ID) {
			picked = append(picked, p)
		} else {
			rest = append(rest, p)
		}
	}
	slices.SortStableFunc(rest, func(a, b Session) int {
		if a.Active != b.Active {
			if a.Active {
				return -1
			}
			return 1
		}
		return seen(a, b)
	})
	picked = append(picked, rest[:min(len(rest), max(maxPrograms-len(picked), 0))]...)
	slices.SortStableFunc(picked, seen)
	return picked
}

func (l *loop) sendMixer(mk mixerKeyboard, sys Session, progs []Session) error {
	m := &l.mix
	names := make([]string, len(progs))
	levels := make([]int, len(progs))
	ids := make([]string, len(progs))
	for i, p := range progs {
		names[i], levels[i], ids[i] = p.Name, p.Level, p.ID
	}
	if m.list == nil || !slices.Equal(m.list, names) {
		rows := []proto.MixerRow{{Name: proto.SystemRow}}
		for _, p := range progs {
			rows = append(rows, proto.MixerRow{Name: p.Name})
		}
		b, err := proto.MixerList(rows)
		if err != nil {
			return err
		}
		m.list = nil
		m.forget()
		err = mk.WriteMixerList(b)
		m.settled, m.owed = l.now().Add(mixSettle), true
		if err != nil {
			return err
		}
		m.list, m.shown = names, ids
		m.dirty, m.after = true, m.settled
		return nil
	}
	m.shown = ids
	m.levels, m.muted = levels, sys.Muted
	frames := append(proto.ProgramLevelFrames(levels), proto.SystemLevelFrame(sys.Level, sys.Muted))
	i := slices.IndexFunc(frames, func(f [64]byte) bool { return !m.has(f) })
	if i < 0 {
		return nil
	}
	if err := mk.SendFrame(frames[i]); err != nil {
		return err
	}
	m.sent[i] = &frames[i]
	m.after = l.now().Add(levelGap)
	if slices.ContainsFunc(frames, func(f [64]byte) bool { return !m.has(f) }) {
		m.dirty = true
	} else if m.isNews {
		m.isNews = false
		appdata.Detailf("KB7: sent the volumes for the mixer: system %d%%, programs %v", sys.Level, levels)
	}
	return nil
}

func (m *mixer) has(f [64]byte) bool {
	return slices.ContainsFunc(m.sent[:], func(was *[64]byte) bool { return was != nil && *was == f })
}
func (l *loop) systemSlide(ev proto.SystemSlide) {
	m := &l.mix
	if _, ok := l.mixerKB(); !ok {
		return
	}
	v := min(max(ev.Level, 0), 100)
	if err := m.audio.SetSystemLevel(v); err != nil {
		l.mixLog(mixSet, "setting the volume: %v", err)
		return
	}
	m.logged[mixSet] = false
	if m.sent[2] != nil {
		f := proto.SystemLevelFrame(v, m.muted)
		m.sent[2] = &f
	}
}

func (l *loop) programSlide(ev proto.ProgramSlide) {
	m := &l.mix
	if _, ok := l.mixerKB(); !ok || m.list == nil || ev.Row < 1 || ev.Row > len(m.shown) {
		return
	}
	v := min(max(ev.Level, 0), 100)
	if err := m.audio.SetProgramLevel(m.shown[ev.Row-1], v); err != nil {
		l.mixLog(mixSet, "setting the volume: %v", err)
		return
	}
	m.logged[mixSet] = false
	if ev.Row <= len(m.levels) {
		m.levels[ev.Row-1] = v
		if at := (ev.Row - 1) / 2; m.sent[at] != nil {
			m.sent[at] = &proto.ProgramLevelFrames(m.levels)[at]
		}
	}
}

const redrawMain = 0x20

func (l *loop) mixRedraw() {
	m := &l.mix
	if m.audio == nil {
		return
	}
	m.forget()
	m.dirty = true
	if drawn := l.now().Add(mixSettle); drawn.After(m.after) {
		m.after = drawn
	}
}
