// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	movedLayout  = "kb7-settings.toml"
	oldChoice    = "profiles/settings.toml"
	defaultsInfo = "defaults.toml"
	copyFolder   = paths.Changed + "/before-conversion"
)

const (
	rankMedia = iota
	rankBackup
	rankDeleted
	rankDevice
	rankTOML
	rankSettings
	rankLast
)

type oldTop struct{ deep, stays bool }

var oldTops = map[string]oldTop{
	"games": {}, "pictures": {}, "symbols": {}, "backgrounds": {}, "fonts": {},
	"profiles": {stays: true}, "backup": {stays: true},
	"kb7": {deep: true}, "g703": {deep: true}, "displaypad": {deep: true},
	"defaults": {deep: true}, "kept": {deep: true},
}

var (
	backupName = regexp.MustCompile(`(?i)^.+-\d{8}-\d{6}(-\d+)?\.toml$`)
	copyName   = regexp.MustCompile(`^before-conversion(?:-(\d+))?$`)
	tempName   = regexp.MustCompile(`^\.(.+)\.tmp-\d+$`)
)

type move struct {
	from string
	to   string
	old  []byte
	new  []byte
	at   time.Time
	rank int
	put  bool
	keep bool
	gone bool
	drop bool
}

type conversion struct {
	w       *writer
	logf    func(string, ...any)
	into    string
	copies  map[string][]byte
	layouts []Write
	roots   []Write
	moves   []move
	links   []string
	stays   []string
	waited  time.Duration
	record  *record
	known   map[string]string
	held    map[string]bool
	halves  map[string]bool
}

const (
	removePatience = 3 * time.Second
	removePause    = 100 * time.Millisecond
)

var removeWait = time.Sleep

func Convert(dir string, logf func(string, ...any)) error {
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	return newConversion(newSaveWriter(abs), logf).run()
}

func newConversion(w *writer, logf func(string, ...any)) *conversion {
	return &conversion{w: w, logf: logf, known: map[string]string{}, held: map[string]bool{}, halves: map[string]bool{}}
}

func (c *conversion) run() error { return pathError(c.convert()) }

func (c *conversion) convert() error {
	old, err := IsOldFolder(c.w.dir, nil)
	if err != nil {
		return err
	}
	r, err := c.readRecord()
	if err != nil {
		return err
	}
	if r != nil {
		if err := c.resume(r, old); err != nil {
			return err
		}
		if c.record != nil {
			return c.execute()
		}
		if old, err = IsOldFolder(c.w.dir, nil); err != nil {
			return err
		}
	}
	if !old {
		return c.forget()
	}
	if err := c.plan(); err != nil {
		return err
	}
	if len(c.moves) == 0 {
		return c.forget()
	}
	return c.execute()
}

func (c *conversion) execute() error {
	if err := c.copyOld(); err != nil {
		return err
	}
	if c.record == nil {
		var err error
		if c.record, err = c.newRecord(); err != nil {
			return err
		}
		if err := c.writeRecord(c.record); err != nil {
			return errors.Join(err, pathError(c.undo(c.record)))
		}
	}
	if err := c.putNew(); err != nil {
		return err
	}
	return c.removeOld()
}

func pathError(err error) error {
	var link *os.LinkError
	if errors.As(err, &link) {
		return &fs.PathError{Op: link.Op, Path: link.New, Err: link.Err}
	}
	return err
}

func (c *conversion) copyOld() error {
	done := map[string]bool{}
	for rel := range c.copies {
		done[rel] = true
	}
	for _, w := range c.roots {
		if err := c.copyOne(done, w.Rel, w.Data, time.Time{}); err != nil {
			return err
		}
	}
	for _, m := range c.moves {
		if m.gone {
			continue
		}
		if err := c.copyOne(done, m.from, m.old, m.at); err != nil {
			return err
		}
	}
	return nil
}

func (c *conversion) copyOne(done map[string]bool, rel string, data []byte, at time.Time) error {
	if done[rel] {
		return nil
	}
	done[rel] = true
	to := c.into + "/" + rel
	if err := c.w.putAt(to, data, at); err != nil {
		return err
	}
	p := c.w.abs(to)
	got, err := os.ReadFile(p)
	if err != nil || bytes.Equal(got, data) {
		return err
	}
	return errors.Join(&fs.PathError{Op: "copy", Path: p, Err: errors.New("the copy differs from the file")}, c.w.remove(p))
}

func (c *conversion) putNew() error {
	r := c.record
	begun := r.Removing > 0
	err := c.putFiles()
	if len(c.halves) > 0 {
		r.Computer = ""
	}
	if err == nil && (r.Removing != len(r.Remove) || len(c.halves) > 0) {
		r.Removing = len(r.Remove)
		err = c.writeRecord(r)
	}
	if err == nil || begun {
		return err
	}
	r.Removing = 0
	return errors.Join(pathError(err), pathError(c.undo(r)))
}

func (c *conversion) putFiles() error {
	for i, m := range c.moves {
		if !m.put || inSet(m.to) && c.halves[path.Dir(m.to)] {
			continue
		}
		f := c.record.Files[i]
		p := c.w.abs(m.to)
		sum, err := c.sumOf(m.to)
		if err != nil {
			return err
		}
		switch {
		case sum == f.New:
			continue
		case sum != "" && sum != f.Before:
			c.logf("configuration folder: %s is not used, %s was there already", m.from, m.to)
		case m.gone:
			c.logf("configuration folder: %s is missing, and %s is too", m.to, m.from)
		case m.drop:
			if err := c.removeRetrying(p); err != nil {
				return err
			}
			continue
		default:
			if sum != "" && f.ReadOnly {
				if err := os.Chmod(p, 0o644); err != nil {
					return err
				}
			}
			if err := c.w.putAt(m.to, m.new, m.at); err != nil {
				return err
			}
			continue
		}
		if inSet(m.to) {
			c.halves[path.Dir(m.to)], c.halves[path.Dir(m.from)] = true, true
			c.logHalves(path.Dir(m.from), path.Dir(m.to))
		}
	}
	return nil
}

func (c *conversion) logHalves(from, to string) {
	c.logf("configuration folder: the default settings in %s stay where they are, because %s has another part of them", from, to)
}

func (c *conversion) toRemove() []string {
	last := map[string]int{}
	for i, m := range c.moves {
		last[m.from] = i
	}
	var files []move
	for i, m := range c.moves {
		if !m.keep && last[m.from] == i {
			files = append(files, m)
		}
	}
	var out []string
	for i, m := range files {
		if i == len(files)-1 && isEvidence(m.from, m.old) {
			out = append(out, c.links...)
			return append(out, m.from)
		}
		out = append(out, m.from)
	}
	return append(out, c.links...)
}

func (c *conversion) removeOld() error {
	files := map[string]move{}
	for _, m := range c.moves {
		files[m.from] = m
	}
	for i, rel := range c.record.Remove {
		m, isFile := files[rel]
		var err error
		switch {
		case c.halves[path.Dir(rel)] || m.gone:
		case isFile:
			err = c.removeFile(m)
		default:
			err = c.removeLink(rel)
		}
		if err != nil {
			c.record.Removing = i
			return errors.Join(pathError(err), c.writeRecord(c.record))
		}
	}
	c.logf("configuration folder: converted to the new layout, %d files; the old ones are in %s", len(files), c.into)
	c.sweep(c.record, func(f recordFile) string { return f.To })
	c.removeFolders()
	if err := c.forget(); err != nil {
		c.logf("configuration folder: %s was not removed: %v", startedFile, err)
	}
	return nil
}

func (c *conversion) removeLink(rel string) error {
	p := c.w.abs(rel)
	if _, err := os.Readlink(p); err != nil {
		return nil
	}
	return c.removeRetrying(p)
}

func (c *conversion) removeFile(m move) error {
	p := c.w.abs(m.from)
	if now, err := os.ReadFile(p); err == nil && !bytes.Equal(now, m.old) {
		return &fs.PathError{Op: "remove", Path: p, Err: errors.New("the file changed during the conversion")}
	}
	return c.removeRetrying(p)
}

func (c *conversion) removeRetrying(path string) error {
	for {
		err := c.w.remove(path)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if c.waited >= removePatience {
			return err
		}
		removeWait(removePause)
		c.waited += removePause
	}
}

func (c *conversion) removeFolders() {
	var dirs []string
	for _, m := range c.moves {
		if top, old := oldTops[topOf(m.from)]; !old || top.stays {
			continue
		}
		for dir := path.Dir(m.from); dir != "."; dir = path.Dir(dir) {
			dirs = append(dirs, dir)
		}
	}
	c.removeEmpty(dirs)
}

func (c *conversion) removeEmpty(dirs []string) {
	slices.Sort(dirs)
	for _, dir := range slices.Backward(slices.Compact(dirs)) {
		entries, err := os.ReadDir(c.w.abs(dir))
		if err == nil && len(entries) > 0 {
			continue
		}
		if err == nil {
			err = c.w.remove(c.w.abs(dir))
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			c.logf("configuration folder: the empty folder %s was not removed: %v", dir, err)
		}
	}
}

func fold(rel string) string { return strings.ToLower(rel) }

func isTOML(rel string) bool { return hasExt(rel, ".toml") }

func hasExt(rel string, exts ...string) bool {
	return slices.Contains(exts, strings.ToLower(path.Ext(rel)))
}

func topOf(rel string) string {
	first, _, inside := strings.Cut(rel, "/")
	if !inside {
		return ""
	}
	return fold(first)
}

func IsOldFolder(dir string, skip func(rel string) bool) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var first error
	for _, e := range entries {
		l := &oldList{dir: dir}
		if err := l.add("", e, false); err != nil && first == nil {
			first = err
		}
		for _, f := range l.files {
			if skip != nil && skip(f.rel) {
				continue
			}
			is, err := evidence(f.rel, func() ([]byte, error) { return os.ReadFile(l.abs(f.rel)) })
			if is {
				return true, nil
			}
			if err != nil && !errors.Is(err, fs.ErrNotExist) && first == nil {
				first = err
			}
		}
	}
	return false, first
}

func WasConverted(dir string, skip func(rel string) bool) (bool, error) {
	changed := paths.Path(dir, paths.Changed)
	fi, err := os.Stat(changed)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return false, nil
	}
	if err != nil || !fi.IsDir() {
		return false, err
	}
	entries, err := os.ReadDir(changed)
	if err != nil {
		return false, err
	}
	found := false
	for _, e := range entries {
		if !e.IsDir() || !copyName.MatchString(fold(e.Name())) {
			continue
		}
		err := filepath.WalkDir(filepath.Join(changed, e.Name()), func(at string, e fs.DirEntry, err error) error {
			if err != nil || !e.Type().IsRegular() {
				return err
			}
			rel, err := filepath.Rel(dir, at)
			if err != nil || skip(filepath.ToSlash(rel)) {
				return err
			}
			found = true
			return filepath.SkipAll
		})
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func evidence(rel string, read func() ([]byte, error)) (bool, error) {
	seg := strings.Split(fold(rel), "/")
	name := seg[len(seg)-1]
	in := strings.Join(seg[:len(seg)-1], "/")
	var is func([]byte) bool
	switch {
	case in == "kb7" && name == "settings.toml",
		in == "kb7/profiles" && isTOML(name),
		in == "kb7/.rewrite" && name == "ready",
		in == "defaults" && (name == defaultsInfo || isMarker(name)),
		in == "g703/defaults" && name == defaultsInfo:
		return true, nil
	case in == "" && name == "settings.toml":
		is = isLayout
	case in == "profiles" && name == "settings.toml":
		is = isChoice
	case in == "games" && isTOML(name),
		len(seg) == 4 && seg[0] == "kept" && seg[2] == "games" && isTOML(name):
		is = isGame
	case in == "displaypad" && isTOML(name):
		is = isPad
	default:
		return false, nil
	}
	data, err := read()
	return err == nil && is(data), err
}

func isEvidence(rel string, data []byte) bool {
	is, _ := evidence(rel, func() ([]byte, error) { return data, nil })
	return is
}

func isMarker(name string) bool { return name == "rest" || name == "changed" || name == "owed" }

func isLayout(data []byte) bool {
	if _, err := layout.DecodeFile(data); err != nil {
		return false
	}
	var v map[string]any
	if toml.Unmarshal(data, &v) != nil {
		return false
	}
	_, ok := v["profile"]
	return ok
}

func isChoice(data []byte) bool {
	_, err := layout.DecodeProfilesFile(data)
	return err == nil
}

func isGame(data []byte) bool {
	g, err := layout.DecodeGameFile(data)
	return err == nil && (g.Name != "" || g.Devices != nil)
}

func isPad(data []byte) bool {
	_, err := layout.DecodePadFile(data)
	return err == nil
}

func oldName(rel string) string {
	top := topOf(rel)
	if _, known := oldTops[top]; !known {
		return rel
	}
	_, rest, _ := strings.Cut(rel, "/")
	in, deeper, inside := strings.Cut(rest, "/")
	switch low := fold(in); {
	case !inside:
	case top == "kept":
		rest = in + "/" + oldName(deeper)
	case top == "kb7" && (low == "profiles" || low == ".rewrite"), top == "g703" && low == "defaults":
		rest = low + "/" + deeper
	}
	return top + "/" + rest
}

func newPlace(rel string, data []byte) (to string, ok bool) {
	top, rest, inside := strings.Cut(oldName(rel), "/")
	if !inside {
		return movedLayout, fold(rel) == "settings.toml" && isLayout(data)
	}
	direct := !strings.Contains(rest, "/")
	switch top {
	case "games":
		return paths.Profiles + "/" + rest, direct && isTOML(rest)
	case "profiles":
		return paths.SettingsFile, fold(rest) == "settings.toml" && isChoice(data)
	case "kb7":
		return paths.KB7.Dir() + "/" + rest, true
	case "defaults":
		return paths.KB7.Defaults() + "/" + rest, true
	case "g703":
		return paths.G703.Dir() + "/" + rest, true
	case "displaypad":
		switch {
		case fold(rest) == "settings.toml":
			return paths.DisplayPad.Settings(), true
		case direct && isTOML(rest):
			return paths.DisplayPad.Profiles() + "/" + rest, true
		case hasExt(rest, ".png", ".jpg", ".jpeg"):
			return paths.Pictures + "/" + rest, true
		}
		return paths.DisplayPad.Dir() + "/" + rest, topOf(rest) != "profiles"
	case "pictures", "symbols":
		return paths.NewMedia(rel), direct && hasExt(rest, ".png")
	case "backgrounds":
		return paths.NewMedia(rel), direct && hasExt(rest, ".png", ".jpg", ".jpeg")
	case "fonts":
		return paths.NewMedia(rel), direct && hasExt(rest, ".ttf", ".otf")
	case "backup":
		return paths.Changed + "/" + rest, direct && backupName.MatchString(rest)
	case "kept":
		id, in, inside := strings.Cut(rest, "/")
		if !inside {
			return "", false
		}
		to, known := newPlace(in, data)
		if !known {
			to = in
		}
		return paths.Deleted + "/" + id + "/" + to, true
	}
	return "", false
}

type oldFile struct {
	rel  string
	to   string
	data []byte
	at   time.Time
	keep bool
}

type oldList struct {
	dir   string
	files []oldFile
	dirs  []string
	links []string
	odd   []string
}

func (l *oldList) abs(rel string) string { return paths.Path(l.dir, rel) }

func statEntry(p string, e fs.DirEntry) (fi fs.FileInfo, link bool, err error) {
	if e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		_, err := os.Readlink(p)
		link = err == nil
	}
	fi, err = os.Stat(p)
	if err != nil && (link || errors.Is(err, fs.ErrNotExist)) {
		return nil, link, nil
	}
	return fi, link, err
}

func (l *oldList) add(parent string, e fs.DirEntry, linked bool) error {
	rel := path.Join(parent, e.Name())
	inside := parent != ""
	top, old := oldTops[fold(strings.SplitN(rel, "/", 2)[0])]
	if !inside && !old && !isTOML(rel) {
		return nil
	}
	fi, link, err := statEntry(l.abs(rel), e)
	if err != nil {
		return err
	}
	switch {
	case fi == nil || link && linked || fi.Mode()&(fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice) != 0:
		if inside && !top.stays {
			l.odd = append(l.odd, rel)
		}
	case !fi.IsDir():
		if inside || isTOML(rel) {
			l.files = append(l.files, oldFile{rel: rel, at: fi.ModTime(), keep: linked})
		}
	case !old:
	case inside && !top.deep:
		if !top.stays {
			l.dirs = append(l.dirs, rel)
		}
	default:
		if link && !top.stays {
			l.links = append(l.links, rel)
			linked = true
		}
		entries, err := os.ReadDir(l.abs(rel))
		if err != nil {
			return err
		}
		for _, s := range entries {
			if err := l.add(rel, s, linked); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *oldList) find(rel string) error {
	at, linked := "", false
	var links []string
	segs := strings.Split(rel, "/")
	for i, name := range segs {
		entries, err := os.ReadDir(l.abs(at))
		if err != nil {
			return err
		}
		k := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name })
		if k < 0 {
			k = slices.IndexFunc(entries, func(e fs.DirEntry) bool { return strings.EqualFold(e.Name(), name) })
		}
		if k < 0 {
			return nil
		}
		at = path.Join(at, entries[k].Name())
		fi, link, err := statEntry(l.abs(at), entries[k])
		if err != nil {
			return err
		}
		last := i == len(segs)-1
		if fi == nil || link && linked || fi.IsDir() == last {
			return nil
		}
		if last {
			if !slices.ContainsFunc(l.files, func(f oldFile) bool { return f.rel == at }) {
				l.files = append(l.files, oldFile{rel: at, at: fi.ModTime(), keep: linked})
			}
		} else if link {
			links = append(links, at)
			linked = true
		}
	}
	for _, r := range links {
		if !slices.Contains(l.links, r) {
			l.links = append(l.links, r)
		}
	}
	return nil
}

func (l *oldList) left(taken map[string]bool) ([]string, error) {
	out := slices.Clone(l.odd)
	for _, f := range l.files {
		if top := topOf(f.rel); top != "" && !oldTops[top].stays && !taken[f.rel] {
			out = append(out, f.rel)
		}
	}
	var open func(dir string) error
	open = func(dir string) error {
		used := false
		for rel := range taken {
			used = used || strings.HasPrefix(rel, dir+"/")
		}
		if !used {
			out = append(out, dir)
			return nil
		}
		entries, err := os.ReadDir(l.abs(dir))
		if err != nil {
			return err
		}
		for _, e := range entries {
			rel := dir + "/" + e.Name()
			fi, err := os.Stat(l.abs(rel))
			switch {
			case taken[rel]:
			case err == nil && fi.IsDir():
				if err := open(rel); err != nil {
					return err
				}
			default:
				out = append(out, rel)
			}
		}
		return nil
	}
	for _, d := range l.dirs {
		if err := open(d); err != nil {
			return nil, err
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

type item struct {
	move
	raw   []byte
	order string
	lost  bool
}

type placing struct {
	c       *conversion
	list    *oldList
	files   []oldFile
	live    []oldFile
	said    []string
	strays  map[string][]oldFile
	named   map[string]string
	names   map[string]string
	from    map[string]bool
	planned map[string][]byte
	items   []*item
}

func newPlacing(c *conversion) *placing {
	return &placing{
		c: c, list: &oldList{dir: c.w.dir}, strays: map[string][]oldFile{},
		named: map[string]string{}, names: map[string]string{},
		from: map[string]bool{}, planned: map[string][]byte{},
	}
}

func (c *conversion) plan() error {
	p := newPlacing(c)
	for _, step := range []func() error{
		p.read, p.findStrays, p.chooseCopy, p.media, p.backups, p.deleted, p.defaults, p.rest, p.fit, p.finish,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func pathsIn(data []byte) []string {
	var v map[string]any
	if toml.Unmarshal(data, &v) != nil {
		return nil
	}
	var out []string
	mapPaths(v, func(key, value string) string {
		if key != "default" {
			out = append(out, value)
		}
		return value
	})
	slices.Sort(out)
	return out
}

func (p *placing) placeOf(rel string, data []byte) (string, bool) {
	if p.named[fold(rel)] != "" && !isTOML(rel) {
		if to := paths.NewMedia(rel); to != rel {
			return to, true
		}
	}
	return newPlace(rel, data)
}

func (p *placing) read() error {
	l := p.list
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := l.add("", e, false); err != nil {
			return err
		}
	}
	var named []string
	for i := range l.files {
		f := &l.files[i]
		top := topOf(f.rel)
		if _, ok := newPlace(f.rel, nil); !isTOML(f.rel) || !ok && top != "" && fold(f.rel) != oldChoice {
			continue
		}
		if f.data, err = os.ReadFile(l.abs(f.rel)); err != nil {
			return err
		}
		if slices.Contains([]string{"", "games", "kb7", "displaypad", "kept"}, top) {
			named = append(named, pathsIn(f.data)...)
		}
	}
	for _, v := range named {
		rel := path.Clean(strings.ReplaceAll(v, `\`, "/"))
		if paths.NewMedia(rel) == rel || !filepath.IsLocal(filepath.FromSlash(rel)) {
			continue
		}
		p.named[fold(rel)] = rel
		if topOf(rel) == "displaypad" {
			continue
		}
		if err := l.find(rel); err != nil {
			return err
		}
	}
	var own []byte
	for _, f := range l.files {
		if layout.IsRootLayout(f.rel) {
			p.c.roots = append(p.c.roots, Write{Rel: f.rel, Data: f.data})
			continue
		}
		to, ok := p.placeOf(f.rel, f.data)
		if !ok {
			continue
		}
		if live, err := p.isLive(f, to); err != nil {
			return err
		} else if live {
			continue
		}
		if f.data == nil {
			if f.data, err = os.ReadFile(l.abs(f.rel)); err != nil {
				return err
			}
		}
		if to == movedLayout {
			own = f.data
		}
		f.to = to
		p.files = append(p.files, f)
		p.from[fold(f.rel)] = true
	}
	p.c.layouts = slices.Clone(p.c.roots)
	p.c.roots = slices.DeleteFunc(p.c.roots, func(w Write) bool {
		return own != nil && fold(w.Rel) == movedLayout && bytes.Equal(w.Data, own)
	})
	return nil
}

func (p *placing) isLive(f oldFile, to string) (bool, error) {
	if f.keep {
		return false, nil
	}
	now, err := os.Stat(p.c.w.abs(f.rel))
	if err != nil {
		return false, err
	}
	next, err := os.Stat(p.c.w.abs(to))
	if notThere(err) {
		return false, nil
	}
	if err != nil || !os.SameFile(now, next) {
		return false, err
	}
	p.live = append(p.live, f)
	p.c.stays = append(p.c.stays, f.rel)
	from, into := path.Dir(f.rel), path.Dir(to)
	if from == "." {
		from, into = f.rel, to
	}
	line := fmt.Sprintf("configuration folder: %s stays where it is, because %s is a link to it", from, into)
	if !slices.Contains(p.said, line) {
		p.said = append(p.said, line)
		p.c.logf("%s", line)
	}
	return true, nil
}

func inDefaults(to string) bool {
	return strings.HasPrefix(to, paths.KB7.Defaults()+"/") || strings.HasPrefix(to, paths.G703.Defaults()+"/")
}

func inSet(to string) bool { return inDefaults(to) && !isKB7Marker(to) }

type defaultSet struct {
	dir    string
	from   string
	files  []oldFile
	beaten map[string][]oldFile
}

func (p *placing) sets() ([]defaultSet, error) {
	groups := map[string]map[string][]oldFile{}
	for _, f := range p.files {
		if inSet(f.to) {
			dir, from := path.Dir(f.to), path.Dir(f.rel)
			if groups[dir] == nil {
				groups[dir] = map[string][]oldFile{}
			}
			groups[dir][from] = append(groups[dir][from], f)
		}
	}
	var out []defaultSet
	for _, dir := range slices.Sorted(maps.Keys(groups)) {
		s := defaultSet{dir: dir, beaten: groups[dir]}
		best := -1
		for _, from := range slices.Sorted(maps.Keys(groups[dir])) {
			worth := 0
			if info := infoOf(groups[dir][from]); info != nil {
				_, same, err := p.look(dir+"/"+defaultsInfo, info.data)
				if err != nil {
					return nil, err
				}
				worth = 1
				if same {
					worth = 2
				}
			}
			if worth > best {
				best, s.from = worth, from
			}
		}
		s.files = groups[dir][s.from]
		delete(s.beaten, s.from)
		out = append(out, s)
	}
	return out, nil
}

func infoOf(set []oldFile) *oldFile {
	for i := range set {
		if fold(path.Base(set[i].to)) == defaultsInfo {
			return &set[i]
		}
	}
	return nil
}

func isKB7Marker(to string) bool {
	return path.Dir(to) == paths.KB7.Defaults() && isMarker(fold(path.Base(to)))
}

func (p *placing) findStrays() error {
	sets, err := p.sets()
	if err != nil {
		return err
	}
	for _, s := range sets {
		if infoOf(s.files) == nil {
			continue
		}
		entries, err := os.ReadDir(p.c.w.abs(s.dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return fold(e.Name()) == defaultsInfo }) {
			continue
		}
		var strays []oldFile
		another := false
		for _, e := range entries {
			rel := s.dir + "/" + e.Name()
			if e.IsDir() || tempName.MatchString(e.Name()) || isKB7Marker(rel) {
				continue
			}
			f, err := p.onDisk(rel)
			if err != nil {
				return err
			}
			twin := slices.IndexFunc(s.files, func(o oldFile) bool { return fold(o.to) == fold(rel) })
			if twin >= 0 && bytes.Equal(s.files[twin].data, f.data) {
				continue
			}
			strays = append(strays, f)
			another = another || twin >= 0
		}
		if p.c.held[s.dir] || len(strays) > 0 && !another {
			p.c.logHalves(s.from, s.dir)
			p.stay(s.files)
			for _, files := range s.beaten {
				p.stay(files)
			}
			continue
		}
		p.strays[s.dir] = strays
	}
	return nil
}

func (p *placing) stay(files []oldFile) {
	for _, f := range files {
		p.c.stays = append(p.c.stays, f.rel)
		delete(p.from, fold(f.rel))
		p.files = slices.DeleteFunc(p.files, func(o oldFile) bool { return o.rel == f.rel })
	}
}

func (p *placing) onDisk(rel string) (oldFile, error) {
	fi, err := os.Stat(p.c.w.abs(rel))
	if err != nil {
		return oldFile{}, err
	}
	data, err := os.ReadFile(p.c.w.abs(rel))
	return oldFile{rel: rel, data: data, at: fi.ModTime()}, err
}

func (c *conversion) copyNumbers() ([]int, error) {
	entries, err := os.ReadDir(c.w.abs(paths.Changed))
	if err != nil && !notThere(err) {
		return nil, err
	}
	var out []int
	for _, e := range entries {
		if m := copyName.FindStringSubmatch(fold(e.Name())); m != nil {
			n := 1
			if m[1] != "" {
				if n, err = strconv.Atoi(m[1]); err != nil {
					continue
				}
			}
			out = append(out, n)
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out, nil
}

func copyAt(n int) string {
	if n < 2 {
		return copyFolder
	}
	return fmt.Sprintf("%s-%d", copyFolder, n)
}

func (p *placing) copied(rel string) (data []byte, ok bool, err error) {
	numbers, err := p.c.copyNumbers()
	for _, n := range numbers {
		data, err := os.ReadFile(p.c.w.abs(copyAt(n) + "/" + rel))
		if !notThere(err) {
			return data, err == nil, err
		}
	}
	return nil, false, err
}

func (p *placing) chooseCopy() error {
	c := p.c
	numbers, err := c.copyNumbers()
	if err != nil {
		return err
	}
	newest := 0
	if len(numbers) > 0 {
		newest = numbers[0]
		copies, err := p.readCopy(copyAt(newest))
		if err != nil {
			return err
		}
		if copies != nil {
			c.into, c.copies = copyAt(newest), copies
			return nil
		}
	}
	c.into, c.copies = copyAt(newest+1), map[string][]byte{}
	return nil
}

func filesIn(root string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(at string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, at)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(at)
		files[filepath.ToSlash(rel)] = data
		return err
	})
	return files, err
}

func (p *placing) readCopy(into string) (map[string][]byte, error) {
	root := p.c.w.abs(into)
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return nil, err
	}
	copies, err := filesIn(root)
	if err != nil {
		return nil, err
	}
	all := map[string][]byte{}
	whole := true
	for _, f := range p.files {
		all[f.rel] = f.data
		_, ok := copies[f.rel]
		whole = whole && ok
	}
	for _, set := range p.strays {
		for _, f := range set {
			all[f.rel] = f.data
			_, ok := copies[f.rel]
			whole = whole && ok
		}
	}
	for _, w := range p.c.roots {
		all[w.Rel] = w.Data
	}
	part := true
	for rel, b := range copies {
		now, there := all[rel]
		switch {
		case there && !bytes.Equal(now, b):
			return nil, nil
		case !there && tempName.MatchString(path.Base(rel)):
			delete(copies, rel)
		case !there:
			part = false
		}
	}
	if !whole && !part {
		return nil, nil
	}
	if whole {
		p.c.roots = nil
	}
	return copies, nil
}

func (p *placing) look(to string, want []byte) (free, same bool, err error) {
	if b, ok := p.planned[fold(to)]; ok {
		return false, bytes.Equal(b, want), nil
	}
	if p.from[fold(to)] {
		return true, false, nil
	}
	fi, err := os.Stat(p.c.w.abs(to))
	if errors.Is(err, fs.ErrNotExist) {
		return true, false, nil
	}
	if err != nil || fi.IsDir() {
		return false, false, err
	}
	b, err := os.ReadFile(p.c.w.abs(to))
	return false, err == nil && bytes.Equal(b, want), err
}

func numbered(to string, n int) string {
	if n < 2 {
		return to
	}
	ext := path.Ext(to)
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(to, ext), n, ext)
}

func (p *placing) firstFree(to string, data []byte) (at string, free bool, err error) {
	for n := 1; ; n++ {
		at = numbered(to, n)
		free, same, err := p.look(at, data)
		if err != nil || free || same {
			return at, free, err
		}
	}
}

func (p *placing) add(f oldFile, to string, now []byte, rank int, order string, put, lost bool) *item {
	it := &item{
		move:  move{from: f.rel, to: to, old: f.data, new: now, at: f.at, rank: rank, put: put, keep: f.keep},
		raw:   now,
		order: order,
		lost:  lost,
	}
	p.items = append(p.items, it)
	if put {
		p.planned[fold(to)] = now
	}
	if isRewritten(f.rel) && bytes.Equal(now, f.data) {
		p.stillNames(f)
	}
	return it
}

func (p *placing) stillNames(f oldFile) {
	var still []string
	for _, v := range namedIn(f.data) {
		if to := p.rename("picture", v); to != v && to != paths.NewMedia(v) {
			still = append(still, v+", which is "+to+" now")
		}
	}
	if len(still) > 0 {
		p.c.logf("configuration folder: %s is not rewritten and still names %s", f.rel, strings.Join(still, ", and "))
	}
}

func (p *placing) name(rel, to string) {
	p.names[oldName(rel)] = to
	if _, ok := p.names[fold(rel)]; !ok {
		p.names[fold(rel)] = to
	}
}

func isMedia(to string) bool { return strings.HasPrefix(to, paths.Media+"/") }

func (p *placing) media() error {
	order := func(f oldFile) string {
		if topOf(f.rel) == "displaypad" {
			return "1" + f.rel
		}
		return "0" + f.rel
	}
	files := slices.Clone(p.files)
	sort.Slice(files, func(i, j int) bool { return order(files[i]) < order(files[j]) })
	for _, f := range files {
		if isTOML(f.rel) {
			continue
		}
		if !isMedia(f.to) {
			p.name(f.rel, f.to)
			continue
		}
		at, free, err := p.firstFree(f.to, f.data)
		if err != nil {
			return err
		}
		p.name(f.rel, at)
		p.add(f, at, f.data, rankMedia, order(f), free, false)
	}
	return p.missing()
}

func (p *placing) missing() error {
	for from, to := range p.c.known {
		p.name(from, to)
	}
	claimed := map[string]bool{}
	for _, it := range p.items {
		claimed[fold(it.to)] = true
	}
	for _, rel := range slices.Sorted(maps.Values(p.named)) {
		if _, ok := p.names[oldName(rel)]; ok || isTOML(rel) {
			continue
		}
		if _, err := os.Stat(p.c.w.abs(rel)); !notThere(err) {
			continue
		}
		to := paths.NewMedia(rel)
		data, known, err := p.copied(rel)
		if err != nil {
			return err
		}
		if known {
			at, free, err := p.firstFree(to, data)
			if err != nil {
				return err
			}
			if !free {
				p.name(rel, at)
				continue
			}
			for _, other := range paths.OldMedia(to) {
				data, known, err := p.copied(other)
				if err != nil {
					return err
				}
				if known && fold(other) != fold(rel) {
					_, same, err := p.look(to, data)
					if err != nil {
						return err
					}
					claimed[fold(to)] = claimed[fold(to)] || same
				}
			}
		}
		at := to
		for n, free := 2, false; claimed[fold(to)] && !free; n++ {
			at = numbered(to, n)
			if free, _, err = p.look(at, nil); err != nil {
				return err
			}
			free = free && !claimed[fold(at)]
		}
		p.name(rel, at)
	}
	return nil
}

func (p *placing) backups() error {
	for _, f := range p.files {
		if !strings.HasPrefix(f.to, paths.Changed+"/") {
			continue
		}
		at, free, err := p.firstFree(f.to, f.data)
		if err != nil {
			return err
		}
		p.add(f, at, f.data, rankBackup, f.rel, free, false)
	}
	return nil
}

func (p *placing) rename(key, value string) string {
	slashes := strings.ReplaceAll(value, `\`, "/")
	if key == "default" {
		if name, ok := strings.CutPrefix(slashes, paths.OldProfiles+"/"); ok {
			return layout.DefaultRel(name)
		}
		return value
	}
	clean := path.Clean(slashes)
	for _, k := range []string{oldName(clean), fold(clean)} {
		if to, ok := p.names[k]; ok {
			return to
		}
	}
	return paths.NewMedia(value)
}

func isRewritten(rel string) bool {
	return isTOML(rel) && slices.Contains([]string{"games", "profiles", "kb7", "displaypad", "kept"}, topOf(rel))
}

func (p *placing) content(rel string, data []byte) []byte {
	if fold(rel) == "kb7/.rewrite/root-layouts.txt" {
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if n := strings.TrimSpace(line); strings.EqualFold(n, "settings.toml") {
				lines[i] = strings.Replace(line, n, movedLayout, 1)
			}
		}
		return []byte(strings.Join(lines, "\n"))
	}
	if isRewritten(rel) {
		return retarget(data, p.rename)
	}
	return data
}

func (p *placing) deleted() error {
	groups := map[string][]oldFile{}
	var ids []string
	for _, f := range p.files {
		if in, ok := strings.CutPrefix(f.to, paths.Deleted+"/"); ok {
			id, _, _ := strings.Cut(in, "/")
			if groups[id] == nil {
				ids = append(ids, id)
			}
			groups[id] = append(groups[id], f)
		}
	}
	slices.Sort(ids)
	taken := map[string]bool{}
	for _, id := range ids {
		inner := func(f oldFile) string { return strings.TrimPrefix(f.to, paths.Deleted+"/"+id+"/") }
		into := ""
		for n := 1; into == ""; n++ {
			at := paths.Deleted + "/" + id
			if n > 1 {
				at = fmt.Sprintf("%s-%d", at, n)
			}
			fits := !taken[fold(at)]
			for _, f := range groups[id] {
				free, same, err := p.look(at+"/"+inner(f), p.content(f.rel, f.data))
				if err != nil {
					return err
				}
				fits = fits && (free || same)
			}
			if fits {
				into = at
			}
		}
		taken[fold(into)] = true
		for _, f := range groups[id] {
			now := p.content(f.rel, f.data)
			to := into + "/" + inner(f)
			free, same, err := p.look(to, now)
			if err != nil {
				return err
			}
			order := id + "/0" + f.rel
			if path.Dir(inner(f)) == paths.Profiles {
				order = id + "/1" + f.rel
			}
			p.add(f, to, now, rankDeleted, order, free, !free && !same)
		}
	}
	return nil
}

func deviceOrder(dir, name string) string {
	if fold(name) == defaultsInfo {
		return dir + "\x001" + name
	}
	return dir + "\x000" + name
}

func (p *placing) defaults() error {
	put := func(f oldFile, free, same, whole bool) {
		if whole {
			free = !same
		}
		p.add(f, f.to, f.data, rankDevice, deviceOrder(path.Dir(f.rel), path.Base(f.rel)), free, !free && !same)
	}
	for _, f := range p.files {
		if isKB7Marker(f.to) {
			free, same, err := p.look(f.to, f.data)
			if err != nil {
				return err
			}
			put(f, free, same, false)
		}
	}
	sets, err := p.sets()
	if err != nil {
		return err
	}
	for _, s := range sets {
		info := infoOf(s.files)
		var want []byte
		if info != nil {
			want = info.data
		}
		unfinished, match, err := p.look(s.dir+"/"+defaultsInfo, want)
		if err != nil {
			return err
		}
		type place struct{ free, same bool }
		places := make([]place, len(s.files))
		fits := unfinished || info != nil && match
		for i, f := range s.files {
			at := &places[i]
			if at.free, at.same, err = p.look(f.to, f.data); err != nil {
				return err
			}
			fits = fits && (unfinished || at.free || at.same)
		}
		for _, f := range p.strays[s.dir] {
			drop := !slices.ContainsFunc(s.files, func(o oldFile) bool { return fold(o.to) == fold(f.rel) })
			p.add(f, f.rel, nil, rankDevice, deviceOrder(s.from, path.Base(f.rel)), drop, false).drop = drop
		}
		for i, f := range s.files {
			put(f, places[i].free && fits, places[i].same, unfinished && info != nil)
		}
		for _, from := range slices.Sorted(maps.Keys(s.beaten)) {
			for _, f := range s.beaten[from] {
				p.add(f, f.to, f.data, rankDevice, deviceOrder(from, path.Base(f.rel)), false, false)
			}
			p.c.logf("configuration folder: the default settings in %s are not used, the ones in %s are; they are in %s", from, s.from, p.c.into)
		}
	}
	return nil
}

func splitPad(data []byte) (settings, buttons []byte, ok bool) {
	f, err := layout.DecodePadFile(data)
	if err != nil || len(f.Buttons) == 0 {
		return nil, nil, false
	}
	settings, err = (&layout.PadSettings{
		Brightness: f.Brightness, LockPicture: f.LockPicture,
		LockPictureZoom: f.LockPictureZoom, LockPictureX: f.LockPictureX, LockPictureY: f.LockPictureY,
	}).Encode()
	if err != nil {
		return nil, nil, false
	}
	buttons, err = (&layout.PadFile{Buttons: f.Buttons}).Encode()
	return settings, buttons, err == nil
}

func (p *placing) rest() error {
	for _, f := range p.live {
		if isRewritten(f.rel) {
			p.stillNames(f)
		}
	}
	put := func(f oldFile, to string, now, raw []byte) error {
		free, same, err := p.look(to, now)
		if err != nil {
			return err
		}
		rank, order := rankTOML, "0"+f.rel
		switch {
		case !isTOML(f.rel):
			rank, order = rankDevice, deviceOrder(path.Dir(f.rel), path.Base(f.rel))
		case to == paths.SettingsFile:
			rank = rankSettings
		case fold(to) == oldChoice:
			rank = rankLast
		case isEvidence(f.rel, f.data):
			order = "1" + f.rel
		}
		p.add(f, to, now, rank, order, free, !free && !same).raw = raw
		return nil
	}
	for _, f := range p.files {
		if isMedia(f.to) || inDefaults(f.to) || strings.HasPrefix(f.to, "backup/") {
			continue
		}
		now := p.content(f.rel, f.data)
		if f.to == paths.DisplayPad.Settings() {
			if settings, buttons, ok := splitPad(now); ok {
				settings, buttons = p.content(f.rel, settings), p.content(f.rel, buttons)
				rawSettings, rawButtons, _ := splitPad(f.data)
				if err := put(f, f.to, settings, rawSettings); err != nil {
					return err
				}
				if err := put(f, paths.DisplayPad.Profiles()+"/settings.toml", buttons, rawButtons); err != nil {
					return err
				}
				continue
			}
		}
		if err := put(f, f.to, now, f.data); err != nil {
			return err
		}
	}
	return nil
}

func (p *placing) ownProfiles() (bool, error) {
	entries, err := os.ReadDir(p.c.w.abs(paths.Profiles))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		rel := paths.Profiles + "/" + e.Name()
		if e.IsDir() || !isTOML(rel) || p.from[fold(rel)] {
			continue
		}
		data, err := os.ReadFile(p.c.w.abs(rel))
		if err != nil {
			return false, err
		}
		if !slices.ContainsFunc(p.items, func(it *item) bool { return fold(it.to) == fold(rel) && bytes.Equal(it.new, data) }) {
			return true, nil
		}
	}
	return false, nil
}

func (p *placing) load(files map[string][]byte) (refused, err error) {
	_, err = layout.LoadWith(p.c.w.dir, files)
	if err == nil {
		_, err = layout.LoadPad(p.c.w.dir, files)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return err, nil
}

func (p *placing) fit() error {
	own, err := p.ownProfiles()
	if err != nil || !own {
		return err
	}
	files := map[string][]byte{}
	for _, f := range p.files {
		switch fold(f.rel) {
		case paths.SettingsFile:
			files[paths.SettingsFile] = nil
		case oldChoice:
			files[paths.Profiles+"/"+path.Base(f.rel)] = nil
		}
	}
	if refused, err := p.load(files); err != nil || refused != nil {
		return err
	}
	var games, choice, others []*item
	for _, it := range p.items {
		switch {
		case it.rank < rankTOML || strings.HasPrefix(it.to, layout.RewriteFolder+"/"):
		case it.to == paths.SettingsFile:
			choice = append(choice, it)
		case path.Dir(it.to) == paths.Profiles:
			games = append(games, it)
		default:
			others = append(others, it)
		}
	}
	order := func(it *item) string {
		if fold(it.to) == paths.DesktopFile {
			return ""
		}
		return fold(it.to)
	}
	sort.SliceStable(games, func(i, j int) bool { return order(games[i]) < order(games[j]) })
	out := map[string]bool{}
	try := func(unit []*item, why error) (bool, error) {
		with := map[string][]byte{}
		for rel, b := range files {
			with[rel] = b
		}
		some := false
		for _, it := range unit {
			if it.put {
				with[it.to], some = it.raw, true
			}
		}
		if why == nil && some {
			refused, err := p.load(with)
			if err != nil {
				return false, err
			}
			why = refused
		}
		if why == nil {
			files = with
			return true, nil
		}
		for _, it := range unit {
			if it.put {
				it.put = false
				delete(p.planned, fold(it.to))
				p.c.logf("configuration folder: %s is not used, it does not fit beside the game profiles that are there: %v; it is in %s", it.from, why, p.c.into)
			}
		}
		return false, nil
	}
	for _, g := range games {
		unit := []*item{g}
		name := fold(path.Base(g.to))
		others = slices.DeleteFunc(others, func(it *item) bool {
			mine := fold(it.to) == layout.KB7ProfilesFolder+"/"+name || fold(it.to) == layout.PadProfilesFolder+"/"+name
			if mine {
				unit = append(unit, it)
			}
			return mine
		})
		var why error
		if g.lost {
			why = fmt.Errorf("%s was there already", g.to)
		}
		ok, err := try(unit, why)
		if err != nil {
			return err
		}
		out[fold(g.to)] = !ok
	}
	for _, it := range choice {
		var why error
		if f, err := layout.DecodeProfilesFile(it.new); err == nil && out[fold(f.Default)] {
			why = fmt.Errorf("%s is not used", f.Default)
		}
		if _, err := try([]*item{it}, why); err != nil {
			return err
		}
	}
	for _, it := range others {
		var why error
		dir, game := fold(path.Dir(it.to)), paths.Profiles+"/"+path.Base(it.to)
		if (dir == layout.KB7ProfilesFolder || dir == layout.PadProfilesFolder) && out[fold(game)] {
			why = fmt.Errorf("%s is not used", game)
		}
		if _, err := try([]*item{it}, why); err != nil {
			return err
		}
	}
	return nil
}

func (p *placing) finish() error {
	c := p.c
	targets, taken := map[string]bool{}, map[string]bool{}
	for _, rel := range c.stays {
		taken[rel] = true
	}
	for _, it := range p.items {
		taken[it.from] = true
		if it.put {
			targets[fold(it.to)] = true
		}
		if it.lost {
			c.logf("configuration folder: %s is not used, %s was there already", it.from, it.to)
		}
	}
	sort.SliceStable(p.items, func(i, j int) bool {
		a, b := p.items[i], p.items[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		return a.order < b.order
	})
	last := -1
	for i, it := range p.items {
		it.keep = it.keep || targets[fold(it.from)]
		if !it.keep && isEvidence(it.from, it.old) {
			last = i
		}
	}
	if last >= 0 {
		it := p.items[last]
		p.items = append(slices.Delete(p.items, last, last+1), it)
	}
	for _, it := range p.items {
		c.moves = append(c.moves, it.move)
	}
	var plain, telling []string
	for _, link := range p.list.links {
		used, tells := false, false
		for _, m := range c.moves {
			if strings.HasPrefix(m.from, link+"/") {
				used = true
				tells = tells || isEvidence(m.from, m.old)
			}
		}
		switch {
		case tells:
			telling = append(telling, link)
		case used:
			plain = append(plain, link)
		}
	}
	c.links = append(plain, telling...)
	left, err := p.list.left(taken)
	for _, rel := range left {
		c.logf("configuration folder: %s stays where it is, Commander does not know it", rel)
	}
	return err
}
