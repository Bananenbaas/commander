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

func (l *loop) place(r *Resume) (byte, reason) {
	if g, ok := l.picked(); ok {
		return placeOf(l.cfg, g), byHand
	}
	p, g := l.cfg.Choose(l.order)
	switch {
	case g != nil:
		return p, byProgram
	case r != nil && !r.lost(l.cfg):
		return r.Profile, kept
	}
	return p, byDefault
}

func placeOf(cfg *layout.Config, g *layout.Game) byte {
	if g == nil || g.KB7 == nil {
		return cfg.DesktopProfile()
	}
	return *g.KB7
}

func (r *Resume) lost(cfg *layout.Config) bool {
	if r.Game == (gameswitch.Pick{}) {
		return false
	}
	g, ok := gameswitch.Find(r.Game, cfg.Games, cfg.Desktop)
	return !ok || placeOf(cfg, g) != r.Profile
}

func (l *loop) sayPlace(r *Resume, p byte, why reason) {
	switch {
	case why == kept:
		l.logf("keeping %s", l.prof(p))
	case r != nil && p != r.Profile && r.lost(l.cfg):
		l.logf("%s no longer has its game profile: switching to %s", l.prof(r.Profile), l.prof(p))
	}
}
