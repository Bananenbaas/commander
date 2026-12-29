// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/bridge"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

type Plugins interface {
	List() []plugin.Info
	Refresh()
	SetOn(id string, on bool, yes string) (*plugin.Question, error)
	Seen(id, files string) error
	Fill(b layout.Button) layout.Button
	Cuts(b layout.Button) bool
	Values(id string) map[string]plugin.Live
	Icon(id, icon, kind string) (plugin.Icon, error)
}

func (s *Service) pluginList() []plugin.Info {
	if s.d.Plugins == nil {
		return []plugin.Info{}
	}
	list := s.d.Plugins.List()
	cut := strings.Join(fitPlugins(list, maxPluginLists), ", ")
	s.mu.Lock()
	known := cut == s.pluginsCut
	s.pluginsCut = cut
	s.mu.Unlock()
	if cut != "" && !known {
		s.logf("plugins: the window doesn't show what %s offers, as the lists of all plugins together are larger than %d KiB", cut, maxPluginLists>>10)
	}
	return list
}

const (
	maxPluginLists = bridge.MaxLine / 2
	maxStateEvent  = bridge.MaxLine - 1024
)

func fitPlugins(list []plugin.Info, most int) (cut []string) {
	sizes, total := make([]int, len(list)), 0
	measure := func(i int) {
		total -= sizes[i]
		data, _ := bridge.Encode(list[i])
		sizes[i] = len(data)
		total += sizes[i]
	}
	for i := range list {
		measure(i)
	}
	for total > most {
		at := slices.Index(sizes, slices.Max(sizes))
		in := &list[at]
		if len(in.Values)+len(in.Actions)+len(in.Signals) == 0 {
			return cut
		}
		if !slices.Contains(in.Held, action.EveryID) && slices.ContainsFunc(in.Actions, func(a plugin.Named) bool { return a.Confirm && !slices.Contains(in.Held, a.ID) }) {
			in.Held = []string{action.EveryID}
		}
		in.Values, in.Actions, in.Signals = []plugin.Named{}, []plugin.Named{}, []plugin.Named{}
		measure(at)
		cut = append(cut, in.ID)
	}
	return cut
}

func (s *Service) PluginsChanged() {
	if s.d.Plugins == nil {
		return
	}
	mark, err := json.Marshal(struct {
		List    []plugin.Info
		Updates *plugin.Updates
	}{s.d.Plugins.List(), s.pluginUpdates()})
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

const (
	maxIcons = 20
	iconSide = 64
)

type holdOut struct {
	StartMs int64 `json:"startMs"`
	LeastMs int64 `json:"leastMs"`
	MostMs  int64 `json:"mostMs"`
}

type pluginsOut struct {
	Plugins []plugin.Info `json:"plugins"`
	Hold    holdOut       `json:"hold"`
}

type valuesOut struct {
	Values map[string]plugin.Live `json:"values"`
}

type iconsArgs struct {
	Plugin string   `json:"plugin"`
	Kind   string   `json:"kind"`
	IDs    []string `json:"ids"`
}

func (s *Service) pluginsCall(args json.RawMessage) (any, error) {
	var a struct {
		Refresh *bool      `json:"refresh"`
		Values  *string    `json:"values"`
		Icons   *iconsArgs `json:"icons"`
	}
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("plugins: bad arguments: %w", err)
		}
	}
	if a.Icons != nil {
		return s.pluginIcons(*a.Icons)
	}
	if a.Values != nil {
		return valuesOut{Values: s.pluginValues(*a.Values)}, nil
	}
	if s.d.Plugins != nil && (a.Refresh == nil || *a.Refresh) {
		s.d.Plugins.Refresh()
	}
	return pluginsOut{
		Plugins: s.pluginList(),
		Hold: holdOut{
			StartMs: action.DangerHold.Milliseconds(),
			LeastMs: action.MinDangerHold.Milliseconds(),
			MostMs:  action.MaxHold.Milliseconds(),
		},
	}, nil
}

func (s *Service) pluginSeen(args json.RawMessage) (any, error) {
	if s.d.Plugins == nil {
		return nil, errors.New("pluginSeen: Commander has no plugins")
	}
	var a struct {
		ID    string `json:"id"`
		Files string `json:"files"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("pluginSeen: bad arguments: %w", err)
	}
	if err := s.d.Plugins.Seen(a.ID, a.Files); err != nil {
		return nil, fmt.Errorf("pluginSeen: %w", err)
	}
	return nil, nil
}

func (s *Service) pluginValues(id string) map[string]plugin.Live {
	if s.d.Plugins == nil {
		return map[string]plugin.Live{}
	}
	return s.d.Plugins.Values(id)
}

func (s *Service) pluginIcons(a iconsArgs) (any, error) {
	if len(a.IDs) > maxIcons {
		return nil, fmt.Errorf("plugins: bad arguments: at most %d icons at once", maxIcons)
	}
	icons := map[string]any{}
	for _, id := range a.IDs {
		if s.d.Plugins == nil {
			break
		}
		icon, err := s.d.Plugins.Icon(a.Plugin, id, a.Kind)
		if err != nil {
			continue
		}
		drawn, err := pngAnswer(picture.FitInto(icon.Image, iconSide, iconSide))
		if err != nil {
			return nil, fmt.Errorf("plugins: %w", err)
		}
		icons[id] = drawn["png"]
	}
	return map[string]any{"icons": icons}, nil
}

func (s *Service) importIcon(id, icon, kind string) (string, error) {
	if s.d.Plugins == nil {
		return "", errBadIcon
	}
	got, err := s.d.Plugins.Icon(id, icon, kind)
	if err != nil {
		return "", errBadIcon
	}
	return store.ImportPictureData(s.d.Dir, id+"-"+icon+".png", kind, got.Data)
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
	if errors.Is(err, plugin.ErrUnknown) {
		return nil, fmt.Errorf("setPlugin: %w", err)
	}
	if err != nil {
		s.logf("control: setPlugin %s on=%v: %v", a.ID, a.On, err)
		return nil, errors.New("setPlugin: " + pluginReason(err))
	}
	return map[string]any{"plugins": s.pluginList(), "question": q}, nil
}

func pluginReason(err error) string {
	if errors.Is(err, plugin.ErrFiles) {
		return plugin.FilesReason(err)
	}
	if errors.Is(err, plugin.ErrBusy) {
		return plugin.ErrBusy.Error()
	}
	return settingsReason(err)
}
