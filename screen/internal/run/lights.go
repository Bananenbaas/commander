// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/light"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

const quiet = 2500 * time.Millisecond

const lockWait = 250 * time.Millisecond

const restLimit = 2 * lockWait

const restRead = time.Millisecond

const silentDump = 2

const longSilence = 1800 * time.Millisecond

type lateAnswers interface {
	LightsReady() bool
	LightsSilentFor() time.Duration
}

func (l *loop) locked() bool {
	if l.lockHeld == nil {
		return false
	}
	now := l.now()
	if !l.lockHeld() {
		if l.lockOn {
			l.lightUntil = now.Add(lockWait)
			held := now.Sub(l.lockFrom)
			l.trace.LightingPause(false, held)
			appdata.Detailf("a lock key was held for %dms: no lighting was sent meanwhile", held.Milliseconds())
		}
		l.lockOn = false
		return now.Before(l.lockUntil)
	}
	l.lockUntil = now.Add(lockWait)
	if l.lockOn {
		return true
	}
	l.lockOn, l.lockFrom = true, now
	l.trace.LightingPause(true, 0)
	l.lockPauses++
	if !l.lockLogged {
		l.lockLogged = true
		l.lockSince, l.lockPauses = now, 0
		l.logf("a lock key is held: no lighting is sent until it is released, as the keyboard stops answering when it gets both")
	} else if now.Sub(l.lockSince) >= time.Minute {
		l.logf("lighting paused %d more times for a held lock key since %s", l.lockPauses, l.lockSince.Format("15:04:05"))
		l.lockSince, l.lockPauses = now, 0
	}
	return true
}

func (l *loop) lightingPaused() bool {
	return l.locked() || !l.lightUntil.IsZero() && l.now().Before(l.lightUntil)
}

func (l *loop) lightTime(at time.Time) time.Time {
	if !l.pausedAt.IsZero() && at.After(l.pausedAt) {
		at = l.pausedAt
	}
	return at.Add(-l.lag)
}

func anyLit(profiles []layout.Profile) bool {
	for _, p := range profiles {
		if p.Light != nil {
			return true
		}
	}
	return false
}

func flipsState(st *light.Stack, b layout.Button) string {
	if b.State == "" || st == nil {
		return ""
	}
	for _, d := range st.States() {
		if d.Name != b.State || d.Toggle == nil {
			continue
		}
		for _, s := range b.Action {
			if c, ok := s.(action.Chord); ok && sameChord(c, *d.Toggle) {
				return ""
			}
		}
	}
	return b.State
}

func sameChord(a, b action.Chord) bool {
	if len(a.Keys) == 0 || len(b.Keys) == 0 || a.Keys[len(a.Keys)-1] != b.Keys[len(b.Keys)-1] {
		return false
	}
	set := func(ks []action.Key) map[action.Key]bool {
		m := map[action.Key]bool{}
		for _, k := range ks {
			m[k] = true
		}
		return m
	}
	x, y := set(a.Keys[:len(a.Keys)-1]), set(b.Keys[:len(b.Keys)-1])
	if len(x) != len(y) {
		return false
	}
	for k := range x {
		if !y[k] {
			return false
		}
	}
	return true
}

func (l *loop) keysStopped() {
	l.keys = nil
	l.logf("key input stopped; ripple and key toggles are off until run restarts")
}

func (l *loop) drainKeys() {
	for l.keys != nil {
		select {
		case ev, ok := <-l.keys:
			if !ok {
				l.keysStopped()
				return
			}
			l.eng.Key(ev.Key, ev.Down, l.lightTime(ev.At))
		default:
			return
		}
	}
}

func (l *loop) idle(ctx context.Context, d time.Duration) {
	if l.keys == nil {
		sleep(ctx, d)
		return
	}
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			return
		case <-ctx.Done():
			return
		case ev, ok := <-l.keys:
			if !ok {
				l.keysStopped()
				continue
			}
			l.eng.Key(ev.Key, ev.Down, l.lightTime(ev.At))
		}
	}
}

func (l *loop) noteStarts(running map[string]bool) {
	for _, g := range l.cfg.Games {
		n := g.Program
		if l.eng != nil && g.KB7 != nil && running[n] && !l.wasRunning[n] {
			l.eng.Start(*g.KB7)
		}
		if !running[n] && l.wasRunning[n] {
			l.wasRunning[n] = false
			if n != "" {
				l.ended, l.endedAt = n, l.now()
				l.trace.Mark(fmt.Sprintf("program %s ended", n))
			}
		}
	}
	for _, g := range l.cfg.Games {
		l.wasRunning[g.Program] = running[g.Program]
	}
}

func (l *loop) resting() bool {
	return l.eng != nil && l.kb != nil && l.streamed && !l.eng.Lit(l.active)
}

func (l *loop) frameDue() (time.Time, bool) {
	if l.eng == nil || l.kb == nil || !l.eng.Lit(l.active) && !l.resting() {
		return time.Time{}, false
	}
	if l.nextFrame.Before(l.mix.settled) {
		return l.mix.settled, true
	}
	return l.nextFrame, true
}

func (l *loop) lightsFirst() bool {
	_, due := l.frameDue()
	return due && (l.mix.owed || l.resting())
}

func (l *loop) frame(ctx context.Context) {
	if l.resting() && l.read(ctx, restRead) {
		return
	}
	every := time.Second / time.Duration(l.eng.FPS())
	if l.lightingPaused() {
		now := l.now()
		if l.pausedAt.IsZero() {
			l.pausedAt = now
		}
		l.nextFrame = now.Add(every)
		return
	}
	if !l.pausedAt.IsZero() {
		l.lag += l.now().Sub(l.pausedAt)
		l.pausedAt = time.Time{}
	}
	l.mix.owed = false
	if l.resting() {
		if !l.lightsReady(ctx, every) {
			return
		}
		if err := l.sendRest(); err != nil {
			l.logf("lighting the keyboard: %v; opening it again", err)
			l.drop(ctx)
		}
		return
	}
	if !l.lightsReady(ctx, every) {
		return
	}
	next := l.nextFrame.Add(every)
	if l.signals != nil {
		l.eng.SetSignals(l.signals())
	}
	if p := l.eng.Payload(l.lightTime(l.now())); p != nil {
		silent, err := l.stream(p)
		if err != nil {
			l.logf("lighting the keyboard: %v; opening it again", err)
			l.drop(ctx)
			return
		}
		l.streamed, l.shown = true, l.active
		if silent && l.silentForLong() {
			next = l.now().Add(quiet)
		}
	}
	if now := l.now(); !next.After(now) {
		next = now.Add(every)
	}
	l.nextFrame = next
}

func (l *loop) lightsReady(ctx context.Context, every time.Duration) bool {
	if l.silentSets > 0 && l.read(ctx, restRead) {
		return false
	}
	if k, ok := l.kb.(lateAnswers); ok && !k.LightsReady() {
		l.nextFrame = l.now().Add(every)
		return false
	}
	return true
}

func (l *loop) silentForLong() bool {
	k, ok := l.kb.(lateAnswers)
	return !ok || k.LightsSilentFor() >= longSilence
}

func (l *loop) stream(p *proto.LightPayload) (silent bool, err error) {
	err = l.kb.StreamLights(p)
	if err == nil {
		if l.silentSets >= silentDump {
			l.logf("lighting the keyboard: the keyboard answers again, after %d sets without an answer", l.silentSets)
		}
		l.silentSets = 0
	}
	if err == nil || errors.Is(err, keyboard.ErrStreamStalled) || !errors.Is(err, device.ErrTimeout) {
		return false, err
	}
	now := l.now()
	if errors.Is(err, keyboard.ErrStreamSilent) {
		if l.silentSets++; l.silentSets == silentDump {
			l.logf("lighting the keyboard: the keyboard stopped answering: %d sets in a row got no answer", silentDump)
			l.trace.Dump("the keyboard stopped answering the lighting stream")
		}
	} else {
		l.silentSets = 0
	}
	l.trace.Missed()
	l.ackMissed++
	if !l.ackLogged {
		l.ackLogged = true
		l.ackSince, l.ackMissed = now, 0
		l.logf("lighting the keyboard: %v", err)
		l.trace.Recent("a lighting set was not acknowledged in full")
	} else if now.Sub(l.ackSince) >= time.Minute {
		l.logf("lighting the keyboard: %d more sets were not acknowledged in full since %s", l.ackMissed, l.ackSince.Format("15:04:05"))
		l.ackSince, l.ackMissed = now, 0
	}
	return errors.Is(err, keyboard.ErrStreamSilent), nil
}

func (l *loop) rest() error {
	if l.eng == nil || l.kb == nil || !l.streamed {
		return nil
	}
	deadline := l.now().Add(restLimit)
	for {
		if err := l.settle(); err != nil {
			return err
		}
		if _, ok := l.stored[l.active]; !ok {
			if err := l.readLights(); err != nil {
				return fmt.Errorf("reading the stored lighting of profile %d: %w", l.active, err)
			}
		}
		if !l.lightingPaused() {
			l.waitForAnswers(deadline)
			return l.sendRest()
		}
		if !l.waitForRelease(deadline) {
			return nil
		}
	}
}

func (l *loop) waitForRelease(deadline time.Time) bool {
	for l.now().Before(deadline) {
		time.Sleep(min(10*time.Millisecond, deadline.Sub(l.now())))
		if !l.lightingPaused() {
			return true
		}
	}
	return false
}

func (l *loop) waitForAnswers(deadline time.Time) {
	k, ok := l.kb.(lateAnswers)
	for ok && !k.LightsReady() && l.now().Before(deadline) {
		time.Sleep(min(10*time.Millisecond, deadline.Sub(l.now())))
	}
}

func (l *loop) settle() error {
	var until time.Time
	for {
		wait := min(l.mix.settled.Sub(l.now()), readTimeout)
		if wait <= 0 {
			if until.IsZero() {
				until = l.now().Add(confirmRead)
			}
			if !l.now().Before(until) {
				return nil
			}
			wait = restRead
		}
		ev, err := l.kb.NextEvent(wait)
		if err != nil && !errors.Is(err, device.ErrTimeout) {
			return fmt.Errorf("waiting before the last lighting set: %w", err)
		}
		if !until.IsZero() && err != nil && !errors.Is(err, keyboard.ErrSkipped) {
			return nil
		}
		switch ev := ev.(type) {
		case proto.ProfileChanged:
			l.active = ev.Profile
			if pct, ok := l.levels[l.active]; ok {
				l.eng.SetBrightness(pct)
			}
		case proto.Brightness:
			l.setBrightness(ev.Percent)
		}
	}
}

func (l *loop) setBrightness(pct int) {
	l.eng.SetBrightness(pct)
	l.levels[l.active] = pct
}

func (l *loop) sendRest() error {
	l.streamed = false
	p := l.restFrame()
	if p == nil {
		return nil
	}
	_, err := l.stream(p)
	return err
}

func (l *loop) restFrame() *proto.LightPayload {
	if p := l.stored[l.active]; p != nil {
		return l.eng.Scaled(p)
	}
	return l.eng.Rest(l.shown)
}

func (l *loop) readLights() error {
	stored, level, err := l.kb.ReadLights(l.active)
	switch {
	case errors.Is(err, device.ErrDisconnected) || errors.Is(err, device.ErrClosed):
		return err
	case err != nil:
		colors := "using the last lit profile's colors"
		if l.stored[l.active] != nil {
			colors = "the stored lighting read before"
		}
		l.logOnce(&l.brightMsg, fmt.Sprintf("reading the stored lighting of profile %d: %v; keeping the last brightness and %s",
			l.active, err, colors))
		return nil
	}
	l.brightMsg = ""
	l.setBrightness(level)
	l.stored[l.active] = stored
	return nil
}

func (l *loop) activate(ctx context.Context) bool {
	l.mixRedraw()
	if l.eng == nil {
		return true
	}
	l.eng.SetActive(l.active)
	if err := l.readLights(); err != nil {
		l.logf("reading the stored lighting of profile %d: %v; opening the keyboard again", l.active, err)
		l.drop(ctx)
		return false
	}
	if l.resting() {
		l.nextFrame = l.now()
	}
	return true
}

func (l *loop) sent(s spot, steps []action.Step) {
	if l.eng == nil {
		return
	}
	for _, st := range steps {
		if c, ok := st.(action.Chord); ok {
			l.eng.Sent(c)
		}
	}
	if name := l.flips[s]; name != "" {
		l.eng.Flip(s.profile, name)
	}
}
