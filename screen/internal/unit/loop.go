// SPDX-License-Identifier: GPL-2.0-or-later

package unit

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/panics"
)

const (
	lookEvery  = time.Second
	againAfter = 5 * time.Second
	callWait   = 10 * time.Second
)

type loop struct {
	i   *Instance
	d   *Device
	h   module.Host
	ctx context.Context

	linkNo    int
	isUsed    bool
	useAt     time.Time
	useFailed bool
	whileUsed context.Context

	isStale bool
	cfg     *layout.Config
	files   map[string]*layout.UnitFile

	order    []string
	isChosen bool
	isUnread bool
	lookAt   time.Time

	game, file, source string
	want               []layout.UnitLight

	have    []layout.UnitLight
	tried   []layout.UnitLight
	counted int
	sentAt  time.Time
	tryAt   time.Time
	failure string

	told View
}

func (l *loop) run() {
	defer close(l.i.done)
	defer l.d.leave()
	switched, unwatch := l.h.Switch.Watch()
	defer unwatch()
	var r request
	for l.ctx.Err() == nil {
		l.step()
		if l.d.startKeeping(false) {
			panics.Go(l.d.keep)
		}
		l.tell()
		if r.reply != nil {
			r.reply <- l.isSent(r.file)
		}
		r = l.wait(switched)
	}
}

func (l *loop) logf(format string, args ...any) {
	l.h.Logf(l.d.info.Name+": "+format, args...)
}

func (l *loop) step() {
	n := l.relink()
	if l.d.apart() {
		l.tryAt, l.sentAt = time.Time{}, time.Time{}
	}
	if !n.hasProfile() {
		l.lookAt = time.Time{}
		l.game, l.file, l.source, l.want = "", "", "", nil
		return
	}
	l.load()
	l.look()
	l.choose(n.unit)
	if n.status.Ready() || n.status.TakesOther && !reflect.DeepEqual(l.tried, l.want) {
		l.apply(n)
	}
}

func (l *loop) relink() now {
	for l.ctx.Err() == nil {
		n := l.d.now()
		if n.linkNo != l.linkNo {
			l.have, l.useAt, l.useFailed, l.failure = nil, time.Time{}, false, ""
			l.tell()
			if l.release() {
				l.linkNo = n.linkNo
			}
			continue
		}
		if n.link == nil || l.isUsed || time.Now().Before(l.useAt) {
			return n
		}
		l.use(n)
	}
	return now{}
}

func (l *loop) release() bool {
	for asked := false; l.i.used != nil; asked = true {
		if l.i.used.Release(module.StopWait) {
			l.i.used = nil
			break
		}
		if !asked {
			l.logf("the device is still in use; it's used again once that has ended")
		}
		select {
		case <-l.ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
	l.isUsed = false
	return true
}

func (l *loop) use(n now) {
	whileUsed, drop := context.WithCancel(l.ctx)
	use, ok := l.d.hear(n.linkNo, drop)
	if !ok {
		drop()
		return
	}
	l.i.used = n.link
	ctx, cancel := context.WithTimeout(whileUsed, callWait)
	defer cancel()
	err := n.link.Use(ctx, func(st Status) { l.d.see(use, st) })
	if err == nil {
		l.isUsed, l.useFailed, l.whileUsed, l.have, l.tried = true, false, whileUsed, nil, nil
		return
	}
	if whileUsed.Err() == nil && !l.useFailed {
		l.logf("could not be used: %v", err)
		l.useFailed = true
	}
	l.d.deafen(use)
	drop()
	l.useAt = time.Now().Add(againAfter)
}

func (l *loop) load() {
	if !l.isStale {
		return
	}
	l.isStale, l.lookAt = false, time.Time{}
	l.files = map[string]*layout.UnitFile{}
	var err error
	if l.cfg, err = layout.Load(l.h.Dir); err != nil {
		l.logf("loading the game profiles: %v", err)
		l.cfg = nil
		return
	}
	read := func(g *layout.Game) {
		name := layout.PadFileOf(g)
		f, err := layout.LoadUnitFile(l.h.Dir, folder.Device(l.d.info.ID), name)
		if err != nil {
			l.logf("%v", err)
		}
		if f != nil || err != nil {
			l.files[name] = f
		}
	}
	read(l.cfg.Desktop)
	for i := range l.cfg.Games {
		read(&l.cfg.Games[i])
	}
}

func (l *loop) look() {
	if time.Now().Before(l.lookAt) {
		return
	}
	l.lookAt = time.Now().Add(lookEvery)
	if l.cfg == nil {
		return
	}
	var programs []string
	for _, g := range l.cfg.Games {
		if g.Program != "" {
			programs = append(programs, g.Program)
		}
	}
	running := map[string]bool{}
	if len(programs) > 0 {
		var err error
		if running, err = l.h.Running(programs); err != nil {
			if !l.isUnread {
				l.logf("checking the running programs: %v", err)
			}
			l.isUnread = true
			return
		}
	}
	l.isUnread, l.isChosen = false, true
	l.order = l.h.Switch.Order(l.order, running, l.cfg.Games)
	l.h.Switch.Seen(programs, running)
}

func (l *loop) choose(u layout.Unit) {
	before := l.file
	l.game, l.file, l.source, l.want = "", "", "", nil
	if l.cfg == nil || !l.isChosen {
		return
	}
	g := l.h.Switch.Current(l.cfg.Games, l.cfg.Desktop, l.order)
	if g != nil {
		l.game = g.Name
	} else {
		g = l.cfg.Desktop
	}
	l.file = layout.PadFileOf(g)
	l.source = l.file
	if _, own := l.files[l.source]; !own {
		l.source = layout.PadFileOf(l.cfg.Desktop)
	}
	if l.file != before {
		l.tryAt = time.Time{}
	}
	if part, ok := u.Lighting(); ok && l.files[l.source] != nil {
		l.want = part.Sent(part.Looks(*l.files[l.source]))
	}
}

func (l *loop) isLost(n now) bool {
	return n.statuses != l.counted && n.status.Rev == 0
}

func (l *loop) apply(n now) {
	isSame, start := reflect.DeepEqual(l.have, l.want), time.Now()
	if l.want == nil || isSame && !l.isLost(n) || start.Before(l.tryAt) || isSame && start.Before(l.sentAt.Add(againAfter)) {
		return
	}
	l.tell()
	ctx, cancel := context.WithTimeout(l.whileUsed, callWait)
	defer cancel()
	l.tried = l.want
	err := n.link.Apply(ctx, l.d.nextRev(), copied(l.want))
	if err == nil {
		l.have, l.counted, l.sentAt, l.failure = l.want, n.statuses, time.Now(), ""
		return
	}
	if text := err.Error(); l.whileUsed.Err() == nil && text != l.failure {
		l.logf("the lighting was not sent: %v", err)
		l.failure = text
	}
	l.have, l.tryAt = nil, time.Now().Add(againAfter)
}

func copied(looks []layout.UnitLight) []layout.UnitLight {
	out := slices.Clone(looks)
	for i := range out {
		out[i].Colors = slices.Clone(out[i].Colors)
	}
	return out
}

func (l *loop) isSent(file string) bool {
	n := l.d.now()
	return (file == l.file || file == l.source) && n.linkNo == l.linkNo && n.status.Ready() &&
		l.want != nil && reflect.DeepEqual(l.have, l.want) && !l.isLost(n)
}

func (l *loop) tell() {
	l.d.mu.Lock()
	l.i.game, l.i.file = l.game, l.file
	l.d.mu.Unlock()
	if v := l.i.View(); !reflect.DeepEqual(v, l.told) {
		if v.Status.Held && !l.told.Status.Held {
			l.logf("in use by %s", cmp.Or(v.Holder().Program, "a program without a known name"))
		}
		l.told = v
		l.h.Report(v.Status)
	}
}

func (l *loop) next() time.Time {
	n := l.d.now()
	at := l.lookAt
	switch {
	case n.link == nil:
		return time.Time{}
	case !l.isUsed:
		at = l.useAt
	case !n.hasProfile():
		return time.Time{}
	}
	if l.tryAt.After(time.Now()) && l.tryAt.Before(at) {
		at = l.tryAt
	}
	return at
}

func (l *loop) wait(switched <-chan struct{}) request {
	var timer <-chan time.Time
	if at := l.next(); !at.IsZero() {
		t := time.NewTimer(time.Until(at))
		defer t.Stop()
		timer = t.C
	}
	var r request
	select {
	case <-l.ctx.Done():
	case r = <-l.i.requests:
		l.isStale, l.tryAt = true, time.Time{}
	case <-l.d.wake:
	case <-switched:
	case <-timer:
	}
	if l.i.reload.Swap(false) {
		l.isStale, l.tryAt = true, time.Time{}
	}
	return r
}
