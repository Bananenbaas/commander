// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/Bananenbaas/commander/screen/internal/listorder"
)

type profileOrder struct {
	mu    sync.Mutex
	saved []string
}

func (s *Service) readProfileOrder() {
	if s.d.ProfileOrder == nil {
		return
	}
	saved, err := s.d.ProfileOrder()
	if err != nil {
		s.logf("the order of the game profiles is not the one chosen: %v", err)
	}
	s.profiles.saved = saved
}

func (s *Service) devicesInOrder(list []deviceInfo) []deviceInfo {
	return listorder.Sorted(list, func(d deviceInfo) string { return d.ID }, s.d.Modules.Order())
}

func (s *Service) gamesInOrder(list []gameInfo) []gameInfo {
	s.profiles.mu.Lock()
	defer s.profiles.mu.Unlock()
	return listorder.Sorted(list, func(g gameInfo) string { return g.ID }, s.profiles.saved)
}

func (s *Service) orderProfiles(ids []string) error {
	if s.d.SetProfileOrder == nil {
		return errors.New("the order of the game profiles is not available")
	}
	s.profiles.mu.Lock()
	defer s.profiles.mu.Unlock()
	order := listorder.Placed(s.profiles.saved, ids, ids)
	if err := s.d.SetProfileOrder(slices.Clone(order)); err != nil {
		return err
	}
	s.profiles.saved = order
	return nil
}

func (s *Service) orderDevices(ids []string) error {
	if s.d.Modules == nil {
		return errors.New("the order of the devices is not available")
	}
	return s.d.Modules.Reorder(ids)
}

func (s *Service) saveOrder(args json.RawMessage) (any, error) {
	var a struct {
		List string   `json:"list"`
		IDs  []string `json:"ids"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveOrder: bad arguments: %w", err)
	}
	save, ok := map[string]func([]string) error{"devices": s.orderDevices, "profiles": s.orderProfiles}[a.List]
	if !ok {
		return nil, fmt.Errorf("saveOrder: unknown list %q", a.List)
	}
	if err := save(a.IDs); err != nil {
		s.logf("control: saveOrder %s: %v", a.List, err)
		return nil, errors.New("saveOrder: " + settingsReason(err))
	}
	s.queueState()
	return map[string]any{"ok": true}, nil
}
