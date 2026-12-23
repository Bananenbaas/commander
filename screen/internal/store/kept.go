// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// Deleting a game profile without its files keeps them: they move into a
// folder of their own in layout.KeptFolder, at the paths they had in the
// configuration folder (backup/deleted/<id>/profiles/sc.toml,
// backup/deleted/<id>/devices/kb7/profiles/sc.toml,
// backup/deleted/<id>/devices/displaypad/profiles/sc.toml). Loading reads
// nothing there; New lists the kept game profiles and LoadKept puts one back.

// DeleteOpts says what a delete of a game profile does with its files.
type DeleteOpts struct {
	// Files: the files are deleted from the disk as well (moved to
	// backup/changed/ as a delete always did). Without it they are kept in
	// layout.KeptFolder.
	Files bool
	// NoLayout: the KB7 is switched off or was never seen. Its file stays
	// where it is, as a file that no game profile uses, and the folder is
	// not rewritten into settings per game profile.
	NoLayout bool
	// NoPad: the DisplayPad is switched off. Its file stays where it is.
	NoPad bool
}

// Kept is one kept game profile: ID is its folder in layout.KeptFolder,
// Name the name of its game file.
type Kept struct {
	ID   string
	Name string
}

// gameFiles are the files of one game profile that a delete moves, relative
// to the folder with slashes: its game file, its KB7 file ("" when it goes
// along with nothing) and its DisplayPad file ("" likewise).
type gameFiles struct {
	game, kb7, pad string
}

// filesOf works out the files of game profile g (its game file rel) in view
// v that a delete moves, after the writes that come first: its KB7 file
// unless o.NoLayout or the folder is not kept per game profile, and its
// DisplayPad file unless o.NoPad. Files that are not there are left out.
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
	return f, nil
}

// removeGame deletes the files of a game profile, after the writes that
// come first are on the disk. With o.Files they go to backup/changed/: the
// game file only when it is hand-written (gameBackup) or always (!gameBackup),
// its KB7 file and its DisplayPad file always. Without it they move into a
// new folder of layout.KeptFolder.
func removeGame(abs string, f gameFiles, o DeleteOpts, gameBackup bool, res *Result) error {
	w := newSaveWriter(abs)
	if !o.Files {
		return keepFiles(w, f, res)
	}
	// The game file first, so the game profile is gone; then its other
	// files, which are then ones that no game profile uses.
	if gameBackup {
		b, err := w.backup(f.game, gameLossless)
		if err != nil {
			return err
		}
		if b != "" {
			res.Backups = append(res.Backups, b)
		}
		if err := os.Remove(w.abs(f.game)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		res.Written = true
	} else if err := moveToBackup(w, f.game, res); err != nil {
		return err
	}
	for _, rel := range []string{f.kb7, f.pad} {
		if rel == "" {
			continue
		}
		if err := moveToBackup(w, rel, res); err != nil {
			return err
		}
	}
	return nil
}

// keepFiles moves the files f into a new folder of layout.KeptFolder,
// named after the game file (sc, then sc-2, sc-3 when that is taken), so
// two kept game profiles never share one. The other files are copied there
// first; then the game file is moved in one rename, which takes the game
// profile out of the folder and makes the kept one; then the other files
// are removed. A delete that stops half way leaves a folder that loads: a
// kept folder without its game file is not listed, and the copies left in
// place are files that no game profile uses.
func keepFiles(w *writer, f gameFiles, res *Result) error {
	id, err := newKeptID(w.dir, f.game)
	if err != nil {
		return err
	}
	into := layout.KeptFolder + "/" + id + "/"
	for _, rel := range []string{f.kb7, f.pad} {
		if rel == "" {
			continue
		}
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
	for _, rel := range []string{f.kb7, f.pad} {
		if rel == "" {
			continue
		}
		if err := os.Remove(w.abs(rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		appdata.Detailf("configuration folder: moved %s to %s", rel, into+rel)
	}
	return nil
}

// newKeptID is the name of a new folder in layout.KeptFolder for the game
// file rel: its name without .toml in lower case, numbered when a folder
// of that name is there.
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

// validKeptID reports whether id can name a folder of layout.KeptFolder:
// what newKeptID makes, never a path.
func validKeptID(id string) bool {
	return id != "" && !strings.HasPrefix(id, ".") && slug(id) == id
}

// keptGame finds the game file of the kept game profile id: the one file
// of backup/deleted/<id>/profiles/. ok is false when there is none, or more
// than one.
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

// ListKept lists the kept game profiles of dir by name, without regard to
// case; none when there is no layout.KeptFolder. A kept folder whose game
// file cannot be read as a game file is left out. Nothing is written.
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
		_, data, ok, err := keptGame(abs, e.Name())
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		gf, err := layout.DecodeGameFile(data)
		if err != nil || strings.TrimSpace(gf.Name) == "" {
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

// LoadKept puts the kept game profile id back as a game profile with its
// files, and returns its game file afterward. noLayout says, as for a
// save, that the KB7 is switched off or was never seen: then the folder is
// not rewritten into settings per game profile, and a game profile on the
// KB7 without a KB7 file of its own gets none. Every file the kept folder
// holds goes back, the DisplayPad's also while the DisplayPad is switched
// off: it is put back as it was, and no file of devices/displaypad/ that is there
// changes.
//
// Its files go back under the name they had, or under a new one (as a new
// game profile gets) when a file of that name is in profiles/, or in
// devices/kb7/profiles/ or devices/displaypad/profiles/ while the kept folder
// holds such a file too; profiles/desktop.toml is never given back. On the KB7
// it gets the profile it had when that is free, else the lowest free one, else
// it is not on the KB7 (in a folder whose layouts are still in its root: the
// profile it had when that is free, else none). A name or a program that
// another game profile has now is refused as a save refuses it. The KB7 file
// and the DisplayPad file are written first and the game file after them, then
// the kept folder goes; nothing is written unless the folder with every file
// loads.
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

	// The name its files get.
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
		return keptPad == "" || !there(layout.PadProfilesFolder+"/"+strings.ToLower(s)+".toml")
	}
	if !free(stem) {
		taken := map[string]bool{"desktop": true}
		if err := takenFiles(v.abs, taken); err != nil {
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

	// Its place on the KB7.
	changedGame := false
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
		// On the KB7 without a KB7 file: a copy of the default profile's,
		// as a save gives.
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
	// The files of the KB7 and the DisplayPad first: should the load stop
	// before the game file, they are files that no game profile uses.
	w := newSaveWriter(v.abs)
	for _, wr := range append(padWrite, writes...) {
		if wr.Rel == rel && !changedGame {
			// The game file as it was: moved back in one rename.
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
		if err := w.put(wr.Rel, wr.Data); err != nil {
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

// fileThere reports whether the file rel (slashes) of abs is there.
func fileThere(abs, rel string) bool {
	fi, err := os.Stat(filepath.Join(abs, filepath.FromSlash(rel)))
	return err == nil && !fi.IsDir()
}

// existsFold reports whether the folder of rel holds a file whose name is
// rel's in other letters, as a folder on Windows would find it.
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
