// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

func hasProfilesFolder(dir string, files map[string][]byte) (bool, error) {
	for rel, b := range files {
		if b != nil && IsProfileFile(rel) {
			return true, nil
		}
	}
	fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(KB7ProfilesFolder)))
	switch {
	case err == nil:
		return fi.IsDir(), nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	}
	return false, err
}

func Leftovers(dir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(LeftoversFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if n := strings.TrimSpace(line); n == filepath.Base(n) && IsRootLayout(n) {
			out = append(out, n)
		}
	}
	return out, nil
}

func checkLeftovers(dir string, names []string, files map[string][]byte) error {
	if len(names) == 0 {
		return nil
	}
	left := map[string]bool{}
	if _, ok := files[LeftoversFile]; !ok {
		list, err := Leftovers(dir)
		if err != nil {
			return err
		}
		for _, n := range list {
			left[n] = true
		}
	}
	for _, n := range names {
		if !left[n] {
			return fmt.Errorf("%s: the KB7's buttons and lighting are kept in %s/ now, one file per game profile; a layout in the folder itself is not read, move it out of the folder", n, KB7ProfilesFolder)
		}
	}
	return nil
}

func loadProfiles(dir string, games []Game, desktop *Game, files map[string][]byte) ([]Profile, error) {
	pdir := filepath.Join(dir, filepath.FromSlash(KB7ProfilesFolder))
	names := map[string]bool{}
	entries, err := os.ReadDir(pdir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
			names[e.Name()] = true
		}
	}
	for rel, b := range files {
		if !IsProfileFile(rel) || !strings.EqualFold(filepath.Ext(rel), ".toml") {
			continue
		}
		n := strings.TrimPrefix(rel, KB7ProfilesFolder+"/")
		if b == nil {
			delete(names, n)
		} else {
			names[n] = true
		}
	}

	type user struct {
		g     *Game
		label string
	}
	on := map[string]user{}
	slots := map[byte]string{}
	var order []user
	all := []*Game{}
	if desktop != nil {
		all = append(all, desktop)
	}
	for i := range games {
		all = append(all, &games[i])
	}
	for _, g := range all {
		if g.KB7 == nil {
			continue
		}
		label := paths.Profiles + "/" + filepath.Base(g.File)
		if prev, ok := slots[*g.KB7]; ok {
			return nil, fmt.Errorf("%s and %s are both on KB7 profile %d; a KB7 profile belongs to one game profile", prev, label, *g.KB7)
		}
		slots[*g.KB7] = label
		u := user{g: g, label: label}
		on[strings.TrimPrefix(KB7FileOf(g), KB7ProfilesFolder+"/")] = u
		order = append(order, u)
	}

	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	byName := map[string]*Profile{}
	for _, n := range sorted {
		key := strings.ToLower(n)
		label := KB7ProfilesFolder + "/" + n
		if _, dup := byName[key]; dup {
			return nil, fmt.Errorf("%s: another file has the same name in other letters", label)
		}
		data, err := fileBytes(dir, label, files)
		if err != nil {
			return nil, err
		}
		var number byte
		if u, ok := on[key]; ok {
			number = *u.g.KB7
		}
		p, err := loadFile(dir, filepath.Join(pdir, n), label, data, &number)
		if err != nil {
			return nil, err
		}
		byName[key] = p
	}

	var out []Profile
	for _, u := range order {
		p, ok := byName[strings.TrimPrefix(KB7FileOf(u.g), KB7ProfilesFolder+"/")]
		if !ok {
			continue
		}
		p.Name = KeyboardName(u.g)
		out = append(out, *p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out, nil
}
