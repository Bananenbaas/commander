// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

type everestDockInfo struct {
	layout.EverestDock
	Saved bool `json:"saved"`
}

type everestDockChoices struct {
	Clocks     []string `json:"clocks"`
	Shows      []string `json:"shows"`
	MinSeconds int      `json:"minSeconds"`
	MaxSeconds int      `json:"maxSeconds"`
}

func dockChoices() everestDockChoices {
	return everestDockChoices{layout.EverestClocks, layout.EverestShows, layout.EverestDockMinSeconds, layout.EverestDockMaxSeconds}
}

func (s *Service) everestDock(p *everestInfo, st module.EverestStatus) {
	saved, err := layout.LoadEverestDock(s.d.Dir)
	if err != nil {
		p.LoadError = err.Error()
	}
	switch {
	case saved != nil:
		p.Dial = everestDockInfo{*saved, true}
		p.Dial.MenuColor = strings.ToUpper(p.Dial.MenuColor)
	case st.DockRead:
		p.Dial.EverestDock = st.DockNow
	default:
		p.Dial.EverestDock = layout.EverestDockDefault()
	}
}

func (s *Service) saveEverestDock(ctx context.Context, args json.RawMessage) (any, error) {
	_, inst := s.everestInstance()
	if inst == nil {
		return nil, errors.New("saveEverestDock: the keyboard is not available")
	}
	var a struct {
		Settings *layout.EverestDock `json:"settings"`
	}
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return nil, fmt.Errorf("saveEverestDock: bad arguments: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("saveEverestDock: unexpected data after the arguments")
	}
	if a.Settings == nil {
		return nil, errors.New("saveEverestDock: settings are required")
	}
	a.Settings.MenuColor = strings.ToUpper(a.Settings.MenuColor)
	if err := a.Settings.Check(); err != nil {
		return nil, fmt.Errorf("saveEverestDock: %w", err)
	}
	return s.keepEverest(ctx, "saveEverestDock", inst, func() error {
		_, err := store.SaveEverestDock(s.d.Dir, *a.Settings)
		return err
	}, func() (bool, module.EverestStatus, error) { return inst.SendDock(ctx) })
}
