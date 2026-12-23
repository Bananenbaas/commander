// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/g703"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

type call struct{ op, path string }

type stopped struct{}

type faulty struct {
	calls []call
	at    int
	kind  string
	crash bool
	stuck string
}

func (f *faulty) writer(dir string) *writer {
	w := newWriter(dir)
	do := func(op, path string, work, half func() error) error {
		f.calls = append(f.calls, call{op, path})
		refused := error(&fs.PathError{Op: op, Path: path, Err: errors.New("refused")})
		if op == "rename" {
			refused = &os.LinkError{Op: op, Old: path + ".old", New: path, Err: errors.New("refused")}
		}
		if op == "remove" && path == f.stuck {
			return refused
		}
		if len(f.calls) != f.at {
			return work()
		}
		switch f.kind {
		case "after":
			if err := work(); err != nil {
				return err
			}
		case "half":
			if err := half(); err != nil {
				return err
			}
		}
		if f.crash {
			panic(stopped{})
		}
		if op == "remove" && f.kind == "before" {
			f.stuck = path
		}
		return refused
	}
	w.writeFile = func(path string, data []byte) error {
		write := func(data []byte) func() error { return func() error { return os.WriteFile(path, data, 0o644) } }
		return do("write", path, write(data), write(data[:len(data)/2]))
	}
	w.rename = func(from, to string) error {
		return do("rename", to, func() error { return os.Rename(from, to) }, nil)
	}
	w.remove = func(path string) error {
		return do("remove", path, func() error { return os.Remove(path) }, nil)
	}
	return w
}

func (f *faulty) convert(dir string) (log []string, crashed bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(stopped); !ok {
				panic(r)
			}
			crashed = true
		}
	}()
	c := newConversion(f.writer(dir), func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) })
	err = c.run()
	return log, false, err
}

func kindsOf(op string) []string {
	if op == "write" {
		return []string{"before", "half", "after"}
	}
	return []string{"before", "after"}
}

func withoutWaiting(t *testing.T) {
	t.Helper()
	old := removeWait
	removeWait = func(time.Duration) {}
	t.Cleanup(func() { removeWait = old })
}

func treeOf(t *testing.T, dir string) (files map[string]string, folders []string) {
	t.Helper()
	files = map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir || d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			folders = append(folders, filepath.ToSlash(rel))
			return nil
		}
		data, err := os.ReadFile(p)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files, folders
}

func finishedTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files, _ := treeOf(t, dir)
	for rel := range files {
		if tempName.MatchString(path.Base(rel)) {
			delete(files, rel)
		}
	}
	return files
}

func nothingLost(t *testing.T, what, dir string, files map[string]string) {
	t.Helper()
	now, _ := treeOf(t, dir)
	for rel, data := range files {
		if now[rel] != data && now[firstCopy+"/"+rel] != data {
			t.Errorf("%s: %s is neither in its old place nor in the copy", what, rel)
		}
	}
	for from, to := range map[string]string{"defaults/": "devices/kb7/defaults/", "g703/defaults/": "devices/g703/defaults/"} {
		if _, ok := files[from+defaultsInfo]; !ok {
			continue
		}
		complete := func(place string) bool {
			for rel, data := range files {
				name, ok := strings.CutPrefix(rel, from)
				if ok && !strings.Contains(name, "/") && !isMarker(name) && now[place+name] != data {
					return false
				}
			}
			return true
		}
		if !complete(from) && !complete(to) && !complete(firstCopy+"/"+from) {
			t.Errorf("%s: no complete set of %s", what, from)
		}
	}
}

func reference(t *testing.T, files map[string]string) (calls []call, tree map[string]string) {
	t.Helper()
	dir := folder(t, files)
	f := &faulty{}
	if _, _, err := f.convert(dir); err != nil {
		t.Fatal(err)
	}
	if old, err := IsOldFolder(dir, nil); err != nil || old {
		t.Fatalf("IsOldFolder after the conversion = %v, %v", old, err)
	}
	for i := range f.calls {
		rel, err := filepath.Rel(dir, f.calls[i].path)
		if err != nil {
			t.Fatal(err)
		}
		f.calls[i].path = filepath.ToSlash(rel)
	}
	tree, _ = treeOf(t, dir)
	return f.calls, tree
}

func sameAgain(t *testing.T, dir string) func() string {
	t.Helper()
	files, folders := treeOf(t, dir)
	return func() string {
		again := folder(t, files)
		for _, rel := range folders {
			if err := os.MkdirAll(filepath.Join(again, filepath.FromSlash(rel)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		return again
	}
}

func crashEverywhere(t *testing.T, files map[string]string, stride int) {
	t.Helper()
	calls, want := reference(t, files)
	for i, c := range calls {
		n := i + 1
		kinds := []string{"after"}
		if c.op == "write" || n == 1 {
			kinds = kindsOf(c.op)
		}
		for _, kind := range kinds {
			t.Run(fmt.Sprintf("%d %s", n, kind), func(t *testing.T) {
				t.Parallel()
				dir := folder(t, files)
				if _, stop, err := (&faulty{at: n, kind: kind, crash: true}).convert(dir); !stop {
					t.Fatalf("it did not stop: %v", err)
				}
				nothingLost(t, "stopped", dir, files)
				crashed := sameAgain(t, dir)
				second := &faulty{}
				if _, _, err := second.convert(dir); err != nil {
					t.Fatal(err)
				}
				sameTree(t, "the second run", finishedTree(t, dir), want)
				if kind != "after" {
					return
				}
				for m := 1 + n%stride; m <= len(second.calls) && !t.Failed(); m += stride {
					again := []string{"before", "after"}[(n+m)%2]
					if second.calls[m-1].op == "write" && (n+m)%3 == 0 {
						again = "half"
					}
					what := fmt.Sprintf("stopped again at %d %s", m, again)
					dir := crashed()
					if _, stop, err := (&faulty{at: m, kind: again, crash: true}).convert(dir); !stop {
						t.Fatalf("%s: it did not stop: %v", what, err)
					}
					nothingLost(t, what, dir, files)
					if _, _, err := (&faulty{}).convert(dir); err != nil {
						t.Fatal(err)
					}
					sameTree(t, what, finishedTree(t, dir), want)
				}
			})
		}
	}
}

func fewerFiles(files map[string]string) map[string]string {
	out := map[string]string{}
	most := regexp.MustCompile(`^defaults/([^/]*\.(bin|toml)|replaced-.*)$|^backgrounds/dusk|^backup/(games|kb7-3|sc)-|^(games|kb7/profiles)/testy`)
	for rel, data := range files {
		if !most.MatchString(rel) {
			out[rel] = data
		}
	}
	return out
}

func picturesOf(t *testing.T, files map[string]string, rel string) []string {
	t.Helper()
	var f struct {
		Button []struct{ Symbol, Picture string }
		Lock   string `toml:"lock_picture"`
	}
	if err := toml.Unmarshal([]byte(files[rel]), &f); err != nil {
		t.Fatal(err)
	}
	named := []string{f.Lock}
	for _, b := range f.Button {
		named = append(named, b.Symbol, b.Picture)
	}
	var out []string
	for _, p := range named {
		if p == "" {
			continue
		}
		data, ok := files[strings.ReplaceAll(p, `\`, "/")]
		if !ok {
			t.Errorf("%s names %s, which is not there", rel, p)
		}
		out = append(out, data)
	}
	return out
}

func TestConvert(t *testing.T) {
	files := realOldFiles(t, nil)
	dir := folder(t, files)
	at := time.Date(2026, 11, 3, 10, 20, 30, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "kept", "elite", "games", "elite.toml"), at, at); err != nil {
		t.Fatal(err)
	}
	var log []string
	logf := func(format string, a ...any) { log = append(log, fmt.Sprintf(format, a...)) }
	if err := Convert(dir, logf); err != nil {
		t.Fatal(err)
	}
	o := outcomeOf(t, dir, nil)
	moved := map[string]string{}
	want := map[string]string{}
	for rel, data := range files {
		if strings.HasPrefix(rel, "plugins/") || strings.HasPrefix(rel, ".") {
			want[rel] = data
		} else {
			moved[rel] = data
		}
	}
	sameTree(t, "the copy", o.copied, moved)
	c, _ := planOf(t, folder(t, files))
	for _, m := range c.moves {
		want[m.to] = string(m.new)
	}
	sameTree(t, "the folder", o.tree, want)
	if line := fmt.Sprintf("configuration folder: converted to the new layout, %d files; the old ones are in %s", len(moved), firstCopy); !slices.Equal(log, []string{line}) {
		t.Errorf("log = %q, want %q", log, line)
	}
	if _, folders := treeOf(t, dir); slices.ContainsFunc(folders, func(rel string) bool {
		return slices.Contains([]string{"games", "kb7", "g703", "displaypad", "defaults", "kept", "pictures", "symbols", "backgrounds"}, rel)
	}) {
		t.Errorf("folders = %v", folders)
	}
	if fi, err := os.Stat(filepath.Join(dir, "backup", "deleted", "elite", "profiles", "elite.toml")); err != nil || !fi.ModTime().Equal(at) {
		t.Errorf("the time of the deleted game profile: %v, %v", fi, err)
	}
	some := 0
	for rel := range moved {
		if top := topOf(rel); isTOML(rel) && (top == "kb7" || top == "displaypad" || top == "kept") {
			to, _ := newPlace(rel, []byte(files[rel]))
			before := picturesOf(t, files, rel)
			some += len(before)
			if after := picturesOf(t, o.tree, to); !slices.Equal(after, before) {
				t.Errorf("%s: other pictures than %s", to, rel)
			}
		}
	}
	if some != 6 {
		t.Errorf("%d pictures compared, want 6", some)
	}
	if cfg := loads(t, dir); cfg.Desktop == nil || cfg.Desktop.Name != "SC" || len(cfg.Games) != 3 || len(cfg.Profiles) != 3 {
		t.Errorf("default %+v, games %+v, %d profiles", cfg.Desktop, cfg.Games, len(cfg.Profiles))
	}
	if kept := listKept(t, dir); len(kept) != 1 || kept[0].Name != "Elite" {
		t.Errorf("deleted = %+v", kept)
	}

	fresh := t.TempDir()
	taken := defaults.Info{Taken: at, Version: "0.3.0", Kind: defaults.KindFactory}
	if err := defaults.Save(fresh, defaults.Builtin(), taken); err != nil {
		t.Fatal(err)
	}
	wantSet, _, err := defaults.Load(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if s, info, err := defaults.Load(dir); err != nil || info.Kind != defaults.KindFactory || !reflect.DeepEqual(s, wantSet) {
		t.Errorf("the KB7's defaults: %+v, %v", info, err)
	}
	if s, _, err := mouse.LoadDefaults(dir); err != nil || !bytes.Equal(s.Directory, bytes.Repeat([]byte{3}, g703.SectorSize)) || len(s.Sectors) != 1 {
		t.Errorf("the G703's defaults: %v", err)
	}

	before := snapshot(t, dir)
	f := &faulty{}
	newSaveWriter = f.writer
	t.Cleanup(func() { newSaveWriter = newWriter })
	log = nil
	if err := Convert(dir, logf); err != nil || len(f.calls) != 0 || len(log) != 0 {
		t.Errorf("the second run: %v, calls %v, log %q", err, f.calls, log)
	}
	sameTree(t, "after the second run", snapshot(t, dir), before)
}

func TestConvertLeavesOtherFoldersAlone(t *testing.T) {
	for _, files := range []map[string]string{nil, {"games/doom.txt": "x", "backup/letter.docx": "x"}, {"settings.toml": "", "profiles/sc.toml": gameSC}} {
		dir := folder(t, files)
		if err := Convert(dir, t.Logf); err != nil {
			t.Error(err)
		}
		sameTree(t, "tree", snapshot(t, dir), files)
	}
	none := filepath.Join(t.TempDir(), "none")
	if err := Convert(none, t.Logf); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(none); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder was made: %v", err)
	}
}

func TestConvertCrash(t *testing.T) {
	crashEverywhere(t, fewerFiles(realOldFiles(t, nil)), 47)
}

func TestConvertOverlap(t *testing.T) {
	withoutWaiting(t)
	for name, files := range map[string]map[string]string{
		"settings": settingsFolder(),
		"mixed": mixedFolder(map[string]string{
			"games/other.toml": gameSC, "displaypad/other.toml": padButton, "profiles/settings.toml": "default = \"games/elite.toml\"\n",
		}),
		"unfinished defaults": together(mouseSet("g703/defaults/", "old"), unfinishedMouseSet(), map[string]string{"defaults/rest": "asis\n"}),
		"one file for two":    {"displaypad/settings.toml": "brightness = 40\n" + padButton, "games/settings.toml": "name =", "games/bad.toml": "x"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			crashEverywhere(t, files, 3)
		})
	}
}

func TestConvertFails(t *testing.T) {
	withoutWaiting(t)
	for name, files := range map[string]map[string]string{"real": fewerFiles(realOldFiles(t, nil)), "settings": settingsFolder(), "mixed": mixedFolder(nil)} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			calls, want := reference(t, files)
			_, folders := treeOf(t, folder(t, files))
			for i, c := range calls {
				for _, kind := range kindsOf(c.op) {
					t.Run(fmt.Sprintf("%d %s", i+1, kind), func(t *testing.T) {
						t.Parallel()
						dir := folder(t, files)
						log, _, err := (&faulty{at: i + 1, kind: kind}).convert(dir)
						_, isFile := files[c.path]
						switch {
						case c.op != "remove":
							var pe *fs.PathError
							if !errors.As(err, &pe) || !strings.HasPrefix(pe.Path, dir) {
								t.Errorf("error = %#v", err)
							}
							now, nowFolders := treeOf(t, dir)
							for rel := range now {
								if in, ok := strings.CutPrefix(rel, firstCopy+"/"); ok {
									if now[rel] != files[in] {
										t.Errorf("the copy of %s differs", in)
									}
									delete(now, rel)
								}
							}
							sameTree(t, "undone", now, files)
							for _, rel := range nowFolders {
								if !slices.Contains(folders, rel) && !strings.HasPrefix(firstCopy+"/", rel+"/") && !strings.HasPrefix(rel, firstCopy+"/") {
									t.Errorf("the folder %s is still there", rel)
								}
							}
						case isFile && kind == "before":
							var pe *fs.PathError
							if !errors.As(err, &pe) || pe.Path != filepath.Join(dir, filepath.FromSlash(c.path)) {
								t.Errorf("error = %#v", err)
							}
							nothingLost(t, "failed", dir, files)
						case isFile:
							if err != nil {
								t.Error(err)
							}
						case c.path == conversionStarted:
							if err != nil || kind == "before" && !strings.Contains(strings.Join(log, "\n"), "configuration folder: "+c.path+" was not removed: ") {
								t.Errorf("error %v, log %q", err, log)
							}
							if old, err := IsOldFolder(dir, nil); err != nil || old {
								t.Errorf("IsOldFolder = %v, %v", old, err)
							}
						default:
							if err != nil || !strings.Contains(strings.Join(log, "\n"), "configuration folder: the empty folder "+c.path+" was not removed: ") {
								t.Errorf("error %v, log %q", err, log)
							}
							again := &faulty{}
							if _, _, err := again.convert(dir); err != nil || len(again.calls) != 0 {
								t.Errorf("the next run: %v, calls %v", err, again.calls)
							}
						}
						if _, _, err := (&faulty{}).convert(dir); err != nil {
							t.Error(err)
						}
						now, _ := treeOf(t, dir)
						sameTree(t, "the next run", now, want)
					})
				}
			}
		})
	}
}

func TestFailingAgainAndAgainMakesOneCopy(t *testing.T) {
	withoutWaiting(t)
	files := settingsFolder()
	_, want := reference(t, files)
	dir := folder(t, files)
	for _, at := range []int{3, 6, 20, 1, 2, 9, 4, 1, 6, 12} {
		if _, _, err := (&faulty{at: at, kind: "before"}).convert(dir); err == nil {
			t.Fatalf("no error at %d", at)
		}
		if got := names(t, filepath.Join(dir, "backup", "changed")); !slices.Equal(got, []string{"before-conversion"}) {
			t.Fatalf("copies: %v", got)
		}
	}
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", finishedTree(t, dir), want)
}

func TestConvertRemovesOnlyWhatItCopied(t *testing.T) {
	withoutWaiting(t)
	files := map[string]string{"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC}

	dir := folder(t, files)
	w := newWriter(dir)
	w.writeFile = func(path string, data []byte) error { return os.WriteFile(path, bytes.ToUpper(data), 0o644) }
	c := newConversion(w, t.Logf)
	var pe *fs.PathError
	if err := c.run(); !errors.As(err, &pe) || !strings.HasSuffix(filepath.ToSlash(pe.Path), firstCopy+"/games/desktop.toml") {
		t.Errorf("a copy that differs: %v", err)
	}
	sameTree(t, "a copy that differs", snapshot(t, dir), files)

	dir = folder(t, files)
	w = newWriter(dir)
	w.rename = func(from, to string) error {
		if filepath.Base(filepath.Dir(to)) == "profiles" {
			mustWrite(t, filepath.Join(dir, "games", "sc.toml"), []byte(gameElite))
		}
		return os.Rename(from, to)
	}
	c = newConversion(w, t.Logf)
	if err := c.run(); !errors.As(err, &pe) || pe.Path != filepath.Join(dir, "games", "sc.toml") {
		t.Errorf("a file that changed: %v", err)
	}
	if got := snapshot(t, dir)["games/sc.toml"]; got != gameElite {
		t.Errorf("games/sc.toml = %q", got)
	}
}

func TestRemovingIsTriedForThreeSeconds(t *testing.T) {
	old := removeWait
	t.Cleanup(func() { removeWait = old })
	var waited time.Duration
	removeWait = func(d time.Duration) { waited += d }
	dir := folder(t, map[string]string{"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC})
	stuck := filepath.Join(dir, "games", "sc.toml")
	if _, _, err := (&faulty{stuck: stuck}).convert(dir); err == nil {
		t.Error("no error")
	}
	if waited != 3*time.Second {
		t.Errorf("waited %v", waited)
	}
}

func TestConvertWithLinks(t *testing.T) {
	withoutWaiting(t)
	away := folder(t, map[string]string{"games/desktop.toml": gameDesktop, "deep/a.png": "1", "deep/b.png": "2", "own/x.toml": gameSC})
	linkFolder(t, filepath.Join(away, "own"), filepath.Join(away, "games", "inner"))
	awayBefore, _ := treeOf(t, away)
	button := func(p string) string {
		return "[[button]]\npage = 1\nposition = 0\npicture = \"" + p + "\"\naction = [\"A\"]\n"
	}
	for name, v := range map[string]struct{ links, files, want map[string]string }{
		"games and pictures": {
			map[string]string{"games": "games", "pictures/deep": "deep"},
			map[string]string{"kb7/profiles/desktop.toml": button("pictures/deep/a.png"), "pictures/c.png": "3"},
			map[string]string{"profiles/desktop.toml": gameDesktop, "devices/kb7/profiles/desktop.toml": button("media/pictures/deep/a.png"), "media/pictures/c.png": "3", "media/pictures/deep/a.png": "1"},
		},
		"only pictures": {
			map[string]string{"pictures": "deep"},
			map[string]string{"kb7/profiles/desktop.toml": button("pictures/a.png")},
			map[string]string{"devices/kb7/profiles/desktop.toml": button("media/pictures/a.png"), "media/pictures/a.png": "1", "media/pictures/b.png": "2"},
		},
		"only games": {
			map[string]string{"games": "games"},
			map[string]string{"plugins/settings.toml": ""},
			map[string]string{"plugins/settings.toml": "", "profiles/desktop.toml": gameDesktop},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			setup := func() string {
				dir := folder(t, v.files)
				for at, to := range v.links {
					p := filepath.Join(dir, filepath.FromSlash(at))
					if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
						t.Fatal(err)
					}
					linkFolder(t, filepath.Join(away, to), p)
				}
				return dir
			}
			check := func(what, dir string) {
				t.Helper()
				now := finishedTree(t, dir)
				for rel := range now {
					if strings.HasPrefix(rel, firstCopy+"/") {
						delete(now, rel)
					}
				}
				sameTree(t, what, now, v.want)
				for at := range v.links {
					if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(at))); !errors.Is(err, fs.ErrNotExist) {
						t.Errorf("%s: the link %s is still there: %v", what, at, err)
					}
				}
				after, _ := treeOf(t, away)
				sameTree(t, what+", behind the links", after, awayBefore)
			}
			dir := setup()
			f := &faulty{}
			if _, _, err := f.convert(dir); err != nil {
				t.Fatal(err)
			}
			check("converted", dir)
			for n := range f.calls {
				for _, crash := range []bool{true, false} {
					what := fmt.Sprintf("stopped after %d, crash %v", n+1, crash)
					dir := setup()
					(&faulty{at: n + 1, kind: "after", crash: crash}).convert(dir)
					if _, _, err := (&faulty{}).convert(dir); err != nil {
						t.Fatalf("%s: %v", what, err)
					}
					check(what, dir)
				}
				if _, ok := v.files["pictures/c.png"]; !ok || n%8 != 0 {
					continue
				}
				dir := setup()
				(&faulty{at: n + 1, kind: "after", crash: true}).convert(dir)
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(conversionStarted))); err != nil || f.calls[n].path == conversionStarted {
					continue
				}
				if old, err := IsOldFolder(dir, nil); err != nil || !old {
					continue
				}
				change(t, dir, map[string]string{"pictures/c.png": "4"})
				if _, _, err := (&faulty{}).convert(dir); err != nil {
					t.Fatal(err)
				}
				now := asConverted(t, dir)
				if now["media/pictures/c.png"] != "4" || now["profiles/desktop.toml"] != gameDesktop || now["media/pictures/deep/a.png"] != "1" || len(now) != len(v.want) {
					t.Errorf("changed after %d: %v", n+1, keys(now))
				}
				after, _ := treeOf(t, away)
				sameTree(t, "changed, behind the links", after, awayBefore)
			}
		})
	}
}

func TestConvertWithALinkedFile(t *testing.T) {
	away := folder(t, map[string]string{"settings.toml": "[screen]\noff_after = 5\n"})
	dir := folder(t, map[string]string{"kb7/profiles/desktop.toml": kb7Button})
	if err := os.Symlink(filepath.Join(away, "settings.toml"), filepath.Join(dir, "kb7", "settings.toml")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if err := Convert(dir, t.Logf); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", outcomeOf(t, dir, nil).tree, map[string]string{"devices/kb7/profiles/desktop.toml": kb7Button, "devices/kb7/settings.toml": "[screen]\noff_after = 5\n"})
	if _, err := os.Lstat(filepath.Join(dir, "kb7")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("kb7 is still there: %v", err)
	}
	sameTree(t, "behind the link", snapshot(t, away), map[string]string{"settings.toml": "[screen]\noff_after = 5\n"})
}

func TestGoBack(t *testing.T) {
	for name, v := range map[string]struct {
		files map[string]string
		save  bool
		stuck string
	}{
		"the real folder":           {files: realOldFiles(t, nil)},
		"a conversion that stopped": {stuck: "pictures/a.png", files: finishedFolder()},
		"a root layout":             {files: settingsFolder()},
		"a root layout, now rewritten": {save: true, files: map[string]string{
			"settings.toml": "profile = 0\n" + kb7Button, "sc.toml": "profile = 1\n" + kb7Button, "games/desktop.toml": gameDesktop, "games/sc.toml": gameSC,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, away := folder(t, v.files), t.TempDir()
			if v.stuck != "" {
				withoutWaiting(t)
				if _, _, err := (&faulty{stuck: filepath.Join(dir, filepath.FromSlash(v.stuck))}).convert(dir); err == nil {
					t.Fatal("no error")
				}
			} else if err := Convert(dir, t.Logf); err != nil {
				t.Fatal(err)
			}
			if v.save {
				rewriteNow(t, dir, 0)
				if _, err := os.Stat(filepath.Join(dir, movedLayout)); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("%s was not rewritten: %v", movedLayout, err)
				}
			}
			old := snapshot(t, filepath.Join(dir, filepath.FromSlash(firstCopy)))
			out := []string{"profiles", "devices", "media", "settings.toml", conversionStarted}
			if _, ok := old["settings.toml"]; ok {
				out = append(out, movedLayout)
			}
			for _, rel := range out {
				if err := os.Rename(filepath.Join(dir, rel), filepath.Join(away, path.Base(rel))); err != nil && !errors.Is(err, fs.ErrNotExist) {
					t.Fatal(err)
				}
			}
			for rel, data := range old {
				p := filepath.Join(dir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				mustWrite(t, p, []byte(data))
			}
			now := snapshot(t, dir)
			for rel := range now {
				if strings.HasPrefix(rel, "backup/changed/") || strings.HasPrefix(rel, "backup/deleted/") {
					delete(now, rel)
				}
			}
			sameTree(t, "gone back", now, v.files)
			if v.stuck == "" {
				return
			}
			with := map[string]string{
				"games/sc.toml": removed, "kb7/profiles/sc.toml": removed,
				"games/new.toml": strings.NewReplacer("SC", "New", "sc.exe", "new.exe").Replace(gameSC),
			}
			change(t, dir, with)
			if err := Convert(dir, t.Logf); err != nil {
				t.Fatal(err)
			}
			sameTree(t, "converted again", asConverted(t, dir), convertedFrom(t, changed(v.files, with)))
			loads(t, dir)
		})
	}
}
