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

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// A view is the configuration folder as a save sees it: the folder on disk,
// with the writes that must come before the save's own. Those are the older
// migration of switch_when_running (or the pin of Desktop), and the rewrite
// of a folder whose layouts are in its root into the KB7's settings per game
// profile (layout.KB7ProfilesFolder), which the first save of a game profile
// or a KB7 profile from the window makes.
type view struct {
	abs  string
	disk *layout.Config // the folder on disk
	cfg  *layout.Config // the folder after the writes that come first
	rw   *rewrite       // nil: nothing comes first
}

// viewOpts says what a save may write before its own writes.
type viewOpts struct {
	// rewrite: the folder is rewritten into settings per game profile when
	// it is not in that form yet. Without it only the older migration runs.
	rewrite bool
	// pin: a folder without profiles/desktop.toml gets one, at the profile
	// Desktop has now, so that the save cannot move Desktop.
	pin bool
}

// openView loads the folder and works out what comes first. A folder that
// does not load is refused with the sentence that names the file.
func openView(dir string, o viewOpts) (*view, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	disk, err := layout.Load(abs)
	if err != nil {
		return nil, otherFile(err)
	}
	v := &view{abs: abs, disk: disk, cfg: disk}
	if v.rw, err = planRewrite(abs, disk, o); err != nil {
		return nil, err
	}
	if v.rw != nil {
		if v.cfg, err = layout.LoadWith(abs, v.rw.files()); err != nil {
			return nil, fmt.Errorf("store: the rewritten folder does not load: %w", err)
		}
		v.rw.change = changeOf(disk, v.cfg, v.rw.changesGames())
	}
	return v, nil
}

// Load is the folder as the window shows it while the KB7 is in use: the
// folder on disk after the rewrite into settings per game profile that its
// first save will make. Nothing is written.
func Load(dir string) (*layout.Config, error) {
	v, err := openView(dir, viewOpts{rewrite: true})
	if err != nil {
		return nil, err
	}
	return v.cfg, nil
}

// GameData returns the bytes of the game file rel (such as "profiles/sc.toml")
// as a save sees them: after the rewrite when rewrite is set (the KB7 is in
// use), else on disk. Their Version is the base SaveGame and DeleteGame
// check.
func GameData(dir, rel string, rewrite bool) ([]byte, error) {
	v, err := openView(dir, viewOpts{rewrite: rewrite})
	if err != nil {
		return nil, err
	}
	return v.read(rel)
}

// migrated reports whether the older migration of switch_when_running comes
// first.
func (v *view) migrated() bool { return v.rw != nil && v.rw.migrated }

// change is what the devices need after the writes that come first.
func (v *view) change() Change {
	if v.rw == nil {
		return NoChange
	}
	return v.rw.change
}

// files is the folder after the writes that come first and then writes, as
// layout.LoadWith takes it.
func (v *view) files(writes []Write) map[string][]byte {
	m := map[string][]byte{}
	if v.rw != nil {
		m = v.rw.files()
	}
	for _, w := range writes {
		m[w.Rel] = w.Data
	}
	return m
}

// read returns the bytes of rel after the writes that come first.
func (v *view) read(rel string) ([]byte, error) {
	if v.rw != nil {
		if b, ok := v.rw.files()[rel]; ok {
			if b == nil {
				return nil, fs.ErrNotExist
			}
			return b, nil
		}
	}
	return os.ReadFile(filepath.Join(v.abs, filepath.FromSlash(rel)))
}

// commit writes what comes first, then writes in order. A Write without
// Data moves its file to backup/changed/ (always, also when it is in
// Commander's form) and removes it.
func (v *view) commit(writes []Write, res *Result) error {
	if v.rw != nil {
		res.Migrated = res.Migrated || v.rw.migrated
		if err := v.rw.commit(v.abs, res); err != nil {
			return err
		}
	}
	return commit(v.abs, writes, res)
}

// owner is the game profile on KB7 profile slot after the writes that come
// first: Desktop, or the first game in the sidebar's order; nil when none.
func owner(cfg *layout.Config, slot byte) *layout.Game {
	if cfg.Desktop != nil && cfg.Desktop.KB7 != nil && *cfg.Desktop.KB7 == slot {
		return cfg.Desktop
	}
	for i := range cfg.Games {
		if g := &cfg.Games[i]; g.KB7 != nil && *g.KB7 == slot {
			return g
		}
	}
	return nil
}

// kb7File is the KB7 file of slot after the writes that come first: in a
// folder kept per game profile the file of the game profile on it, else the
// layout in the folder's root.
func (v *view) kb7File(slot byte) (*layoutFile, error) {
	if v.cfg.Legacy {
		layouts, err := readLayouts(v.abs)
		if err != nil {
			return nil, err
		}
		return pickLayout(v.abs, layouts, slot)
	}
	if p := profileOf(v.cfg, slot); p != nil {
		rel, err := filepath.Rel(v.abs, p.File)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		data, err := v.read(rel)
		if err != nil {
			return nil, err
		}
		pf, err := layout.DecodeProfileFile(data)
		if err != nil {
			return nil, otherFile(fmt.Errorf("%s: %w", rel, err))
		}
		return &layoutFile{rel: rel, data: data, file: pf.At(int(slot))}, nil
	}
	return nil, fmt.Errorf("There is no layout for profile %d.", int(slot)+1)
}

// encodeKB7 encodes f as the KB7 file rel is: a KB7 file of a game profile
// without number and name, else a layout.
func encodeKB7(rel string, f *layout.File) ([]byte, error) {
	if layout.IsProfileFile(rel) {
		return layout.ProfileOf(f).Encode()
	}
	return f.Encode()
}

// changeOf is what the devices need after the folder old became new:
// Decide for each KB7 profile either has, and at least a Reload when
// games says that game profiles changed.
func changeOf(old, new *layout.Config, games bool) Change {
	c := NoChange
	if games {
		c = Reload
	}
	for n := byte(0); n <= 4; n++ {
		a, b := profileOf(old, n), profileOf(new, n)
		if a == nil && b == nil {
			continue
		}
		c = max(c, Decide(a, b))
	}
	return c
}

// stagedProfiles, stagedGames and stagedReady are the parts of
// layout.RewriteFolder: the KB7 files and the game files a rewrite will
// have, and the mark that both are complete.
var (
	stagedProfiles = layout.RewriteFolder + "/profiles"
	stagedGames    = layout.RewriteFolder + "/games"
	stagedReady    = layout.RewriteFolder + "/ready"
)

// rewrite is what comes before a save's own writes.
type rewrite struct {
	pre      []Write  // the older migration, or the pin of Desktop: written first, in order
	migrated bool     // pre is the older migration
	games    []Write  // game files of the rewrite
	kb7      []Write  // the KB7 files of the game profiles: layout.KB7ProfilesFolder
	roots    []string // layouts in the folder's root to move to backup/changed/
	stage    bool     // games and kb7 go through layout.RewriteFolder
	staged   bool     // they are there already, from a rewrite that stopped half way
	change   Change
}

// changesGames reports whether the rewrite writes game files.
func (r *rewrite) changesGames() bool { return len(r.pre) > 0 || len(r.games) > 0 }

func (r *rewrite) files() map[string][]byte {
	m := map[string][]byte{}
	for _, ws := range [][]Write{r.pre, r.games, r.kb7} {
		for _, w := range ws {
			m[w.Rel] = w.Data
		}
	}
	for _, n := range r.roots {
		m[n] = nil
	}
	return m
}

// commit makes the rewrite. Every step leaves a folder that loads, and a
// rewrite that stops half way is finished by the next save:
//
//  1. pre (the older migration keeps every step loadable itself);
//  2. the KB7 files and game files the rewrite will have, into
//     layout.RewriteFolder, with the list of the layouts in the root, and
//     the mark that they are complete. Load reads none of it;
//  3. the game files. The folder still loads from its root: a game profile
//     moved to another profile finds no layout there until step 4;
//  4. the folder of KB7 files is renamed into place: from now on the folder
//     loads per game profile, and passes over the listed layouts;
//  5. each layout in the root is copied to backup/changed/ and removed, and
//     layout.RewriteFolder goes.
//
// A rewrite that stopped after step 2 takes its files from there, so a
// game profile that step 3 moved keeps the copy it was given.
func (r *rewrite) commit(abs string, res *Result) error {
	w := newSaveWriter(abs)
	// A layout that the older migration backed up before it changed it is
	// in backup/changed/ as it was already; it is not backed up a second time.
	backedUp := map[string]bool{}
	for _, wr := range r.pre {
		n := len(res.Backups)
		if err := commitOne(w, wr, res); err != nil {
			return err
		}
		backedUp[wr.Rel] = len(res.Backups) > n
	}
	if r.stage {
		if !r.staged {
			if err := os.RemoveAll(w.abs(layout.RewriteFolder)); err != nil {
				return err
			}
			if err := os.MkdirAll(w.abs(stagedProfiles), 0o755); err != nil {
				return err
			}
			for _, wr := range r.kb7 {
				if err := w.put(stagedProfiles+"/"+filepath.Base(wr.Rel), wr.Data); err != nil {
					return err
				}
			}
			for _, wr := range r.games {
				if err := w.put(stagedGames+"/"+filepath.Base(wr.Rel), wr.Data); err != nil {
					return err
				}
			}
			if err := w.put(layout.LeftoversFile, []byte(strings.Join(r.roots, "\n")+"\n")); err != nil {
				return err
			}
			if err := w.put(stagedReady, nil); err != nil {
				return err
			}
			res.Written = true
		}
		for _, wr := range r.games {
			if err := commitOne(w, wr, res); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(w.abs(layout.KB7ProfilesFolder)), 0o755); err != nil {
			return err
		}
		if err := w.rename(w.abs(stagedProfiles), w.abs(layout.KB7ProfilesFolder)); err != nil {
			return err
		}
		res.Written = true
	}
	for _, n := range r.roots {
		if backedUp[n] {
			if err := os.Remove(w.abs(n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			res.Written = true
			continue
		}
		if err := moveToBackup(w, n, res); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(w.abs(layout.RewriteFolder)); err != nil {
		return err
	}
	return nil
}

// moveToBackup copies rel to backup/changed/ and removes it; a file that is
// not there is no error.
func moveToBackup(w *writer, rel string, res *Result) error {
	b, err := w.backup(rel, func([]byte) bool { return false })
	if err != nil {
		return err
	}
	if b == "" {
		return nil
	}
	res.Backups = append(res.Backups, b)
	if err := os.Remove(w.abs(rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	res.Written = true
	return nil
}

// planRewrite works out what comes before a save in the folder disk.
func planRewrite(abs string, disk *layout.Config, o viewOpts) (*rewrite, error) {
	r := &rewrite{}
	migrate := false
	for _, p := range disk.Profiles {
		migrate = migrate || p.SwitchWhenRunning != ""
	}
	layouts, err := readLayouts(abs)
	if err != nil {
		return nil, err
	}
	files := map[string]*layout.File{}
	for _, l := range layouts {
		if l.file != nil {
			files[l.rel] = l.file
		}
	}
	switch {
	case migrate:
		if r.pre, err = Migration(disk, files); err != nil {
			return nil, err
		}
		r.migrated = true
	case disk.Desktop == nil && (o.pin || (o.rewrite && disk.Legacy)):
		data, err := (&layout.GameFile{Name: "Desktop", Devices: map[string]any{"kb7": int64(disk.DesktopProfile())}}).Encode()
		if err != nil {
			return nil, err
		}
		r.pre = []Write{{Rel: desktopRel, Data: data}}
	}
	if !o.rewrite {
		if len(r.pre) == 0 {
			return nil, nil
		}
		return r, nil
	}
	if !disk.Legacy {
		// A rewrite that stopped after the folder of KB7 files was in place
		// has still to move the layouts of the root to backup/changed/.
		left, err := layout.Leftovers(abs)
		if err != nil {
			return nil, err
		}
		for _, n := range left {
			if _, err := os.Stat(filepath.Join(abs, n)); err == nil && n == filepath.Base(n) {
				r.roots = append(r.roots, n)
			}
		}
		if len(r.pre) == 0 && len(r.roots) == 0 {
			if _, err := os.Stat(filepath.Join(abs, filepath.FromSlash(layout.RewriteFolder))); err != nil {
				return nil, nil
			}
		}
		return r, nil
	}
	r.stage = true
	if ok, err := r.readStaged(abs); err != nil || ok {
		return r, err
	}
	pre := asFiles(r.pre)
	cfg, err := layout.LoadWith(abs, pre)
	if err != nil {
		return nil, otherFile(err)
	}
	// The layouts in the root as the older migration leaves them, by profile.
	bySlot := map[byte]*layout.File{}
	for _, l := range layouts {
		r.roots = append(r.roots, l.rel)
		f := l.file
		if b, ok := pre[l.rel]; ok {
			if f, err = layout.DecodeFile(b); err != nil {
				return nil, err
			}
		}
		if f != nil {
			bySlot[byte(f.Profile)] = f
		}
	}
	sort.Strings(r.roots)
	if err := r.plan(abs, cfg, bySlot, pre); err != nil {
		return nil, err
	}
	return r, nil
}

// readStaged takes the games and KB7 files from layout.RewriteFolder when a
// rewrite that stopped half way left them complete there.
func (r *rewrite) readStaged(abs string) (bool, error) {
	if _, err := os.Stat(filepath.Join(abs, filepath.FromSlash(stagedReady))); err != nil {
		return false, nil
	}
	read := func(folder, into string) ([]Write, error) {
		entries, err := os.ReadDir(filepath.Join(abs, filepath.FromSlash(folder)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		var out []Write
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(folder), e.Name()))
			if err != nil {
				return nil, err
			}
			out = append(out, Write{Rel: into + "/" + e.Name(), Data: data})
		}
		return out, nil
	}
	var err error
	if r.kb7, err = read(stagedProfiles, layout.KB7ProfilesFolder); err != nil {
		return false, err
	}
	if r.games, err = read(stagedGames, paths.Profiles); err != nil {
		return false, err
	}
	if r.roots, err = layout.Leftovers(abs); err != nil {
		return false, err
	}
	// The staged files must still fit the folder: they are taken only when
	// it loads with them.
	if _, err := layout.LoadWith(abs, r.files()); err != nil {
		r.kb7, r.games, r.roots = nil, nil, nil
		return false, nil
	}
	r.staged = true
	return true, nil
}

// plan works out the rewrite of the legacy folder cfg, whose layouts in the
// root are bySlot:
//
//   - a game profile on a profile that no game profile before it in the
//     sidebar's order (Desktop first) uses keeps it, and that layout becomes
//     its KB7 file; when the layout's name on the keyboard differs from the
//     game profile's name, it becomes the game profile's short name, so the
//     keyboard keeps showing it;
//   - each later game profile on the same profile gets a copy of that
//     layout on the lowest profile that nothing uses while there is one,
//     and is otherwise no longer on the KB7, its copy kept;
//   - a layout that no game profile uses becomes a game profile without a
//     program on its profile, named after the layout's name ("Profile N"
//     without one), unique among the names;
//   - a game profile that is not on the KB7 stays so.
func (r *rewrite) plan(abs string, cfg *layout.Config, bySlot map[byte]*layout.File, pre map[string][]byte) error {
	all := []*layout.Game{}
	if cfg.Desktop != nil {
		all = append(all, cfg.Desktop)
	}
	for i := range cfg.Games {
		all = append(all, &cfg.Games[i])
	}
	used := map[byte]bool{}
	for _, g := range all {
		if g.KB7 != nil {
			used[*g.KB7] = true
		}
	}
	var orphans []byte
	for n := byte(0); n <= 4; n++ {
		if bySlot[n] != nil && !used[n] {
			orphans = append(orphans, n)
			used[n] = true
		}
	}
	names := map[string]bool{}
	slugs := map[string]bool{"desktop": true}
	order := 0
	for _, g := range all {
		names[strings.ToLower(g.Name)] = true
		slugs[strings.ToLower(strings.TrimSuffix(filepath.Base(g.File), filepath.Ext(g.File)))] = true
		order = max(order, g.Order)
	}
	if err := takenFiles(abs, slugs); err != nil {
		return err
	}

	kb7File := func(g *layout.Game, f *layout.File) error {
		if f == nil {
			return nil
		}
		data, err := layout.ProfileOf(f).Encode()
		if err != nil {
			return err
		}
		r.kb7 = append(r.kb7, Write{Rel: layout.KB7FileOf(g), Data: data})
		return nil
	}
	gameFile := func(g *layout.Game, gf *layout.GameFile) error {
		data, err := gf.Encode()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(abs, g.File)
		if err != nil {
			return err
		}
		r.games = append(r.games, Write{Rel: filepath.ToSlash(rel), Data: data})
		return nil
	}

	held := map[byte]bool{}
	for _, g := range all {
		if g.KB7 == nil {
			continue
		}
		slot := *g.KB7
		src := bySlot[slot]
		gf, err := readGameFile(abs, g.File, pre)
		if err != nil {
			return err
		}
		if !held[slot] {
			held[slot] = true
			if err := kb7File(g, src); err != nil {
				return err
			}
			if g.ShortName == "" && src != nil && src.Name != nil && *src.Name != "" && *src.Name != g.Name {
				gf.ShortName = *src.Name
				if err := gameFile(g, gf); err != nil {
					return err
				}
			}
			continue
		}
		// A later game profile on a profile that is in use: a copy of its
		// layout, on a free profile while there is one.
		if err := kb7File(g, src); err != nil {
			return err
		}
		delete(gf.Devices, "kb7")
		for n := byte(0); n <= 4; n++ {
			if !used[n] {
				used[n], held[n] = true, true
				gf.Devices["kb7"] = int64(n)
				break
			}
		}
		if err := gameFile(g, gf); err != nil {
			return err
		}
	}
	for _, n := range orphans {
		src := bySlot[n]
		base := fmt.Sprintf("Profile %d", n+1)
		if src.Name != nil && *src.Name != "" {
			base = *src.Name
		}
		name := unique(base, " ", names)
		slug := unique(slug(name), "-", slugs)
		order++
		gf := &layout.GameFile{Name: name, Order: int64(order), Devices: map[string]any{"kb7": int64(n)}}
		if src.Name != nil && *src.Name != "" && name != *src.Name {
			gf.ShortName = *src.Name
		}
		g := &layout.Game{Name: name, File: filepath.Join(abs, paths.Profiles, slug+".toml")}
		if err := gameFile(g, gf); err != nil {
			return err
		}
		if err := kb7File(g, src); err != nil {
			return err
		}
	}
	return nil
}

// readGameFile reads the game file at path as the writes pre (the older
// migration or the pin of Desktop) leave it.
func readGameFile(abs, path string, pre map[string][]byte) (*layout.GameFile, error) {
	rel, err := filepath.Rel(abs, path)
	if err != nil {
		return nil, err
	}
	data, ok := pre[filepath.ToSlash(rel)]
	if !ok {
		if data, err = os.ReadFile(path); err != nil {
			return nil, err
		}
	}
	gf, err := layout.DecodeGameFile(data)
	if err != nil {
		return nil, err
	}
	if gf.Devices == nil {
		gf.Devices = map[string]any{}
	}
	return gf, nil
}

// takenFiles adds to taken the names, without .toml and in lower case, of
// the files in profiles/, layout.KB7ProfilesFolder and
// layout.PadProfilesFolder, so a new game profile takes no file another one
// left there.
func takenFiles(abs string, taken map[string]bool) error {
	for _, sub := range []string{paths.Profiles, layout.KB7ProfilesFolder, layout.PadProfilesFolder} {
		entries, err := os.ReadDir(filepath.Join(abs, filepath.FromSlash(sub)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
				taken[strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))] = true
			}
		}
	}
	return nil
}
