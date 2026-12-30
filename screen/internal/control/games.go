// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/store"
)

const gameChangedText = "This game profile was changed outside Commander since you opened it."

const (
	desktopID    = "desktop"
	desktopRel   = folder.DesktopFile
	layoutPrefix = "layout:"
)

func relOf(dir, file string) string {
	r, err := filepath.Rel(dir, file)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(r)
}

func gameID(cfg *layout.Config, g layout.Game) string {
	if rel := relOf(cfg.Dir, g.File); strings.HasPrefix(rel, folder.Profiles+"/") {
		return rel
	}
	return layoutPrefix + g.Program
}

type profileName struct {
	Number int    `json:"number"`
	Name   string `json:"name"`
}

type gameProfileOut struct {
	ID         string        `json:"id"`
	File       string        `json:"file"`
	Version    string        `json:"version"`
	Name       string        `json:"name"`
	ShortName  string        `json:"shortName"`
	Program    string        `json:"program"`
	KB7        *int          `json:"kb7"`
	Desktop    bool          `json:"desktop"`
	Profiles   []profileName `json:"profiles"`
	Taken      []profileName `json:"taken"`
	DisplayPad string        `json:"displaypad,omitempty"`
	Lighting   []lightingUse `json:"lighting,omitempty"`
	Places     []placesOut   `json:"places"`
}

type placesOut struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Max   int    `json:"max"`
	Taken []int  `json:"taken"`
}

const kb7ProfileCount = 5

func (s *Service) places(cfg *layout.Config, g *layout.Game) []placesOut {
	if !s.kb7Open() {
		return []placesOut{}
	}
	return []placesOut{s.kb7PlacesOf(cfg, g)}
}

func (s *Service) kb7PlacesOf(cfg *layout.Config, g *layout.Game) placesOut {
	max := kb7ProfileCount
	if s.d.Modules != nil {
		for _, in := range s.d.Modules.Modules() {
			if in.ID == deviceKB7 && in.Places > 0 {
				max = in.Places
			}
		}
	}
	taken := []int{}
	for _, t := range takenOf(cfg, g) {
		taken = append(taken, t.Number)
	}
	sort.Ints(taken)
	return placesOut{ID: deviceKB7, Name: s.deviceName(deviceKB7, kb7Product), Max: max, Taken: taken}
}

const (
	padOwn         = "own"
	padDesktop     = "desktop"
	padDesktopNone = "desktop-none"
)

func (s *Service) padShows(cfg *layout.Config, g *layout.Game) string {
	if !s.padOn() {
		return ""
	}
	pad, err := layout.LoadPad(s.d.Dir, nil)
	if err != nil {
		s.logf("control: gameProfile: %v", err)
		return ""
	}
	def := layout.PadFileOf(cfg.Desktop)
	switch {
	case g != nil && pad.ShownFile(g, cfg.Desktop) != def:
		return padOwn
	case len(pad.Buttons[def]) == 0:
		return padDesktopNone
	}
	return padDesktop
}

func isDefault(cfg *layout.Config, id string) bool {
	if id == desktopID {
		return true
	}
	if cfg.Desktop == nil {
		return strings.EqualFold(id, desktopRel)
	}
	return strings.EqualFold(id, relOf(cfg.Dir, cfg.Desktop.File))
}

func (s *Service) taken(cfg *layout.Config, g *layout.Game) []profileName {
	if !s.kb7Open() {
		return []profileName{}
	}
	return takenOf(cfg, g)
}

func takenOf(cfg *layout.Config, g *layout.Game) []profileName {
	out := []profileName{}
	all := append([]layout.Game(nil), cfg.Games...)
	if cfg.Desktop != nil {
		all = append([]layout.Game{*cfg.Desktop}, all...)
	} else {
		n := cfg.DesktopProfile()
		all = append([]layout.Game{{Name: "Desktop", KB7: &n}}, all...)
	}
	seen := map[byte]bool{}
	for _, o := range all {
		if o.KB7 == nil || seen[*o.KB7] || (g != nil && o.File == g.File && o.Name == g.Name) {
			continue
		}
		seen[*o.KB7] = true
		out = append(out, profileName{int(*o.KB7), o.Name})
	}
	return out
}

func (s *Service) gameProfile(args json.RawMessage) (any, error) {
	var a struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("gameProfile: bad arguments: %w", err)
	}
	for try := 1; ; try++ {
		out, isOneVersion, err := s.readGameProfile(a.ID)
		if err != nil {
			return nil, fmt.Errorf("gameProfile: %w", err)
		}
		if isOneVersion {
			return out, nil
		}
		if try == gameProfileTries {
			out.Version = ""
			return out, nil
		}
	}
}

const gameProfileTries = 3

func (s *Service) readGameProfile(id string) (out gameProfileOut, isOneVersion bool, err error) {
	cfg, disk, err := s.configs()
	if err != nil {
		return out, false, err
	}
	out = gameProfileOut{ID: id, Profiles: []profileName{}, Taken: []profileName{}, Places: []placesOut{}}
	if s.kb7Open() {
		for _, p := range cfg.Profiles {
			out.Profiles = append(out.Profiles, profileName{int(p.Number), profileNameOf(cfg, p.Number)})
		}
	}

	var g *layout.Game
	switch {
	case isDefault(cfg, id):
		out.ID, out.Desktop = desktopID, true
		if cfg.Desktop == nil {
			n := int(cfg.DesktopProfile())
			out.Name, out.KB7 = "Desktop", &n
			out.Places = s.places(cfg, &layout.Game{Name: "Desktop"})
			out.Lighting = s.lightingUses(cfg, disk, nil, true)
			return out, true, nil
		}
		g = cfg.Desktop
	case id == "":
		out.DisplayPad = s.padShows(cfg, nil)
		out.Lighting = s.lightingUses(cfg, disk, nil, false)
		out.Taken = s.taken(cfg, nil)
		out.Places = s.places(cfg, nil)
		return out, true, nil
	default:
		for i := range cfg.Games {
			if gameID(cfg, cfg.Games[i]) == id {
				g = &cfg.Games[i]
			}
		}
		if g == nil {
			return out, false, fmt.Errorf("no game profile %q", id)
		}
	}

	out.File, out.Name, out.ShortName, out.Program = relOf(cfg.Dir, g.File), g.Name, g.ShortName, g.Program
	out.Taken = s.taken(cfg, g)
	out.Places = s.places(cfg, g)
	out.Lighting = s.lightingUses(cfg, disk, g, out.Desktop)
	if !out.Desktop {
		out.DisplayPad = s.padShows(cfg, g)
	}
	if g.KB7 != nil {
		n := int(*g.KB7)
		out.KB7 = &n
	}
	if strings.HasPrefix(id, layoutPrefix) {
		return out, true, nil
	}
	data, err := store.GameData(s.d.Dir, relOf(cfg.Dir, g.File), s.kb7Open())
	if err != nil {
		return out, false, err
	}
	out.Version = store.Version(data)
	return out, g.IsIn(data, out.Desktop), nil
}

func (s *Service) saveGameProfile(args json.RawMessage) (any, error) {
	var a struct {
		ID        string `json:"id"`
		Version   string `json:"version"`
		Name      string `json:"name"`
		ShortName string `json:"shortName"`
		Program   string `json:"program"`
		KB7       *int   `json:"kb7"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("saveGameProfile: bad arguments: %w", err)
	}
	g := store.GameEdit{Name: a.Name, ShortName: a.ShortName, Program: a.Program, NoLayout: !s.kb7Open(), NoPad: !s.padOn()}
	if a.KB7 != nil {
		if *a.KB7 < 0 || *a.KB7 > 4 {
			return nil, fmt.Errorf("saveGameProfile: unknown profile %d", *a.KB7)
		}
		n := byte(*a.KB7)
		g.KB7 = &n
	}
	file, res, err := store.SaveGame(s.d.Dir, a.ID, a.Version, g)
	for _, why := range res.LeftAlone {
		s.logf("a file of a device that is off was left alone while a game profile was renamed: %v", why)
	}
	out := s.saveAnswer("saveGameProfile", gameChangedText, res, err, func(err error) map[string]any {
		var fe *store.GameFieldError
		if errors.As(err, &fe) {
			return map[string]any{"ok": false, "error": fe.Msg, "field": fe.Field}
		}
		return nil
	})
	if out["ok"] == true {
		out["id"] = file
	}
	return out, nil
}

func (s *Service) deleteGameProfile(args json.RawMessage) (any, error) {
	var a struct {
		ID      string `json:"id"`
		Version string `json:"version"`
		Files   bool   `json:"files"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("deleteGameProfile: bad arguments: %w", err)
	}
	res, err := store.DeleteGame(s.d.Dir, a.ID, a.Version, store.DeleteOpts{Files: a.Files, NoEverest: !s.everestOn(), NoLayout: !s.kb7Open(), NoPad: !s.padOn(), Off: s.d.Modules.Off()})
	out := s.saveAnswer("deleteGameProfile", gameChangedText, res, err, noRefusals)
	if out["ok"] == true {
		out["moved"] = append([]string{}, res.Moved...)
	}
	return out, nil
}

type keptOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Service) keptGameProfiles() (any, error) {
	list, err := store.ListKept(s.d.Dir)
	if err != nil {
		return nil, fmt.Errorf("keptGameProfiles: %w", err)
	}
	out := []keptOut{}
	for _, k := range list {
		out = append(out, keptOut{k.ID, k.Name})
	}
	return map[string]any{"profiles": out}, nil
}

func (s *Service) loadGameProfile(args json.RawMessage) (any, error) {
	var a struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("loadGameProfile: bad arguments: %w", err)
	}
	file, res, err := store.LoadKept(s.d.Dir, a.ID, !s.kb7Open())
	out := s.saveAnswer("loadGameProfile", gameChangedText, res, err, noRefusals)
	if out["ok"] == true {
		out["id"] = file
	}
	return out, nil
}

func (s *Service) setDefaultProfile(args json.RawMessage) (any, error) {
	var a struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("setDefaultProfile: bad arguments: %w", err)
	}
	res, err := store.SetDefault(s.d.Dir, a.ID, a.Version, !s.kb7Open())
	return s.saveAnswer("setDefaultProfile", gameChangedText, res, err, noRefusals), nil
}

func noRefusals(error) map[string]any { return nil }

var windowsOwn = map[string]bool{
	"system": true, "idle": true, "registry": true, "smss.exe": true, "csrss.exe": true,
	"wininit.exe": true, "services.exe": true, "lsass.exe": true, "svchost.exe": true,
	"dwm.exe": true, "winlogon.exe": true, "fontdrvhost.exe": true, "sihost.exe": true,
	"conhost.exe": true, "runtimebroker.exe": true,
	"commander.exe": true, "kb7screen.exe": true,
}

func windowsFolder() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = os.Getenv("windir")
	}
	if root == "" {
		return ""
	}
	return strings.ToLower(strings.TrimRight(root, `\/`)) + `\`
}

func (s *Service) runningPrograms() (any, error) {
	programs := []string{}
	if s.d.Running == nil {
		return map[string]any{"programs": programs}, nil
	}
	list, err := s.d.Running()
	if err != nil {
		return nil, fmt.Errorf("runningPrograms: %w", err)
	}
	win := windowsFolder()
	seen := map[string]bool{}
	for _, p := range list {
		low := strings.ToLower(p.Name)
		if low == "" || windowsOwn[low] || seen[low] {
			continue
		}
		if win != "" && strings.HasPrefix(strings.ToLower(strings.ReplaceAll(p.Path, "/", `\`)), win) {
			continue
		}
		seen[low] = true
		programs = append(programs, p.Name)
	}
	sort.Slice(programs, func(i, j int) bool {
		a, b := strings.ToLower(programs[i]), strings.ToLower(programs[j])
		if a != b {
			return a < b
		}
		return programs[i] < programs[j]
	})
	return map[string]any{"programs": programs}, nil
}

type volumeOut struct {
	Name  string `json:"name"`
	Level int    `json:"level"`
	Muted bool   `json:"muted"`
}

type programVolumeOut struct {
	Name   string `json:"name"`
	Level  int    `json:"level"`
	Muted  bool   `json:"muted"`
	Active bool   `json:"active"`
}

type mixerOut struct {
	Available bool               `json:"available"`
	System    volumeOut          `json:"system"`
	Programs  []programVolumeOut `json:"programs"`
}

func (s *Service) mixer() mixerOut {
	none := mixerOut{Programs: []programVolumeOut{}}
	if s.d.Mixer == nil {
		return none
	}
	sys, progs, ok, err := s.d.Mixer()
	text := ""
	if ok && err != nil {
		text = err.Error()
	}
	s.mixMu.Lock()
	changed := text != s.mixErr
	s.mixErr = text
	s.mixMu.Unlock()
	if text != "" && changed {
		s.logf("control: mixer: %v", err)
	}
	if !ok || err != nil {
		return none
	}
	out := mixerOut{Available: true, System: volumeOut{sys.Name, sys.Level, sys.Muted}, Programs: []programVolumeOut{}}
	for _, p := range progs {
		out.Programs = append(out.Programs, programVolumeOut{p.Name, p.Level, p.Muted, p.Active})
	}
	return out
}
