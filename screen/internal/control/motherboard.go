// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/gigabyte"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/store"
	"github.com/Bananenbaas/commander/screen/internal/winsvc"
)

const deviceBoard = "motherboard"

type boardInfo struct {
	Connected bool                 `json:"connected"`
	Held      bool                 `json:"held"`
	LoadError string               `json:"loadError"`
	Zones     []boardZoneInfo      `json:"zones"`
	Adjusts   map[string]adjustOut `json:"adjusts"`
}

type boardZoneInfo struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Effect     string `json:"effect"`
	Color      string `json:"color"`
	Brightness int    `json:"brightness"`
	Speed      int    `json:"speed"`
}

type boardZoneIn struct {
	ID         string  `json:"id"`
	Effect     *string `json:"effect"`
	Color      *string `json:"color"`
	Brightness *int    `json:"brightness"`
	Speed      *int    `json:"speed"`
}

type adjustOut struct {
	Brightness bool `json:"brightness"`
	Speed      bool `json:"speed"`
}

var saveMotherboard = store.SaveMotherboard

func (s *Service) boardOwner() (*gigabyte.Owner, gigabyte.Model, bool) {
	b, ok := s.d.Modules.Instance(deviceBoard).(interface {
		Lighting() (*gigabyte.Owner, gigabyte.Model)
	})
	if !ok {
		return nil, gigabyte.Model{}, false
	}
	o, m := b.Lighting()
	return o, m, true
}

func (s *Service) SetBoard(st gigabyte.Status) {
	s.mu.Lock()
	s.board = st
	if st.Present || st.Refusal.Kind != device.NotRefused {
		s.boardSeen = true
	}
	s.mu.Unlock()
	if svc, ok := winsvc.ForDevice(deviceBoard); ok && st.Held {
		s.forgetStarts(svc.Name)
	}
	s.queueState()
}

func (s *Service) boardEntry(m gigabyte.Model, st gigabyte.Status, seen bool) deviceInfo {
	known := seen || s.d.IsFolder(folder.Path(s.d.Dir, folder.Motherboard.Dir()))
	n := s.deviceNaming(deviceBoard, m.Product)
	e := deviceInfo{ID: deviceBoard, Name: n.Name, Renamed: n.Given, Known: known, Connected: st.Connected,
		Status: "not connected", Tone: "warm", Held: st.Held}
	if e.Connected {
		e.Status, e.Tone = "connected", "ok"
	}
	e.refuse(n, st.Refusal)
	return e
}

func boardState(dir string, st gigabyte.Status, m gigabyte.Model) boardInfo {
	out := boardInfo{Connected: st.Connected, Held: st.Held, Zones: []boardZoneInfo{}, Adjusts: map[string]adjustOut{}}
	for _, e := range gigabyte.Effects() {
		out.Adjusts[string(e)] = adjustOut(gigabyte.Adjusts(e))
	}
	saved := map[string]layout.BoardZone{}
	f, err := store.MotherboardSettings(dir)
	if err != nil {
		out.LoadError = err.Error()
	} else {
		for _, z := range f.Zones(m.Product) {
			saved[z.ID] = z
		}
	}
	for _, zone := range m.Zones {
		z, ok := saved[zone.ID]
		if !ok {
			z = layout.UnsetBoardZone(zone.ID)
		}
		out.Zones = append(out.Zones, boardZoneInfo{ID: zone.ID, Label: zone.Label, Effect: z.Effect, Color: strings.ToUpper(z.Color), Brightness: z.Brightness, Speed: z.Speed})
	}
	return out
}

func (s *Service) saveMotherboard(ctx context.Context, args json.RawMessage) (any, error) {
	owner, m, ok := s.boardOwner()
	if !ok {
		return nil, fmt.Errorf("saveMotherboard: %s is not available", s.deviceNaming(deviceBoard, "motherboard").InSentence())
	}
	zones, err := boardZones(args, m)
	if err != nil {
		return nil, fmt.Errorf("saveMotherboard: %w", err)
	}
	if err := owner.Free(); errors.Is(err, gigabyte.ErrHeld) {
		s.logf("saveMotherboard refused: RGB Fusion is running")
		if _, err := owner.Look(ctx); err != nil {
			s.logf("control: saveMotherboard: the state doesn't show RGB Fusion yet: %v", err)
		}
		return map[string]any{"ok": false, "refused": "held"}, nil
	} else if err != nil {
		s.logf("control: saveMotherboard: %v", err)
		return map[string]any{"ok": false, "error": reasonInLogText}, nil
	}
	if _, err := saveMotherboard(s.d.Dir, m.Product, zones); err != nil {
		s.logf("control: saveMotherboard: %v", err)
		text := reasonInLogText
		var damaged *store.DamagedError
		if errors.As(err, &damaged) {
			text = damaged.Error()
		}
		return map[string]any{"ok": false, "error": text}, nil
	}
	out, err := owner.Send(ctx)
	if err != nil {
		s.logf("control: saveMotherboard: saved, not sent yet: %v", err)
		s.mu.Lock()
		out = gigabyte.Outcome{Status: s.board}
		s.mu.Unlock()
	}
	s.queueState()
	return map[string]any{"ok": true, "sent": out.Sent, "connected": out.Status.Connected, "held": out.Status.Held}, nil
}

func boardZones(args json.RawMessage, m gigabyte.Model) ([]layout.BoardZone, error) {
	var a struct {
		Zones []boardZoneIn `json:"zones"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("bad arguments: %w", err)
	}
	if len(a.Zones) == 0 {
		return nil, errors.New("bad arguments: at least one zone is needed")
	}
	zones := make([]layout.BoardZone, 0, len(a.Zones))
	seen := map[string]bool{}
	for _, in := range a.Zones {
		z, whole := layout.BoardZone{ID: in.ID}, layout.UnsetBoardZone(in.ID)
		whole.Effect = string(gigabyte.EffectOff)
		if in.Effect != nil {
			z.Effect, whole.Effect = *in.Effect, *in.Effect
		}
		if in.Color != nil {
			z.Color = strings.ToUpper(*in.Color)
			whole.Color = z.Color
		}
		if in.Brightness != nil {
			z.Brightness, whole.Brightness = *in.Brightness, *in.Brightness
		}
		if in.Speed != nil {
			z.Speed, whole.Speed = *in.Speed, *in.Speed
		}
		if !slices.ContainsFunc(m.Zones, func(have gigabyte.Zone) bool { return have.ID == z.ID }) {
			return nil, fmt.Errorf("bad arguments: %s has no zone %q", m.Product, z.ID)
		}
		if seen[z.ID] {
			return nil, fmt.Errorf("bad arguments: zone %q is there twice", z.ID)
		}
		seen[z.ID] = true
		if err := whole.Check(); err != nil {
			return nil, fmt.Errorf("bad arguments: %w", err)
		}
		zones = append(zones, z)
	}
	return zones, nil
}
