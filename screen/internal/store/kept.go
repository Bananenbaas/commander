// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/gameswitch"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type DeleteOpts struct {
	Files     bool
	NoLayout  bool
	NoPad     bool
	NoEverest bool
}

type Kept struct {
	ID   string
	Name string
}

type gameFiles struct {
	game, kb7, pad, everest string
	units                   []string
}

func (f gameFiles) ofDevices() []string {
	list := append([]string{f.kb7, f.pad, f.everest}, f.units...)
	return slices.DeleteFunc(list, func(rel string) bool { return rel == "" })
}

func filesOf(v *view, rel string, g *layout.Game, o DeleteOpts) (gameFiles, error) {
	f := gameFiles{game: rel}
	if !o.NoLayout && !v.cfg.Legacy {
		kb7rel := layout.KB7FileOf(&layout.Game{File: filepath.Join(v.abs, filepath.FromSlash(rel))})
		if _, err := v.read(kb7rel); err == nil {
			f.kb7 = kb7rel
		} else if !errors.Is(err, fs.ErrNotExist) {
			return f, err
		}
	}
	if !o.NoEverest {
		rel := layout.EverestFileOf(g)
		if rel != layout.EverestFileOf(v.cfg.Desktop) {
			if _, err := v.read(rel); err == nil {
				f.everest = rel
			} else if !errors.Is(err, fs.ErrNotExist) {
				return f, err
			}
		}
	}
	if !o.NoPad {
		name := layout.PadFileOf(g)
		if !strings.EqualFold(name, layout.PadFileOf(v.cfg.Desktop)) {
			entries, err := os.ReadDir(filepath.Join(v.abs, layout.PadProfilesFolder))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return f, err
			}
			for _, e := range entries {
				if !e.IsDir() && strings.EqualFold(e.Name(), name) {
					f.pad = layout.PadProfilesFolder + "/" + e.Name()
				}
			}
		}
	}
	units, err := v.unitFilesOf(g)
	f.units = units
	return f, err
}

func removeGame(abs string, f gameFiles, o DeleteOpts, res *Result) error {
	w := newSaveWriter(abs)
	if !o.Files {
		return keepFiles(w, f, res)
	}
	for _, rel := range append([]string{f.game}, f.ofDevices()...) {
		if err := moveInto(w, rel, &res.Moved, res); err != nil {
			return err
		}
	}
	return nil
}

func keepFiles(w *writer, f gameFiles, res *Result) error {
	id, err := newKeptID(w.dir, f.game)
	if err != nil {
		return err
	}
	into := layout.KeptFolder + "/" + id + "/"
	for _, rel := range append(f.ofDevices(), descriptionsOf(f.units)...) {
		data, err := os.ReadFile(w.abs(rel))
		if err != nil {
			return err
		}
		if err := w.put(into+rel, data); err != nil {
			return err
		}
		res.Written = true
	}
	if err := os.MkdirAll(filepath.Dir(w.abs(into+f.game)), 0o755); err != nil {
		return err
	}
	if err := w.rename(w.abs(f.game), w.abs(into+f.game)); err != nil {
		return err
	}
	res.Written = true
	appdata.Detailf("configuration folder: moved %s to %s", f.game, into+f.game)
	for _, rel := range f.ofDevices() {
		if err := os.Remove(w.abs(rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		appdata.Detailf("configuration folder: moved %s to %s", rel, into+rel)
	}
	return nil
}

func newKeptID(abs, rel string) (string, error) {
	taken := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(abs, layout.KeptFolder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	for _, e := range entries {
		taken[strings.ToLower(e.Name())] = true
	}
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(filepath.FromSlash(rel)), filepath.Ext(rel)))
	return unique(slug(base), "-", taken), nil
}

func validKeptID(id string) bool {
	return id != "" && !strings.HasPrefix(id, ".") && slug(id) == id
}

func keptGame(abs, id string) (rel string, data []byte, ok bool, err error) {
	dir := filepath.Join(abs, layout.KeptFolder, id, paths.Profiles)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
			continue
		}
		if rel != "" {
			return "", nil, false, nil
		}
		rel = paths.Profiles + "/" + e.Name()
	}
	if rel == "" {
		return "", nil, false, nil
	}
	data, err = os.ReadFile(filepath.Join(dir, filepath.Base(filepath.FromSlash(rel))))
	if err != nil {
		return "", nil, false, err
	}
	return rel, data, true, nil
}

func nameKeptDesktop(rel string, gf *layout.GameFile) bool {
	if gf.Name != "" || !layout.IsDesktopFile(rel) {
		return false
	}
	gf.Name = gameswitch.DesktopName(nil)
	return true
}

func ListKept(dir string) ([]Kept, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(abs, layout.KeptFolder))
	if errors.Is(err, fs.ErrNotExist) {
		return []Kept{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Kept{}
	for _, e := range entries {
		if !e.IsDir() || !validKeptID(e.Name()) {
			continue
		}
		rel, data, ok, err := keptGame(abs, e.Name())
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		gf, err := layout.DecodeGameFile(data)
		if err != nil {
			continue
		}
		nameKeptDesktop(rel, gf)
		if strings.TrimSpace(gf.Name) == "" {
			continue
		}
		out = append(out, Kept{ID: e.Name(), Name: gf.Name})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func LoadKept(dir, id string, noLayout bool) (file string, r Result, err error) {
	if !validKeptID(id) {
		return "", Result{}, fmt.Errorf("store: no kept game profile %q", id)
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	v, err := openView(dir, viewOpts{rewrite: !noLayout, pin: true})
	if err != nil {
		return "", Result{}, err
	}
	keptRel, data, ok, err := keptGame(v.abs, id)
	if err != nil {
		return "", Result{}, err
	}
	if !ok {
		return "", Result{}, fmt.Errorf("store: no kept game profile %q", id)
	}
	gf, err := layout.DecodeGameFile(data)
	if err != nil {
		return "", Result{}, otherFile(fmt.Errorf("%s/%s/%s: %w", layout.KeptFolder, id, keptRel, err))
	}
	if gf.Devices == nil {
		gf.Devices = map[string]any{}
	}
	stem := strings.TrimSuffix(filepath.Base(keptRel), filepath.Ext(keptRel))
	from := layout.KeptFolder + "/" + id + "/"
	keptKB7 := layout.KB7FileOf(&layout.Game{File: filepath.Join(v.abs, filepath.FromSlash(keptRel))})
	hasKB7 := fileThere(v.abs, from+keptKB7)
	keptLight := layout.EverestFileOf(&layout.Game{File: keptRel})
	hasLight := fileThere(v.abs, from+keptLight)
	lights, err := keptLights(v.abs, from, &layout.Game{File: keptRel})
	if err != nil {
		return "", Result{}, err
	}
	keptPad := ""
	if entries, err := os.ReadDir(filepath.Join(v.abs, filepath.FromSlash(from+layout.PadProfilesFolder))); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
				keptPad = layout.PadProfilesFolder + "/" + e.Name()
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", Result{}, err
	}
	if hasKB7 && v.cfg.Legacy {
		return "", Result{}, errors.New("store: a kept game profile with a KB7 file is loaded once the folder is kept per game profile")
	}

	there := func(rel string) bool {
		if b, ok := v.files(nil)[rel]; ok {
			return b != nil
		}
		return fileThere(v.abs, rel) || existsFold(v.abs, rel)
	}
	free := func(s string) bool {
		if strings.EqualFold(s, "desktop") || there(paths.Profiles+"/"+s+".toml") {
			return false
		}
		if hasKB7 && there(layout.KB7ProfilesFolder+"/"+strings.ToLower(s)+".toml") {
			return false
		}
		if hasLight && there(layout.EverestProfilesFolder+"/"+strings.ToLower(s)+".toml") {
			return false
		}
		if slices.ContainsFunc(keptFolders(lights), func(folder string) bool { return there(folder + "/" + strings.ToLower(s) + ".toml") }) {
			return false
		}
		return keptPad == "" || !there(layout.PadProfilesFolder+"/"+strings.ToLower(s)+".toml")
	}
	if !free(stem) {
		taken := map[string]bool{"desktop": true}
		if err := takenFiles(v.abs, taken, keptFolders(lights)...); err != nil {
			return "", Result{}, err
		}
		for rel, b := range v.files(nil) {
			if b != nil {
				taken[strings.ToLower(strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)))] = true
			}
		}
		stem = unique(slug(stem), "-", taken)
	}
	rel := paths.Profiles + "/" + stem + ".toml"
	game := &layout.Game{File: filepath.Join(v.abs, filepath.FromSlash(rel))}

	changedGame := nameKeptDesktop(keptRel, gf)
	if val, ok := gf.Devices["kb7"]; ok {
		slot, isInt := val.(int64)
		taken := !isInt || slot < 0 || slot > 4 || owner(v.cfg, byte(slot)) != nil ||
			(v.cfg.Desktop == nil && v.cfg.DesktopProfile() == byte(slot))
		if taken {
			delete(gf.Devices, "kb7")
			if n, ok := v.freeSlot(); ok && !v.cfg.Legacy {
				gf.Devices["kb7"] = int64(n)
			}
			changedGame = true
		}
	}
	gameData := data
	if changedGame {
		if gameData, err = gf.Encode(); err != nil {
			return "", Result{}, err
		}
	}

	var writes []Write
	if hasKB7 {
		b, err := os.ReadFile(filepath.Join(v.abs, filepath.FromSlash(from+keptKB7)))
		if err != nil {
			return "", Result{}, err
		}
		writes = append(writes, Write{Rel: layout.KB7FileOf(game), Data: b})
	} else if _, on := gf.Devices["kb7"]; on && !noLayout && !v.cfg.Legacy {
		kb7rel := layout.KB7FileOf(game)
		if _, err := v.read(kb7rel); errors.Is(err, fs.ErrNotExist) {
			b, err := (&layout.ProfileFile{}).Encode()
			if err != nil {
				return "", Result{}, err
			}
			if b, err = v.defaultKB7(b); err != nil {
				return "", Result{}, err
			}
			writes = append(writes, Write{Rel: kb7rel, Data: b})
		} else if err != nil {
			return "", Result{}, err
		}
	}
	if hasLight {
		b, err := os.ReadFile(filepath.Join(v.abs, filepath.FromSlash(from+keptLight)))
		if err != nil {
			return "", Result{}, err
		}
		if _, err := layout.DecodeEverestFile(b); err != nil {
			return "", Result{}, otherFile(err)
		}
		writes = append(writes, Write{Rel: layout.EverestFileOf(game), Data: b})
	}
	writes = append(writes, keptWrites(v.abs, lights, game)...)
	var padWrite []Write
	if keptPad != "" {
		b, err := os.ReadFile(filepath.Join(v.abs, filepath.FromSlash(from+keptPad)))
		if err != nil {
			return "", Result{}, err
		}
		padWrite = []Write{{Rel: layout.PadProfilesFolder + "/" + layout.PadFileOf(game), Data: b}}
	}
	writes = append(writes, Write{Rel: rel, Data: gameData})

	all := v.files(writes)
	cfg, err := layout.LoadWith(v.abs, all)
	if err != nil {
		return "", Result{}, gameRefusal(err, rel, v.cfg)
	}
	if _, err := layout.LoadPad(v.abs, v.files(append(padWrite, writes...))); err != nil {
		return "", Result{}, otherFile(err)
	}

	res := Result{Change: max(Reload, v.change(), changeOf(v.cfg, cfg, true))}
	if err := v.commit(nil, &res); err != nil {
		return "", res, err
	}
	w := newSaveWriter(v.abs)
	writes = append(padWrite, writes...)
	for _, wr := range writes {
		if err := w.unchanged(wr.Rel, had(nil)); err != nil {
			return "", res, err
		}
	}
	for _, wr := range writes {
		if wr.Rel == rel && !changedGame {
			if err := os.MkdirAll(filepath.Dir(w.abs(rel)), 0o755); err != nil {
				return "", res, err
			}
			if err := w.rename(w.abs(from+keptRel), w.abs(rel)); err != nil {
				return "", res, err
			}
			res.Written = true
			appdata.Detailf("configuration folder: moved %s to %s", from+keptRel, rel)
			continue
		}
		if err := w.replace(wr.Rel, wr.Data, time.Time{}, had(nil)); err != nil {
			return "", res, err
		}
		res.Written = true
	}
	if err := os.RemoveAll(w.abs(layout.KeptFolder + "/" + id)); err != nil {
		return rel, res, err
	}
	res.Version = Version(gameData)
	return rel, res, nil
}

func fileThere(abs, rel string) bool {
	fi, err := os.Stat(filepath.Join(abs, filepath.FromSlash(rel)))
	return err == nil && !fi.IsDir()
}

func existsFold(abs, rel string) bool {
	dir, name := filepath.Split(filepath.Join(abs, filepath.FromSlash(rel)))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), name) {
			return true
		}
	}
	return false
}
