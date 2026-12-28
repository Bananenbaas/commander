// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Bananenbaas/commander/screen/internal/plugin"
)

type pluginUpdater interface {
	PluginUpdates() plugin.Updates
	CheckPluginUpdates(context.Context) error
	UpdatePlugin(context.Context, string, string) error
	RestorePlugin(context.Context, string) error
	PluginIcons(string, bool) error
}

func (s *Service) pluginUpdates() *plugin.Updates {
	if u, ok := s.d.Plugins.(pluginUpdater); ok {
		updates := u.PluginUpdates()
		return &updates
	}
	return nil
}

func (s *Service) pluginUpdate(ctx context.Context, call string, args json.RawMessage) (any, error) {
	u, ok := s.d.Plugins.(pluginUpdater)
	if !ok {
		return nil, errors.New("Plugin updates aren't available.")
	}
	var err error
	switch call {
	case "pluginUpdates":
		return u.PluginUpdates(), nil
	case "checkPluginUpdates":
		err = u.CheckPluginUpdates(ctx)
	default:
		var a struct {
			ID, Version string
			Use         *bool
		}
		if json.Unmarshal(args, &a) != nil || a.ID == "" || call == "pluginIcons" && a.Use == nil {
			return nil, errors.New("Could not update. The request is incomplete.")
		}
		switch call {
		case "updatePlugin":
			err = u.UpdatePlugin(ctx, a.ID, a.Version)
		case "restorePlugin":
			err = u.RestorePlugin(ctx, a.ID)
		case "pluginIcons":
			err = u.PluginIcons(a.ID, *a.Use)
		}
	}
	if err != nil {
		return nil, err
	}
	s.queueState()
	return u.PluginUpdates(), nil
}
