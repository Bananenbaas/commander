// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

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
	var out []lightingUse
	add := func(id string, has func(file string) (bool, error)) {
		uses := usesOwn
		if !isDefault {
			var err error
			if uses, err = lightingOf(cfg, disk, g, has); err != nil {
				s.logf("control: gameProfile: %v", err)
				return
			}
		}
		out = append(out, lightingUse{ID: id, Uses: uses})
	}
	if in, inst := s.everestInstance(); inst != nil {
		add(string(in.ID), func(file string) (bool, error) {
			light, err := layout.LoadEverest(s.d.Dir, file)
			return light != nil, err
		})
	}
	for _, u := range s.litUnits() {
		add(string(u.info.ID), func(file string) (bool, error) {
			f, err := layout.LoadUnitFile(s.d.Dir, folder.Device(u.info.ID), file)
			return f != nil, err
		})
	}
	return out
}

func lightingOf(cfg, disk *layout.Config, g *layout.Game, has func(file string) (bool, error)) (string, error) {
	if g != nil {
		if own, err := has(profileFileOf(g, disk)); own || err != nil {
			return usesOwn, err
		}
	}
	def, err := has(profileFileOf(cfg.Desktop, disk))
	if !def {
		return usesDesktopNone, err
	}
	return usesDesktop, err
}
