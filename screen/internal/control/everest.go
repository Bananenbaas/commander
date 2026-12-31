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

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

type everestInstance interface {
	Held() (bool, error)
	Send(context.Context, string) (bool, module.EverestStatus, error)
	SendDock(context.Context) (bool, module.EverestStatus, error)
}

type everestInfo struct {
	Connected  bool                               `json:"connected"`
	Held       bool                               `json:"held"`
	Unanswered bool                               `json:"unanswered"`
	Refused    []string                           `json:"refused"`
	Dock       string                             `json:"dock"`
	Numpad     string                             `json:"numpad"`
	Active     string                             `json:"active"`
	Profiles   map[string]*layout.EverestLighting `json:"profiles"`
	Adjusts    map[string]layout.EverestAdjust    `json:"adjusts"`
	LoadError  string                             `json:"loadError"`
	Dial       everestDockInfo                    `json:"dockSettings"`
	Choices    everestDockChoices                 `json:"dockChoices"`
	game       string
}

func (s *Service) setEverest(id module.ID, st module.EverestStatus) {
	s.mu.Lock()
	s.everest = st
	if st.Connected || st.Unanswered || st.Refusal.Kind != device.NotRefused {
		s.everestSeen = true
	}
	s.mu.Unlock()
	if svc, ok := winsvc.ForDevice(string(id)); ok && st.Held {
		s.forgetStarts(svc.Name)
	}
	s.queueState()
}

func everestLead(lead string, st module.EverestStatus) string {
	if !st.Connected {
		return lead
	}
	for _, part := range []struct{ name, side string }{{"media dock", st.Dock}, {"number pad", st.Numpad}} {
		switch part.side {
		case "left", "right":
			lead += " · " + part.name + " on the " + part.side
		case "none":
			lead += " · " + part.name + " not attached"
		}
	}
	return lead
}

func (s *Service) everestInstance() (module.Info, everestInstance) {
	for _, in := range s.d.Modules.Modules() {
		if i, ok := s.d.Modules.Instance(in.ID).(everestInstance); ok && s.d.Modules.On(in.ID) {
			return in, i
		}
	}
	return module.Info{}, nil
}

func (s *Service) everestOn() bool { _, inst := s.everestInstance(); return inst != nil }

func (s *Service) addEverest(out *stateInfo) {
	in, inst := s.everestInstance()
	if inst == nil {
		return
	}
	s.mu.Lock()
	st, seen := s.everest, s.everestSeen
	s.mu.Unlock()
	id := string(in.ID)
	n := s.deviceNaming(id, in.Name)
	e := deviceInfo{
		ID: id, Name: n.Name, Renamed: n.Given,
		Known:     seen || s.d.IsFolder(folder.Path(s.d.Dir, folder.Device(id).Dir())),
		Connected: st.Connected, Held: st.Held, Unanswered: st.Unanswered,
		Status: "not connected", Tone: "warm",
	}
	if e.Connected {
		e.Status, e.Tone = "connected", "ok"
	} else if e.Unanswered {
		e.Status = "not responding"
	}
	e.refuse(n, st.Refusal)
	if out.ActiveGame == nil && st.Connected {
		out.ActiveGame = &activeGameInfo{Device: id, Name: st.Game}
	}
	out.Devices = append(out.Devices, e)
	out.Everest = &everestInfo{
		Connected: e.Connected, Held: e.Held, Unanswered: e.Unanswered, Refused: e.Refused,
		Dock: st.Dock, Numpad: st.Numpad,
		Active: desktopID, game: st.Game,
		Profiles: map[string]*layout.EverestLighting{},
		Adjusts:  layout.EverestEffects(),
		Choices:  dockChoices(),
	}
	s.everestDock(out.Everest, st)
}

func profileFileOf(g *layout.Game, disk *layout.Config) string {
	if disk.Legacy && g != nil && g.Program != "" {
		for i := range disk.Games {
			if disk.Games[i].Program == g.Program {
				return layout.PadFileOf(&disk.Games[i])
			}
		}
	}
	return layout.PadFileOf(g)
}

func (s *Service) everestProfiles(out *stateInfo, cfg, disk *layout.Config) {
	p := out.Everest
	if p == nil {
		return
	}
	read := func(id string, g *layout.Game) {
		light, err := layout.LoadEverest(s.d.Dir, profileFileOf(g, disk))
		if err != nil && p.LoadError == "" {
			p.LoadError = err.Error()
		}
		p.Profiles[id] = light
	}
	read(desktopID, cfg.Desktop)
	for i, g := range cfg.Games {
		id := gameID(cfg, g)
		if g.Name == p.game || disk.Legacy && g.Program != "" && g.Program == p.game {
			p.Active = id
		}
		read(id, &cfg.Games[i])
	}
}

func (s *Service) saveEverest(ctx context.Context, args json.RawMessage) (any, error) {
	_, inst := s.everestInstance()
	if inst == nil {
		return nil, errors.New("saveEverest: the keyboard is not available")
	}
	var a struct {
		Profile  string          `json:"profile"`
		Lighting json.RawMessage `json:"lighting"`
	}
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return nil, fmt.Errorf("saveEverest: bad arguments: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("saveEverest: unexpected data after the arguments")
	}
	if a.Profile == "" || a.Lighting == nil {
		return nil, errors.New("saveEverest: profile and lighting are required")
	}
	var light *layout.EverestLighting
	if !bytes.Equal(bytes.TrimSpace(a.Lighting), []byte("null")) {
		light = &layout.EverestLighting{Brightness: 75}
		d := json.NewDecoder(bytes.NewReader(a.Lighting))
		d.DisallowUnknownFields()
		if err := d.Decode(light); err != nil {
			return nil, fmt.Errorf("saveEverest: %w", err)
		}
		light.Color, light.Color2 = strings.ToUpper(light.Color), strings.ToUpper(light.Color2)
		if err := light.Check(); err != nil {
			return nil, fmt.Errorf("saveEverest: %w", err)
		}
	}
	file, err := s.deviceFileOf(a.Profile, profileFileOf)
	if err != nil {
		return nil, fmt.Errorf("saveEverest: %w", err)
	}
	return s.keepEverest(ctx, "saveEverest", inst, func() error {
		_, err := store.SaveEverest(s.d.Dir, file, light)
		return err
	}, func() (bool, module.EverestStatus, error) { return inst.Send(ctx, file) })
}

func (s *Service) keepEverest(ctx context.Context, name string, inst everestInstance, save func() error, send func() (bool, module.EverestStatus, error)) (any, error) {
	held, err := inst.Held()
	if err != nil {
		s.logf("control: %s: %v", name, err)
		return map[string]any{"ok": false, "error": reasonInLogText}, nil
	}
	if held {
		if _, _, err := inst.Send(ctx, ""); err != nil {
			s.logf("control: %s: %v", name, err)
		}
		return map[string]any{"ok": false, "refused": "held"}, nil
	}
	if err := save(); err != nil {
		s.logf("control: %s: %v", name, err)
		text := reasonInLogText
		var damaged *store.DamagedError
		if errors.As(err, &damaged) {
			text = damaged.Error()
		}
		return map[string]any{"ok": false, "error": text}, nil
	}
	sent, st, err := send()
	if err != nil {
		s.logf("control: %s: saved: %v", name, err)
		s.mu.Lock()
		st = s.everest
		s.mu.Unlock()
	}
	s.queueState()
	return map[string]any{"ok": true, "sent": sent, "connected": st.Connected, "held": st.Held}, nil
}
