// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

type Plugins interface {
	List() []plugin.Info
	Refresh()
	SetOn(id string, on bool, yes string) (*plugin.Question, error)
	Fill(b layout.Button) layout.Button
}

func (s *Service) pluginList() []plugin.Info {
	if s.d.Plugins == nil {
		return []plugin.Info{}
	}
	return s.d.Plugins.List()
}

func (s *Service) PluginsChanged() {
	if s.d.Plugins == nil {
		return
	}
	mark, err := json.Marshal(s.d.Plugins.List())
	if err != nil {
		return
	}
	s.mu.Lock()
	if s.closed || string(mark) == s.pluginMark {
		s.mu.Unlock()
		return
	}
	s.pluginMark = string(mark)
	s.pending, s.hasPending = s.st, true
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) pluginsCall() (any, error) {
	if s.d.Plugins != nil {
		s.d.Plugins.Refresh()
	}
	return map[string]any{"plugins": s.pluginList()}, nil
}

func (s *Service) setPlugin(args json.RawMessage) (any, error) {
	if s.d.Plugins == nil {
		return nil, errors.New("setPlugin: Commander has no plugins")
	}
	var a struct {
		ID    string `json:"id"`
		On    bool   `json:"on"`
		Files string `json:"files"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("setPlugin: bad arguments: %w", err)
	}
	q, err := s.d.Plugins.SetOn(a.ID, a.On, a.Files)
	if err != nil {
		return nil, fmt.Errorf("setPlugin: %w", err)
	}
	return map[string]any{"plugins": s.pluginList(), "question": q}, nil
}
