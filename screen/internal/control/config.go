// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

func (s *Service) load() (*layout.Config, error) {
	cfg, _, err := s.configs()
	return cfg, err
}

func (s *Service) configs() (*layout.Config, *layout.Config, error) {
	disk, err := s.d.Load(s.d.Dir)
	if err != nil || !disk.Legacy || !s.kb7Open() {
		return disk, disk, err
	}
	cfg, err := store.Load(s.d.Dir)
	return cfg, disk, err
}
