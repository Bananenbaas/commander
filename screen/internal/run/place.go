// SPDX-License-Identifier: GPL-2.0-or-later

package run

import (
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type reason int

const (
	byDefault reason = iota
	byProgram
	byHand
	kept
)

type Resume struct {
	Profile byte
	Active  bool
	Known   bool
	On      byte
	Chosen  bool
	Game    gameswitch.Pick
	Was     gameswitch.Pick
}

func ResumeOf(cfg *layout.Config, st Status) *Resume {
	r := &Resume{Profile: byte(st.Profile), Active: !st.Unconfirmed, Was: gameswitch.Active(cfg, st.Game)}
	r.Game = gameswitch.OnKB7(cfg, r.Profile)
	if g, _ := gameswitch.Find(r.Was, cfg.Games, cfg.Desktop); g != nil && placeOf(cfg, g) == r.Profile {
		r.Game = r.Was
	}
	return r
}

func (r *Resume) Choose(cfg *layout.Config, p byte) {
	r.Profile, r.Chosen, r.Game = p, true, gameswitch.OnKB7(cfg, p)
}

func (l *loop) leadChosen() {
	if r := l.resume; r != nil && r.Chosen {
		l.lead(r.Profile)
		if pick, ok := l.sw.Get(); ok {
			r.Was = pick
		}
	}
}

func (l *loop) place(r *Resume) (byte, reason) {
	p, why := l.asked()
	if r != nil && r.wanted(l.cfg) == p {
		if at, ok := r.now(l.cfg); ok {
			return at, kept
		}
	}
	return p, why
}

func (l *loop) asked() (byte, reason) {
	if g, ok := l.picked(); ok {
		return placeOf(l.cfg, g), byHand
	}
	p, g := l.cfg.Choose(l.order)
	if g != nil {
		return p, byProgram
	}
	return p, byDefault
}

func (r *Resume) wanted(cfg *layout.Config) byte {
	g, _ := gameswitch.Find(r.Was, cfg.Games, cfg.Desktop)
	return placeOf(cfg, g)
}

func placeOf(cfg *layout.Config, g *layout.Game) byte {
	if g == nil || g.KB7 == nil {
		return cfg.DesktopProfile()
	}
	return *g.KB7
}

func (r *Resume) now(cfg *layout.Config) (byte, bool) {
	if r.Game == (gameswitch.Pick{}) {
		return r.Profile, true
	}
	g, ok := gameswitch.Find(r.Game, cfg.Games, cfg.Desktop)
	at := placeOf(cfg, g)
	isOff := g != nil && g.KB7 == nil
	return at, ok && (at == r.Profile || !isOff)
}

func (r *Resume) lost(cfg *layout.Config) bool {
	_, ok := r.now(cfg)
	return !ok
}

func (l *loop) sayPlace(r *Resume, p byte, why reason) {
	switch {
	case why == kept && p != r.Profile:
		l.logf("the game profile of %s moved: switching to %s", l.prof(r.Profile), l.prof(p))
	case why == kept:
		l.logf("keeping %s", l.prof(p))
	case r != nil && p != r.Profile && r.lost(l.cfg):
		l.logf("%s no longer has its game profile: switching to %s", l.prof(r.Profile), l.prof(p))
	}
}
