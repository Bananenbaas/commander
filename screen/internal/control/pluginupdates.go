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
	InstallPlugin(context.Context, string, string) error
	RemovePlugin(context.Context, string) error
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

func (s *Service) ownContext() context.Context {
	if s.d.Stopping != nil {
		return s.d.Stopping
	}
	return context.Background()
}

func (s *Service) pluginUpdate(call string, args json.RawMessage) (any, error) {
	u, ok := s.d.Plugins.(pluginUpdater)
	if !ok {
		return nil, errors.New("Plugin updates aren't available.")
	}
	ctx := s.ownContext()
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
			if call == "installPlugin" {
				return nil, errors.New("Could not install. The request is incomplete.")
			}
			if call == "removePlugin" {
				return nil, errors.New("Could not remove. The request is incomplete.")
			}
			return nil, errors.New("Could not update. The request is incomplete.")
		}
		switch call {
		case "installPlugin":
			err = u.InstallPlugin(ctx, a.ID, a.Version)
		case "removePlugin":
			err = u.RemovePlugin(ctx, a.ID)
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
	out := u.PluginUpdates()
	if call == "installPlugin" || call == "removePlugin" {
		return struct {
			plugin.Updates
			Installed []plugin.Info `json:"installed"`
		}{out, s.d.Plugins.List()}, nil
	}
	return out, nil
}
