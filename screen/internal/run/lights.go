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

// quiet is how long after notifications are enabled no lighting frame is
// sent: the keyboard does not answer on the stream's interface for about 2 s.
const quiet = 2500 * time.Millisecond

// lockWait is how long after a lock key was last seen held nothing is sent.
// While Scroll Lock, Num Lock or Caps Lock is held, Windows repeats the lock
// LED report to every keyboard about 31 times a second, starting half a
// second after the press. A KB7 that gets those while lighting is streamed
// stops answering: first the stream for about a second at a time, then every
// command until it is unplugged. Swarm II's stream does the same to it
// (capture 52). Without a stream the reports do no harm. That a command sent
// meanwhile harms is not known; the mixer page and the switch for a game wait
// all the same.
const lockWait = 250 * time.Millisecond

// silentDump is the number of lighting sets in a row without any answer after
// which the keyboard counts as having stopped answering the stream: the log
// says so and the trace is written. One such set alone happens in passing.
const silentDump = 2

// locked reports whether nothing is to be sent because a lock key is held, or
// was until less than lockWait ago. The first pause since the keyboard was
// opened is logged, later ones as a count at most once a minute; which key it
// is, is not looked at.
func (l *loop) locked() bool {
	if l.lockHeld == nil {
		return false
	}
	now := l.now()
	if !l.lockHeld() {
		if l.lockOn {
			// In the trace, and in the detailed log, every time: what the
			// lock keys did shortly before the keyboard stopped answering
			// is what one wants to read then.
			held := now.Sub(l.lockFrom).Milliseconds()
			l.trace.Mark(fmt.Sprintf("lock key released after %dms", held))
			appdata.Detailf("a lock key was held for %dms: no lighting was sent meanwhile", held)
		}
		l.lockOn = false
		return now.Before(l.lockUntil)
	}
	l.lockUntil = now.Add(lockWait)
	if l.lockOn {
		return true
	}
	l.lockOn, l.lockFrom = true, now
	l.trace.Mark("lock key held: lighting paused")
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

// lightTime is the time the effects run on at the moment at: the clock
// without the time lighting was paused for a lock key, so that an effect goes
// on where it stood instead of jumping ahead.
func (l *loop) lightTime(at time.Time) time.Time {
	if !l.pausedAt.IsZero() && at.After(l.pausedAt) {
		at = l.pausedAt
	}
	return at.Add(-l.lag)
}

// anyLit reports whether a profile has [light].
func anyLit(profiles []layout.Profile) bool {
	for _, p := range profiles {
		if p.Light != nil {
			return true
		}
	}
	return false
}

// flipsState returns the state a touch of b flips itself: its State, unless
// one of its chords is that state's toggle, which flips it when sent.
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

// sameChord reports whether a and b match the same key press: the same last
// key with the same other keys held.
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

// keysStopped notes that the key channel closed. It is called once, as the
// channel is no longer read afterward.
func (l *loop) keysStopped() {
	l.keys = nil
	l.logf("key input stopped; ripple and key toggles are off until run restarts")
}

// drainKeys passes the key events waiting on the channel to the engine,
// without waiting for more.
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

// idle waits for d or until ctx is canceled, passing key events to the
// engine meanwhile.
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
		case ev, ok := <-l.keys: // never ready once l.keys is nil
			if !ok {
				l.keysStopped()
				continue
			}
			l.eng.Key(ev.Key, ev.Down, l.lightTime(ev.At))
		}
	}
}

// noteStarts sets the states of the kb7 profile of every game whose program
// was not running at the last poll and is now (or is at the first poll) to
// their start values, and marks in the trace the program of a game that was
// running at the last poll and is not now: its end can cause a switch, also
// for a game that is not on the KB7, which has the default profile there.
func (l *loop) noteStarts(running map[string]bool) {
	for _, g := range l.cfg.Games {
		n := g.Program
		if l.eng != nil && g.KB7 != nil && running[n] && !l.wasRunning[n] {
			l.eng.Start(*g.KB7)
		}
		if !running[n] && l.wasRunning[n] {
			l.wasRunning[n] = false // marked once, also when two games share it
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

// frameDue returns when the next frame is due; false when none is to be
// sent because there is no lighting, no keyboard or the active profile is
// not lit.
func (l *loop) frameDue() (time.Time, bool) {
	if l.eng == nil || l.kb == nil || !l.eng.Lit(l.active) {
		return time.Time{}, false
	}
	return l.nextFrame, true
}

// frame sends the active profile's lighting and schedules the next frame. A
// tick that is missed is skipped, not caught up on. While a lock key is held
// nothing is sent (see lockWait); the keyboard keeps the last frame, and the
// effects stand still meanwhile (see lightTime). After a
// set of which no frame was answered the next frame waits as long as after
// enabling notifications, so that a keyboard that stopped answering does not
// hold up the loop every tick; a set that was answered in part is followed by
// the next one in time, as Swarm II was seen doing. Any other keyboard error,
// a stalled write included, closes the keyboard; the next poll opens it
// again.
func (l *loop) frame(ctx context.Context) {
	every := time.Second / time.Duration(l.eng.FPS())
	if l.locked() {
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
		if silent {
			next = l.now().Add(quiet)
		}
	}
	if now := l.now(); !next.After(now) {
		next = now.Add(every)
	}
	l.nextFrame = next
}

// stream sends p. A missing acknowledgement is ignored, and reported as
// silent when no frame of the set was answered; any other error,
// keyboard.ErrStreamStalled included, is returned. The first missing
// acknowledgement since the keyboard was opened is logged as it is, later
// ones as a count at most once a minute.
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
		// The second set in a row without any answer: the keyboard stopped
		// answering the stream. That is said at once, with the trace of the
		// minutes before it, and not only in the count a minute later.
		if l.silentSets++; l.silentSets == silentDump {
			l.logf("lighting the keyboard: the keyboard stopped answering: %d sets in a row got no answer", silentDump)
			l.trace.Dump("the keyboard stopped answering the lighting stream")
		}
	} else {
		l.silentSets = 0
	}
	l.ackMissed++
	if !l.ackLogged {
		l.ackLogged = true
		l.ackSince, l.ackMissed = now, 0
		l.logf("lighting the keyboard: %v", err)
	} else if now.Sub(l.ackSince) >= time.Minute {
		l.logf("lighting the keyboard: %d more sets were not acknowledged in full since %s", l.ackMissed, l.ackSince.Format("15:04:05"))
		l.ackSince, l.ackMissed = now, 0
	}
	return errors.Is(err, keyboard.ErrStreamSilent), nil
}

// rest sends the frame the keyboard is to keep once the stream stops, if a
// frame was streamed since the keyboard was opened or since the last such
// frame: the active profile's stored lighting, read first when it was not
// read since the keyboard was opened (see restFrame). It is needed because
// the keyboard keeps the last frame streamed, also after a profile switch
// has loaded the new profile's stored lighting.
func (l *loop) rest() error {
	if l.eng == nil || l.kb == nil || !l.streamed {
		return nil
	}
	if _, ok := l.stored[l.active]; !ok {
		if err := l.readLights(); err != nil { // the keyboard is gone
			return fmt.Errorf("reading the stored lighting of profile %d: %w", l.active, err)
		}
	}
	return l.sendRest()
}

// sendRest sends restFrame, if a frame was streamed since the keyboard was
// opened or since the last such frame.
func (l *loop) sendRest() error {
	if !l.streamed {
		return nil
	}
	l.streamed = false
	p := l.restFrame()
	if p == nil {
		return nil
	}
	_, err := l.stream(p)
	return err
}

// restFrame is the active profile's stored lighting (report 0x11, kept
// unscaled) scaled by the brightness. When it has not been read since the
// keyboard was opened, it is the rest frame of the profile last streamed
// (see light.Engine.Rest).
func (l *loop) restFrame() *proto.LightPayload {
	if p := l.stored[l.active]; p != nil {
		return l.eng.Scaled(p)
	}
	return l.eng.Rest(l.shown)
}

// readLights reads the active profile's report 0x11: its brightness becomes
// the engine's, and its stored lighting is kept for restFrame. A failed read
// leaves both as they were and is logged once; it is returned only when the
// keyboard is gone.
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
	l.eng.SetBrightness(level)
	l.stored[l.active] = stored
	return nil
}

// activate follows a change of the active profile: the engine renders it
// from the next frame on, its brightness and stored lighting are read (one
// selector read), and when it is not lit the stored lighting is sent (see
// rest). When the read fails, the last brightness stays and so does the
// stored lighting read earlier since the keyboard was opened; without one
// the rest frame of the profile last streamed is sent instead. When the
// keyboard is gone it is closed. It reports false when the keyboard failed
// and was closed. The mixer page is sent again from scratch (see resetMixer).
func (l *loop) activate(ctx context.Context) bool {
	l.resetMixer()
	if l.eng == nil {
		return true
	}
	l.eng.SetActive(l.active)
	if err := l.readLights(); err != nil {
		l.logf("reading the stored lighting of profile %d: %v; opening the keyboard again", l.active, err)
		l.drop(ctx)
		return false
	}
	if !l.eng.Lit(l.active) {
		if err := l.sendRest(); err != nil {
			l.logf("lighting the keyboard: %v; opening it again", err)
			l.drop(ctx)
			return false
		}
	}
	return true
}

// sent tells the engine about a touch of the button at s that sends steps:
// every chord sent flips the states it toggles, and the button's own state
// flips unless one of those chords toggles it.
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
