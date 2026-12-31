// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/battery"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/module"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/unit"
)

type unitInstance interface {
	View() unit.View
	Send(ctx context.Context, file string) (sent bool, st unit.Status, err error)
}

type unitOn struct {
	info module.Info
	inst unitInstance
	view unit.View
	part layout.UnitPart
}

type unitInfo struct {
	Kind       string                         `json:"kind"`
	ReadOnly   bool                           `json:"readOnly,omitempty"`
	Firmware   string                         `json:"firmware,omitempty"`
	ReportRate int                            `json:"reportRate,omitempty"`
	Zones      []unitZone                     `json:"zones"`
	Effects    []unitEffect                   `json:"effects"`
	Active     string                         `json:"active"`
	Profiles   map[string]map[string]unitLook `json:"profiles"`
	LoadError  string                         `json:"loadError"`

	on unitOn
}

type unitZone struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Empty   bool   `json:"empty,omitempty"`
	Untried bool   `json:"untried,omitempty"`
}

type unitEffect struct {
	ID         string `json:"id"`
	Colors     int    `json:"colors"`
	Brightness bool   `json:"brightness"`
}

type unitLook struct {
	Effect     string   `json:"effect"`
	Colors     []string `json:"colors"`
	Brightness *int     `json:"brightness"`
}

func (s *Service) units() []unitOn {
	var out []unitOn
	for _, in := range s.d.Modules.Modules() {
		inst, ok := s.d.Modules.Instance(in.ID).(unitInstance)
		if !ok || !s.d.Modules.On(in.ID) {
			continue
		}
		v := inst.View()
		if v.Unit.Shown() {
			part, _ := v.Unit.Lighting()
			out = append(out, unitOn{in, inst, v, part})
		}
	}
	return out
}

func (s *Service) litUnits() []unitOn {
	return slices.DeleteFunc(s.units(), func(u unitOn) bool { return u.view.Unit.ReadOnly() })
}

func (s *Service) addUnits(out *stateInfo) {
	missing := s.missingFile()
	for _, u := range s.units() {
		id := string(u.info.ID)
		out.Devices = append(out.Devices, s.unitEntry(u, missing))
		if out.ActiveGame == nil && u.view.Status.Ready() && !u.view.Unit.ReadOnly() {
			out.ActiveGame = &activeGameInfo{Device: id, Name: u.view.Game}
		}
		if out.Units == nil {
			out.Units = map[string]*unitInfo{}
		}
		out.Units[id] = unitPage(u)
	}
}

func unitPage(u unitOn) *unitInfo {
	p := &unitInfo{Kind: u.view.Unit.Kind, Zones: []unitZone{}, Effects: []unitEffect{}, Profiles: map[string]map[string]unitLook{}, on: u}
	if u.view.Unit.ReadOnly() {
		p.ReadOnly = true
		if u.view.Status.Ready() {
			p.Firmware, p.ReportRate = u.view.Status.Read.Firmware, u.view.Status.Read.ReportRate
		}
		return p
	}
	p.Active = desktopID
	for _, z := range u.part.Zones {
		p.Zones = append(p.Zones, unitZone(z))
	}
	for _, e := range u.part.Effects {
		p.Effects = append(p.Effects, unitEffect(e))
	}
	return p
}

func (s *Service) unitEntry(u unitOn, missing string) deviceInfo {
	id, st := string(u.info.ID), u.view.Status
	n := s.deviceNaming(id, u.info.Name)
	e := deviceInfo{ID: id, Name: n.Name, Renamed: n.Given, Known: true, Connected: st.Ready(), Status: "not connected", Tone: "warm"}
	if e.Connected {
		e.Status, e.Tone = "connected", "ok"
		if st.Read.HasBattery {
			e.Battery = battery.LevelText(st.Read.Battery)
		}
		return e
	}
	h := u.view.Holder()
	switch {
	case st.Held && h.Program == "":
		e.trouble(device.Failed)
	case st.Held:
		e.Held, e.HeldLines, e.HeldHelp = true, module.HeldLines(n, h), module.HeldHelp(h)
	case missing != "":
		e.needs(missing)
	default:
		e.refuse(n, st.Refusal)
	}
	return e
}

func (s *Service) unitProfiles(out *stateInfo, cfg, disk *layout.Config) {
	for id, p := range out.Units {
		if p.ReadOnly {
			continue
		}
		read := func(game string, g *layout.Game) {
			f, err := layout.LoadUnitFile(s.d.Dir, folder.Device(id), profileFileOf(g, disk))
			if err != nil && p.LoadError == "" {
				p.LoadError = err.Error()
			}
			p.Profiles[game] = nil
			if f != nil {
				p.Profiles[game] = looksOut(p.on.part.Looks(*f))
			}
		}
		read(desktopID, cfg.Desktop)
		for i := range cfg.Games {
			game := gameID(cfg, cfg.Games[i])
			read(game, &cfg.Games[i])
			if profileFileOf(&cfg.Games[i], disk) == p.on.view.File {
				p.Active = game
			}
		}
	}
}

func looksOut(looks []layout.UnitLight) map[string]unitLook {
	out := map[string]unitLook{}
	for _, l := range looks {
		out[l.ID] = unitLook{Effect: l.Effect, Colors: append([]string{}, l.Colors...), Brightness: &l.Brightness}
	}
	return out
}

func looksIn(data json.RawMessage) ([]layout.UnitLight, error) {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil, nil
	}
	var in map[string]unitLook
	if err := decodeStrict(data, &in); err != nil {
		return nil, err
	}
	out := []layout.UnitLight{}
	for _, id := range slices.Sorted(maps.Keys(in)) {
		l := layout.UnitLight{ID: id, Effect: in[id].Effect, Brightness: layout.DefaultBrightness}
		for _, c := range in[id].Colors {
			l.Colors = append(l.Colors, strings.ToUpper(c))
		}
		if b := in[id].Brightness; b != nil {
			l.Brightness = *b
		}
		out = append(out, l)
	}
	return out, nil
}

func decodeStrict(data []byte, to any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(to); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("there is something after it")
	}
	return nil
}

func (s *Service) saveUnitLighting(ctx context.Context, args json.RawMessage) (any, error) {
	const name = "saveUnitLighting"
	var a struct {
		Device   string          `json:"device"`
		Profile  string          `json:"profile"`
		Lighting json.RawMessage `json:"lighting"`
	}
	if err := decodeStrict(args, &a); err != nil {
		return nil, fmt.Errorf("%s: bad arguments: %w", name, err)
	}
	if a.Profile == "" || a.Lighting == nil {
		return nil, fmt.Errorf("%s: profile and lighting are required", name)
	}
	on := s.litUnits()
	i := slices.IndexFunc(on, func(u unitOn) bool { return string(u.info.ID) == a.Device })
	if i < 0 {
		return nil, fmt.Errorf("%s: the device %q is not available", name, a.Device)
	}
	u := on[i]
	looks, err := looksIn(a.Lighting)
	if err == nil && looks != nil {
		err = u.part.CheckLooks(looks)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	cfg, disk, err := s.configs()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	file, err := fileIn(cfg, disk, a.Profile, profileFileOf)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if u.view.Status.Held {
		s.logf("%s refused: another program is using %s", name, u.info.Name)
		if u.view.Holder().Program == "" {
			return map[string]any{"ok": false, "error": reasonInLogText}, nil
		}
		return map[string]any{"ok": false, "refused": "held"}, nil
	}
	if _, err := store.SaveUnitLighting(s.d.Dir, u.view.Unit, file, looks); err != nil {
		s.logf("control: %s: %v", name, err)
		text := reasonInLogText
		var damaged *store.DamagedError
		if errors.As(err, &damaged) {
			text = damaged.Error()
		}
		return map[string]any{"ok": false, "error": text}, nil
	}
	sent, st, err := u.inst.Send(ctx, file)
	if err != nil {
		s.logf("control: %s: saved, not sent yet: %v", name, err)
	}
	s.queueState()
	return map[string]any{"ok": true, "sent": sent, "connected": st.Ready(), "held": st.Held}, nil
}
