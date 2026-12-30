// SPDX-License-Identifier: GPL-2.0-or-later

package control

import "github.com/Bananenbaas/commander/screen/internal/layout"

const (
	usesOwn         = "own"
	usesDesktop     = "desktop"
	usesDesktopNone = "desktop-none"
)

type lightingUse struct {
	ID   string `json:"id"`
	Uses string `json:"uses"`
}

func (s *Service) lightingUses(cfg, disk *layout.Config, g *layout.Game, isDefault bool) []lightingUse {
	in, inst := s.everestInstance()
	if inst == nil {
		return nil
	}
	uses := usesOwn
	if !isDefault {
		var err error
		if uses, err = s.lightingOf(cfg, disk, g); err != nil {
			s.logf("control: gameProfile: %v", err)
			return nil
		}
	}
	return []lightingUse{{ID: string(in.ID), Uses: uses}}
}

func (s *Service) lightingOf(cfg, disk *layout.Config, g *layout.Game) (string, error) {
	if g != nil {
		if own, err := layout.LoadEverest(s.d.Dir, everestFile(g, disk)); own != nil || err != nil {
			return usesOwn, err
		}
	}
	def, err := layout.LoadEverest(s.d.Dir, everestFile(cfg.Desktop, disk))
	if def == nil {
		return usesDesktopNone, err
	}
	return usesDesktop, err
}
