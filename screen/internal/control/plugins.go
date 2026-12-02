// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

// Plugins is what the window's calls use of Commander's plugins:
// plugin.Manager.
type Plugins interface {
	// List is every plugin found, by id.
	List() []plugin.Info
	// Refresh looks for plugins again.
	Refresh()
	// SetOn switches a plugin on or off; switching on the first time needs
	// answered (plugin.ErrNotAsked otherwise).
	SetOn(id string, on, answered bool) error
	// Fill is a button as it is drawn now.
	Fill(b layout.Button) layout.Button
}

// pluginList is the plugins for the window; an empty list without plugins.
func (s *Service) pluginList() []plugin.Info {
	if s.d.Plugins == nil {
		return []plugin.Info{}
	}
	return s.d.Plugins.List()
}

// PluginsChanged queues a "state" event when what the window shows of the
// plugins changed: a status, a log line, or what one offers. A value that
// changed alone queues nothing; buttons are drawn by Commander, not here.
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

// pluginsCall answers "plugins": every plugin found, looked for again.
func (s *Service) pluginsCall() (any, error) {
	if s.d.Plugins != nil {
		s.d.Plugins.Refresh()
	}
	return map[string]any{"plugins": s.pluginList()}, nil
}

// setPlugin answers "setPlugin": a plugin switched on or off. answered says
// the player answered the question just now.
func (s *Service) setPlugin(args json.RawMessage) (any, error) {
	if s.d.Plugins == nil {
		return nil, errors.New("setPlugin: Commander has no plugins")
	}
	var a struct {
		ID       string `json:"id"`
		On       bool   `json:"on"`
		Answered bool   `json:"answered"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("setPlugin: bad arguments: %w", err)
	}
	if err := s.d.Plugins.SetOn(a.ID, a.On, a.Answered); err != nil {
		return nil, fmt.Errorf("setPlugin: %w", err)
	}
	return map[string]any{"plugins": s.pluginList()}, nil
}
