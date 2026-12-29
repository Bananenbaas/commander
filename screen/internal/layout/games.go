// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

type Game struct {
	Name      string
	ShortName string
	File      string
	Program   string
	KB7       *byte
	Order     int
}

func KeyboardName(g *Game) string {
	if g == nil {
		return ""
	}
	if g.ShortName != "" {
		return g.ShortName
	}
	return FitName(g.Name)
}

func FitName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 0x20 && r <= 0x7e {
			b.WriteRune(r)
		}
	}
	n := strings.TrimSpace(b.String())
	if len(n) > proto.MaxNameLen {
		n = strings.TrimSpace(n[:proto.MaxNameLen])
	}
	return n
}

func IsDesktopFile(file string) bool {
	return strings.EqualFold(filepath.Base(file), desktopGameFile) && filepath.Base(filepath.Dir(file)) == paths.Profiles
}

const KeptFolder = paths.Deleted

const MaxGameOrder = 1 << 30

const desktopGameFile = "desktop.toml"

type rawGame struct {
	Name      string         `toml:"name"`
	ShortName *string        `toml:"short_name"`
	Program   *string        `toml:"program"`
	Order     int64          `toml:"order"`
	Devices   map[string]any `toml:"devices"`
}

func programKey(s string) string {
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(s), ".exe")
}

func loadGames(dir string, profiles []Profile, files map[string][]byte) (games []Game, desktop *Game, err error) {
	gdir := paths.Path(dir, paths.Profiles)
	var names []string
	if fi, serr := os.Stat(gdir); serr == nil && fi.IsDir() {
		entries, err := os.ReadDir(gdir)
		if err != nil {
			return nil, nil, err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
				if b, ok := files[paths.Profiles+"/"+e.Name()]; ok && b == nil {
					continue
				}
				names = append(names, e.Name())
			}
		}
		sort.Slice(names, func(i, j int) bool {
			a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
			if a != b {
				return a < b
			}
			return names[i] < names[j]
		})
	} else if serr != nil && !os.IsNotExist(serr) {
		return nil, nil, serr
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for rel, b := range files {
		if n, ok := strings.CutPrefix(rel, paths.Profiles+"/"); ok && b != nil && !strings.Contains(n, "/") && strings.EqualFold(filepath.Ext(n), ".toml") && !have[n] {
			names = append(names, n)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
		if a != b {
			return a < b
		}
		return names[i] < names[j]
	})

	choice, err := loadDefaultChoice(dir, files)
	if err != nil {
		return nil, nil, err
	}
	type loaded struct {
		label   string
		fn      string
		g       *Game
		desktop bool
	}
	var all []loaded
	byFile := map[string]*Game{}
	desktopLabel := ""
	for _, fn := range names {
		label := paths.Profiles + "/" + fn
		data, err := fileBytes(dir, label, files)
		if err != nil {
			return nil, nil, err
		}
		isDesktop := strings.EqualFold(fn, desktopGameFile)
		g, err := loadGame(filepath.Join(gdir, fn), label, data, isDesktop)
		if err != nil {
			return nil, nil, err
		}
		byFile[label] = g
		if isDesktop {
			if desktopLabel != "" {
				return nil, nil, fmt.Errorf("%s and %s are both the desktop game; keep one", desktopLabel, label)
			}
			desktopLabel = label
		}
		all = append(all, loaded{label: label, fn: fn, g: g, desktop: isDesktop})
	}
	if err := finishMoving(dir, files, byFile); err != nil {
		return nil, nil, err
	}
	def := -1
	if choice != "" {
		for i, l := range all {
			if strings.EqualFold(l.fn, choice) && l.g.KB7 != nil {
				def = i
			}
		}
	}
	if def < 0 {
		for i, l := range all {
			if l.desktop {
				def = i
			}
		}
	}
	if def >= 0 {
		if all[def].g.KB7 == nil {
			return nil, nil, fmt.Errorf("%s: kb7 is required in [devices]", all[def].label)
		}
		all[def].g.Program = ""
	}

	byProgram := map[string]string{}
	byName := map[string]string{}
	for i, l := range all {
		label, g := l.label, l.g
		if prev, ok := byName[strings.ToLower(g.Name)]; ok {
			return nil, nil, fmt.Errorf("%s and %s both use the name %q", prev, label, g.Name)
		}
		byName[strings.ToLower(g.Name)] = label
		if i == def {
			desktop = g
			continue
		}
		if g.Program != "" {
			if prev, ok := byProgram[programKey(g.Program)]; ok {
				return nil, nil, fmt.Errorf("%s and %s both name the program %q", prev, label, g.Program)
			}
			byProgram[programKey(g.Program)] = label
		}
		games = append(games, *g)
	}
	sort.SliceStable(games, func(i, j int) bool { return games[i].Order < games[j].Order })

	var fromLayouts []Profile
	for _, p := range profiles {
		if p.SwitchWhenRunning == "" {
			continue
		}
		layoutFile := filepath.Base(p.File)
		if prev, ok := byProgram[programKey(p.SwitchWhenRunning)]; ok {
			return nil, nil, fmt.Errorf("%s: switch_when_running %q is also the program of %s; remove one of them", layoutFile, p.SwitchWhenRunning, prev)
		}
		if prev, ok := byName[strings.ToLower(p.SwitchWhenRunning)]; ok {
			return nil, nil, fmt.Errorf("%s: switch_when_running %q is also the name of %s; rename the game", layoutFile, p.SwitchWhenRunning, prev)
		}
		fromLayouts = append(fromLayouts, p)
	}
	sort.SliceStable(fromLayouts, func(i, j int) bool { return fromLayouts[i].Number < fromLayouts[j].Number })
	for _, p := range fromLayouts {
		n := p.Number
		games = append(games, Game{Name: p.SwitchWhenRunning, File: p.File, Program: p.SwitchWhenRunning, KB7: &n})
	}
	return games, desktop, nil
}

func loadGame(path, label string, data []byte, isDesktop bool) (*Game, error) {
	var raw rawGame
	md, err := toml.Decode(string(data), &raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("%s: unknown key(s): %s", label, strings.Join(keys, ", "))
	}
	if raw.Order < 0 || raw.Order > MaxGameOrder {
		return nil, fmt.Errorf("%s: order must be 0 to %d, got %d", label, MaxGameOrder, raw.Order)
	}
	g := &Game{Name: raw.Name, File: path, Order: int(raw.Order)}
	if raw.ShortName != nil && *raw.ShortName != "" {
		if err := proto.CheckName(*raw.ShortName); err != nil {
			return nil, fmt.Errorf("%s: short_name: %w", label, err)
		}
		g.ShortName = *raw.ShortName
	}
	if v, ok := raw.Devices["kb7"]; ok {
		n, isInt := v.(int64)
		if !isInt || n < 0 || n > maxProfile {
			return nil, fmt.Errorf("%s: kb7 must be 0 to %d, got %v", label, maxProfile, v)
		}
		b := byte(n)
		g.KB7 = &b
	}
	if isDesktop && g.Name == "" {
		g.Name = "Desktop"
	}
	if g.Name == "" {
		return nil, fmt.Errorf("%s: name is required", label)
	}
	if raw.Program != nil {
		g.Program = *raw.Program
	}
	return g, nil
}

func (g *Game) IsIn(data []byte, isDefault bool) bool {
	now, err := loadGame(g.File, g.File, data, IsDesktopFile(g.File))
	if err != nil {
		return false
	}
	isSame := now.Name == g.Name && now.ShortName == g.ShortName && (isDefault || now.Program == g.Program) && (now.KB7 == nil) == (g.KB7 == nil)
	return isSame && (g.KB7 == nil || *now.KB7 == *g.KB7)
}

func StartOrder(prev []string, running map[string]bool, games []Game) []string {
	was := map[string]bool{}
	for _, p := range prev {
		was[p] = true
	}
	var order []string
	for _, g := range games {
		if g.Program != "" && running[g.Program] && !was[g.Program] {
			order = append(order, g.Program)
		}
	}
	for _, p := range prev {
		if running[p] {
			order = append(order, p)
		}
	}
	return order
}

func (c *Config) Choose(order []string) (profile byte, g *Game) {
	for _, p := range order {
		if p == "" {
			continue
		}
		for i := range c.Games {
			if c.Games[i].Program != p {
				continue
			}
			if c.Games[i].KB7 != nil {
				return *c.Games[i].KB7, &c.Games[i]
			}
			return c.DesktopProfile(), &c.Games[i]
		}
	}
	return c.DesktopProfile(), nil
}
