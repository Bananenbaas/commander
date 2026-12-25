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

type view struct {
	abs  string
	disk *layout.Config
	cfg  *layout.Config
	rw   *rewrite
}

type viewOpts struct {
	rewrite bool
	pin     bool
}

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

func Load(dir string) (*layout.Config, error) {
	v, err := openView(dir, viewOpts{rewrite: true})
	if err != nil {
		return nil, err
	}
	return v.cfg, nil
}

func GameData(dir, rel string, rewrite bool) ([]byte, error) {
	v, err := openView(dir, viewOpts{rewrite: rewrite})
	if err != nil {
		return nil, err
	}
	return v.read(rel)
}

func (v *view) migrated() bool { return v.rw != nil && v.rw.migrated }

func (v *view) change() Change {
	if v.rw == nil {
		return NoChange
	}
	return v.rw.change
}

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

func (v *view) commit(writes []Write, res *Result) error {
	if err := v.commitRewrite(res); err != nil {
		return err
	}
	return commit(v.abs, writes, res)
}

func (v *view) commitWhole(writes []Write, res *Result) error {
	if err := v.commitRewrite(res); err != nil {
		return err
	}
	return commitAll(v.abs, writes, res)
}

func (v *view) commitRewrite(res *Result) error {
	if v.rw == nil {
		return nil
	}
	res.Migrated = res.Migrated || v.rw.migrated
	return v.rw.commit(v.abs, res)
}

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
	return nil, fmt.Errorf("There's no profile %d.", int(slot)+1)
}

func encodeKB7(rel string, f *layout.File) ([]byte, error) {
	if layout.IsProfileFile(rel) {
		return layout.ProfileOf(f).Encode()
	}
	return f.Encode()
}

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

var (
	stagedProfiles = layout.RewriteFolder + "/profiles"
	stagedGames    = layout.RewriteFolder + "/games"
	stagedReady    = layout.RewriteFolder + "/ready"
)

type rewrite struct {
	pre      []Write
	migrated bool
	games    []Write
	kb7      []Write
	roots    []string
	added    []Write
	whole    bool
	stage    bool
	staged   bool
	change   Change
}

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

func (r *rewrite) commit(abs string, res *Result) error {
	w := newSaveWriter(abs)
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
		for _, wr := range r.added {
			if err := w.put(stagedProfiles+"/"+filepath.Base(wr.Rel), wr.Data); err != nil {
				return err
			}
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
	if r.whole {
		if err := os.RemoveAll(w.abs(layout.CopiesFolder)); err != nil {
			return err
		}
	}
	return os.RemoveAll(w.abs(layout.RewriteFolder))
}

func moveToBackup(w *writer, rel string, res *Result) error {
	return moveInto(w, rel, &res.Backups, res)
}

func moveInto(w *writer, rel string, list *[]string, res *Result) error {
	b, err := w.backup(rel, func([]byte) bool { return false })
	if err != nil || b == "" {
		return err
	}
	*list = append(*list, b)
	if err := os.Remove(w.abs(rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	res.Written = true
	return nil
}

func planRewrite(abs string, disk *layout.Config, o viewOpts) (*rewrite, error) {
	r := &rewrite{whole: o.rewrite}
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
		left, err := layout.Leftovers(abs)
		if err != nil {
			return nil, err
		}
		for _, n := range left {
			if _, err := os.Stat(filepath.Join(abs, n)); err == nil {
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

func readInto(abs, folder, into string) ([]Write, error) {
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

func (r *rewrite) addCopies(abs string) error {
	copies, err := readInto(abs, layout.CopiesFolder, layout.KB7ProfilesFolder)
	for _, c := range copies {
		if fileBytes(r.kb7, c.Rel) == nil {
			r.kb7 = append(r.kb7, c)
		}
	}
	return err
}

func (r *rewrite) readStaged(abs string) (bool, error) {
	if _, err := os.Stat(filepath.Join(abs, filepath.FromSlash(stagedReady))); err != nil {
		return false, nil
	}
	var err error
	if r.kb7, err = readInto(abs, stagedProfiles, layout.KB7ProfilesFolder); err != nil {
		return false, err
	}
	if r.games, err = readInto(abs, stagedGames, paths.Profiles); err != nil {
		return false, err
	}
	if r.roots, err = layout.Leftovers(abs); err != nil {
		return false, err
	}
	staged := len(r.kb7)
	if err = r.addCopies(abs); err != nil {
		return false, err
	}
	r.added = r.kb7[staged:]
	if _, err := layout.LoadWith(abs, r.files()); err != nil {
		r.kb7, r.games, r.roots, r.added = nil, nil, nil, nil
		return false, nil
	}
	r.staged = true
	return true, nil
}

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

	kb7File := func(g *layout.Game, f *layout.File, copied bool) error {
		if f == nil {
			return nil
		}
		p := layout.ProfileOf(f)
		if copied {
			p.Buttons = layout.HoldingAgain(p.Buttons)
		}
		data, err := p.Encode()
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
			if err := kb7File(g, src, false); err != nil {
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
		if err := kb7File(g, src, true); err != nil {
			return err
		}
		delete(gf.Devices, "kb7")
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
		order = min(order+1, layout.MaxGameOrder)
		gf := &layout.GameFile{Name: name, Order: int64(order), Devices: map[string]any{"kb7": int64(n)}}
		if src.Name != nil && *src.Name != "" && name != *src.Name {
			gf.ShortName = *src.Name
		}
		g := &layout.Game{Name: name, File: filepath.Join(abs, paths.Profiles, slug+".toml")}
		if err := gameFile(g, gf); err != nil {
			return err
		}
		if err := kb7File(g, src, false); err != nil {
			return err
		}
	}
	return r.addCopies(abs)
}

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

func stemOf(rel string) string {
	return strings.ToLower(strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)))
}

func takenFiles(abs string, taken map[string]bool) error {
	data, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(layout.ProfilesSettingsFile)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if choice, err := layout.DecodeProfilesFile(data); err == nil && choice.Default != "" {
		taken[stemOf(choice.Default)] = true
	}
	for _, sub := range []string{paths.Profiles, layout.KB7ProfilesFolder, layout.CopiesFolder, layout.PadProfilesFolder} {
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
