// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func Migration(cfg *layout.Config, files map[string]*layout.File) ([]Write, error) {
	var programs []layout.Profile
	for _, p := range cfg.Profiles {
		if p.SwitchWhenRunning != "" {
			programs = append(programs, p)
		}
	}
	if len(programs) == 0 {
		return nil, nil
	}
	sort.SliceStable(programs, func(i, j int) bool { return programs[i].Number < programs[j].Number })

	slugs := map[string]bool{"desktop": true}
	gamesDir := paths.Path(cfg.Dir, paths.Profiles)
	used := map[string]bool{"desktop": true}
	for _, g := range cfg.Games {
		if filepath.Dir(g.File) == gamesDir {
			slugs[strings.ToLower(strings.TrimSuffix(filepath.Base(g.File), filepath.Ext(g.File)))] = true
			used[strings.ToLower(g.Name)] = true
		}
	}
	if cfg.Desktop != nil {
		slugs[stemOf(cfg.Desktop.File)] = true
		used[strings.ToLower(cfg.Desktop.Name)] = true
	}
	if err := takenByDefault(cfg.Dir, slugs); err != nil {
		return nil, err
	}
	taken := maps.Clone(slugs)
	if err := takenFiles(cfg.Dir, taken); err != nil {
		return nil, err
	}

	var writes []Write
	if cfg.Desktop == nil {
		data, err := (&layout.GameFile{Name: "Desktop", Devices: map[string]any{"kb7": int64(cfg.DesktopProfile())}}).Encode()
		if err != nil {
			return nil, err
		}
		writes = append(writes, Write{Rel: paths.DesktopFile, Data: data})
	}
	for _, p := range programs {
		rel, err := filepath.Rel(cfg.Dir, p.File)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		given, ok := files[rel]
		if !ok {
			return nil, fmt.Errorf("migration: no file given for %s", rel)
		}
		f := *given
		f.SwitchWhenRunning = ""
		data, err := f.Encode()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		writes = append(writes, Write{Rel: rel, Data: data})

		slug := stemOf(p.File)
		hasDevice := fileThere(cfg.Dir, layout.PadProfilesFolder+"/"+slug+".toml") ||
			fileThere(cfg.Dir, layout.EverestProfilesFolder+"/"+slug+".toml") ||
			slices.ContainsFunc(unitProfiles(cfg.Dir), func(folder string) bool { return fileThere(cfg.Dir, folder+"/"+slug+".toml") })
		if slugs[slug] || !hasDevice {
			slug = unique(programSlug(p.SwitchWhenRunning), "-", taken)
		}
		slugs[slug] = true
		name := unique(programName(p.SwitchWhenRunning), " ", used)
		g := &layout.GameFile{Name: name, Program: p.SwitchWhenRunning, Devices: map[string]any{"kb7": int64(p.Number)}}
		if data, err = g.Encode(); err != nil {
			return nil, err
		}
		writes = append(writes, Write{Rel: paths.Profiles + "/" + slug + ".toml", Data: data})
	}
	return writes, nil
}

func unique(s, sep string, taken map[string]bool) string {
	out := s
	for n := 2; taken[strings.ToLower(out)]; n++ {
		out = fmt.Sprintf("%s%s%d", s, sep, n)
	}
	taken[strings.ToLower(out)] = true
	return out
}

func programBase(program string) string {
	if i := strings.LastIndexAny(program, `/\`); i >= 0 {
		program = program[i+1:]
	}
	if strings.HasSuffix(strings.ToLower(program), ".exe") {
		program = program[:len(program)-len(".exe")]
	}
	return program
}

func programSlug(program string) string { return slug(programBase(program)) }

func slug(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.ToLower(s))
	if s == "" {
		return "game"
	}
	return s
}

func programName(program string) string {
	if n := programBase(program); n != "" {
		return n
	}
	return "Game"
}
