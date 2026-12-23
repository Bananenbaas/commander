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

// gameChangedText answers a save or delete of a game changed on disk.
const gameChangedText = "This game profile was changed outside Commander since you opened it."

// Game ids as the window uses them (see store.SaveGame).
const (
	desktopID    = "desktop"
	desktopRel   = folder.DesktopFile
	layoutPrefix = "layout:"
)

// relOf is file relative to dir, with forward slashes; "" when it is not
// inside dir.
func relOf(dir, file string) string {
	r, err := filepath.Rel(dir, file)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(r)
}

// gameID is the id the window names g by: its file in profiles/, or
// "layout:<program>" for a game still built from a layout.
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
	ID      string `json:"id"`
	File    string `json:"file"`
	Version string `json:"version"`
	Name    string `json:"name"`
	// ShortName is the name for devices with a small screen; "" for none.
	ShortName string        `json:"shortName"`
	Program   string        `json:"program"`
	KB7       *int          `json:"kb7"`
	Desktop   bool          `json:"desktop"`
	Profiles  []profileName `json:"profiles"`
	// Taken are the KB7 profiles that another game profile is on, by that
	// game profile's name: a KB7 profile belongs to one game profile.
	Taken []profileName `json:"taken"`
	// DisplayPad says whose buttons the DisplayPad shows while a game
	// profile other than the default profile is active: padOwn, padDesktop
	// (the default profile's), or padDesktopNone when the default profile has none
	// either. Left out for the default profile, without a DisplayPad loop, and
	// when devices/displaypad/ cannot be read.
	DisplayPad string `json:"displaypad,omitempty"`
	// Places are the devices in the window that hold game profiles, each on
	// a place of its own (module.Info.Places), for the rows of "What each
	// device does": whether the game profile is on a device is its own part
	// (kb7 for the KB7).
	Places []placesOut `json:"places"`
}

// placesOut is a device that holds game profiles: its id and name as the
// sidebar shows it, how many places it has, and the places the other game
// profiles are on, lowest first.
type placesOut struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Max   int    `json:"max"`
	Taken []int  `json:"taken"`
}

// kb7ProfileCount is how many game profiles the KB7 holds when Commander has no
// modules to say so (modules/kb7.Places).
const kb7ProfileCount = 5

// places are the devices of gameProfileOut.Places for game profile g of cfg
// (nil for a new one). Today that is the KB7 while it is in the window; a
// device module with places that is not the KB7 has no part of a game file
// yet that says where a game profile is on it, so it gets no row until it
// has one.
func (s *Service) places(cfg *layout.Config, g *layout.Game) []placesOut {
	if !s.kb7Open() {
		return []placesOut{}
	}
	return []placesOut{s.kb7PlacesOf(cfg, g)}
}

// kb7PlacesOf is the KB7's entry of places, without the gate.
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

// The values of gameProfileOut.DisplayPad.
const (
	padOwn         = "own"
	padDesktop     = "desktop"
	padDesktopNone = "desktop-none"
)

// padShows is gameProfileOut.DisplayPad for game profile g of cfg, which is
// not the default profile; nil for a new one, which has no buttons yet.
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

// isDefault reports whether the window's id names the default profile of cfg:
// "desktop", or the default profile's file (profiles/desktop.toml in a folder
// without a default profile's file).
func isDefault(cfg *layout.Config, id string) bool {
	if id == desktopID {
		return true
	}
	if cfg.Desktop == nil {
		return strings.EqualFold(id, desktopRel)
	}
	return strings.EqualFold(id, relOf(cfg.Dir, cfg.Desktop.File))
}

// taken lists the KB7 profiles another game profile than g (nil for a new
// one) is on, while the KB7 is in the window.
func (s *Service) taken(cfg *layout.Config, g *layout.Game) []profileName {
	if !s.kb7Open() {
		return []profileName{}
	}
	return takenOf(cfg, g)
}

// takenOf is taken without the gate.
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
	cfg, err := s.load()
	if err != nil {
		return nil, fmt.Errorf("gameProfile: %w", err)
	}
	out := gameProfileOut{ID: a.ID, Profiles: []profileName{}, Taken: []profileName{}, Places: []placesOut{}}
	if s.kb7Open() {
		// Without the KB7 the game profile has no KB7 row to choose from;
		// the profile it names is still answered, and saved back as it is.
		for _, p := range cfg.Profiles {
			out.Profiles = append(out.Profiles, profileName{int(p.Number), profileNameOf(cfg, p.Number)})
		}
	}

	var g *layout.Game
	switch {
	case isDefault(cfg, a.ID):
		out.ID, out.Desktop = desktopID, true
		if cfg.Desktop == nil {
			n := int(cfg.DesktopProfile())
			out.Name, out.KB7 = "Desktop", &n
			// The default profile without a file of its own: s.taken lists
			// it by this name and no file.
			out.Places = s.places(cfg, &layout.Game{Name: "Desktop"})
			return out, nil
		}
		g = cfg.Desktop
	case a.ID == "":
		out.DisplayPad = s.padShows(cfg, nil)
		out.Taken = s.taken(cfg, nil)
		out.Places = s.places(cfg, nil)
		return out, nil
	default:
		for i := range cfg.Games {
			if gameID(cfg, cfg.Games[i]) == a.ID {
				g = &cfg.Games[i]
			}
		}
		if g == nil {
			return nil, fmt.Errorf("gameProfile: no game profile %q", a.ID)
		}
	}

	out.File, out.Name, out.ShortName, out.Program = relOf(cfg.Dir, g.File), g.Name, g.ShortName, g.Program
	out.Taken = s.taken(cfg, g)
	out.Places = s.places(cfg, g)
	if !out.Desktop {
		out.DisplayPad = s.padShows(cfg, g)
	}
	if g.KB7 != nil {
		n := int(*g.KB7)
		out.KB7 = &n
	}
	if !strings.HasPrefix(a.ID, layoutPrefix) {
		data, err := store.GameData(s.d.Dir, relOf(cfg.Dir, g.File), s.kb7Open())
		if err != nil {
			return nil, fmt.Errorf("gameProfile: %w", err)
		}
		out.Version = store.Version(data)
	}
	return out, nil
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
	// Without the KB7 the game profile keeps the KB7 profile the window
	// sent back, and no layout is made for it: no file of the KB7 is
	// written while it is switched off, and a user who never had one does
	// not get one by saving a game profile.
	g := store.GameEdit{Name: a.Name, ShortName: a.ShortName, Program: a.Program, NoLayout: !s.kb7Open(), NoPad: !s.padOn()}
	if a.KB7 != nil {
		if *a.KB7 < 0 || *a.KB7 > 4 {
			return nil, fmt.Errorf("saveGameProfile: unknown profile %d", *a.KB7)
		}
		n := byte(*a.KB7)
		g.KB7 = &n
	}
	file, res, err := store.SaveGame(s.d.Dir, a.ID, a.Version, g)
	out := s.saveAnswer("saveGameProfile", gameChangedText, res, err, func(err error) map[string]any {
		// A refusal that concerns one field is shown at that field.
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
		// Files: delete its files from the disk as well; without it they
		// are kept, and New can load the game profile again.
		Files bool `json:"files"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, fmt.Errorf("deleteGameProfile: bad arguments: %w", err)
	}
	res, err := store.DeleteGame(s.d.Dir, a.ID, a.Version, store.DeleteOpts{Files: a.Files, NoLayout: !s.kb7Open(), NoPad: !s.padOn()})
	return s.saveAnswer("deleteGameProfile", gameChangedText, res, err, noRefusals), nil
}

type keptOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// keptGameProfiles answers the game profiles deleted with their files
// kept, by name, for New.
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

// loadGameProfile puts a kept game profile back. Its answer is a save's,
// with the id of the game profile's page; a name or a program that
// another game profile has now is refused as a save refuses it. Without
// the KB7 the folder is not rewritten, as for saveGameProfile.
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

// setDefaultProfile makes the game profile with the window's id the default
// profile, after checking its version as a save does. Without the KB7 the
// folder is not rewritten, as for saveGameProfile.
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

// noRefusals is a saveAnswer refusal function for calls whose refusals are
// the store's sentences, answered as they are.
func noRefusals(error) map[string]any { return nil }

// windowsOwn are the processes of Windows itself that are not under the
// Windows folder (or whose path cannot be read), and Commander's own.
var windowsOwn = map[string]bool{
	"system": true, "idle": true, "registry": true, "smss.exe": true, "csrss.exe": true,
	"wininit.exe": true, "services.exe": true, "lsass.exe": true, "svchost.exe": true,
	"dwm.exe": true, "winlogon.exe": true, "fontdrvhost.exe": true, "sihost.exe": true,
	"conhost.exe": true, "runtimebroker.exe": true,
	"commander.exe": true, "kb7screen.exe": true,
}

// windowsFolder is the Windows folder, lower case and ending in a separator;
// "" when it is not known.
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

// runningPrograms answers the programs a game can switch on: the names of
// the running processes without Windows' own and Commander's, each once,
// sorted without regard to case.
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

// mixer answers the volumes the keyboard's mixer page shows. Without audio,
// or when it cannot be read, it is not available; that is no error, as the
// window asks every second, and the same failure is logged only once.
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
