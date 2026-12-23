// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

const (
	oldDesktop    = "name = \"Desktop\"\n[devices]\nkb7 = 0\n"
	oldGame       = "name = \"SC\"\nprogram = \"StarCitizen.exe\"\norder = 1\n[devices]\nkb7 = 1\n"
	oldDesktopKB7 = "[[button]]\npage = 1\nposition = 0\ntitle = \"Mail\"\naction = [\"M\"]\n"
	oldGameKB7    = "[[button]]\npage = 1\nposition = 0\ntitle = \"Gear\"\naction = [\"N\"]\n"
)

var (
	oldFormFiles = map[string]string{
		"games/desktop.toml":        oldDesktop,
		"games/sc.toml":             oldGame,
		"kb7/profiles/desktop.toml": oldDesktopKB7,
		"kb7/profiles/sc.toml":      oldGameKB7,
		"profiles/settings.toml":    "default = \"games/sc.toml\"\n",
	}
	newFormFiles = map[string]string{
		"profiles/desktop.toml":             oldDesktop,
		"profiles/sc.toml":                  oldGame,
		"devices/kb7/profiles/desktop.toml": oldDesktopKB7,
		"devices/kb7/profiles/sc.toml":      oldGameKB7,
		"settings.toml":                     "default = \"profiles/sc.toml\"\n",
	}
)

func folderOf(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == runlock.FileName {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func wantConverted(t *testing.T, dir string) {
	t.Helper()
	got := filesIn(t, dir)
	for rel, data := range oldFormFiles {
		if got["backup/changed/before-conversion/"+rel] != data {
			t.Errorf("%s is not in the copy", rel)
		}
	}
	maps.DeleteFunc(got, func(rel, _ string) bool { return strings.HasPrefix(rel, "backup/") })
	if !maps.Equal(got, newFormFiles) {
		t.Errorf("the folder holds %v, want %v", got, newFormFiles)
	}
}

func wantFree(t *testing.T, dir string) {
	t.Helper()
	if held, err := runlock.Held(dir); err != nil || held || userHeld() {
		t.Errorf("locks held: folder %v (%v), user %v", held, err, userHeld())
	}
}

func hold(t *testing.T, dir string) {
	t.Helper()
	release, err := runlock.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { release() })
}

func TestNewConvertsAnOldFolder(t *testing.T) {
	dir := folderOf(t, oldFormFiles)
	f := newFake()
	o := f.options()
	o.Load = nil
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	wantConverted(t, dir)
	if f.logged("converted to the new layout") != 1 {
		t.Errorf("the log says %q", f.logs)
	}
	serve(t, s)
	eventually(t, "Running", func() bool { return f.last().Phase == Running && f.nStarts() == 1 })
	f.mu.Lock()
	cfg := f.starts[0]
	f.mu.Unlock()
	if len(cfg.Games) != 1 || len(cfg.Profiles) != 2 {
		t.Errorf("%d games and %d profiles were loaded, want 1 and 2", len(cfg.Games), len(cfg.Profiles))
	}
}

func TestNewGivesTheLocksBackAfterAConversion(t *testing.T) {
	dir := folderOf(t, oldFormFiles)
	o := newFake().options()
	o.Logf = nil
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	if held, err := runlock.Held(dir); err != nil || !held || !userHeld() {
		t.Errorf("after New the folder's lock is held: %v (%v), the user's: %v", held, err, userHeld())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	wantFree(t, dir)
	wantConverted(t, dir)
}

func TestNewWithTheKB7OffConverts(t *testing.T) {
	dir := folderOf(t, oldFormFiles)
	o := newGuarded(t, true).options()
	o.Off = true
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	wantConverted(t, dir)
}

func TestNewWhenTheConversionFails(t *testing.T) {
	dir := folderOf(t, oldFormFiles)
	blocker := filepath.Join(dir, "backup")
	if err := os.WriteFile(blocker, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := filesIn(t, dir)
	_, err := New(dir, newFake().options())
	var pe *fs.PathError
	if !errors.As(err, &pe) || !strings.HasPrefix(pe.Path, blocker) {
		t.Fatalf("New = %v, want an error with the path %s", err, blocker)
	}
	wantFree(t, dir)
	if got := filesIn(t, dir); !maps.Equal(got, before) {
		t.Errorf("the folder holds %v, want %v", got, before)
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	s, err := New(dir, newFake().options())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	wantConverted(t, dir)
}

func TestConvertTakesTheFoldersLock(t *testing.T) {
	dir := folderOf(t, oldFormFiles)
	hold(t, dir)
	if err := Convert(dir, t.Logf); !errors.Is(err, ErrFolderRuns) {
		t.Errorf("Convert with the lock held = %v", err)
	}
	if got := filesIn(t, dir); !maps.Equal(got, oldFormFiles) {
		t.Errorf("the folder holds %v, want %v", got, oldFormFiles)
	}

	dir = folderOf(t, oldFormFiles)
	if err := Convert(dir, t.Logf); err != nil {
		t.Fatal(err)
	}
	wantConverted(t, dir)
	wantFree(t, dir)
}

func TestConvertWithTheLockHeldAndNothingToMove(t *testing.T) {
	files := map[string]string{"defaults/defaults.toml": "x", "defaults/names.bin": "x", "profiles/desktop.toml": oldDesktop}
	dir := folderOf(t, files)
	hold(t, dir)
	if err := Convert(dir, t.Logf); err != nil {
		t.Errorf("only default settings that are not complete: %v", err)
	}
	if got := filesIn(t, dir); !maps.Equal(got, files) {
		t.Errorf("the folder holds %v, want %v", got, files)
	}
	for _, rel := range []string{"games/sc.toml", "backup/changed/conversion-started.toml"} {
		more := maps.Clone(files)
		more[rel] = oldGame
		dir := folderOf(t, more)
		hold(t, dir)
		if err := Convert(dir, t.Logf); !errors.Is(err, ErrFolderRuns) {
			t.Errorf("with %s: %v", rel, err)
		}
	}
}

func TestConvertLeavesOtherFoldersAlone(t *testing.T) {
	dir := folderOf(t, newFormFiles)
	if err := Convert(dir, t.Logf); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, runlock.FileName)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a new folder got a lock file: %v", err)
	}
	hold(t, dir)
	if err := Convert(dir, t.Logf); err != nil {
		t.Errorf("a new folder with the lock held: %v", err)
	}
	if got := filesIn(t, dir); !maps.Equal(got, newFormFiles) {
		t.Errorf("the folder holds %v, want %v", got, newFormFiles)
	}
	for _, other := range []string{filepath.Join(dir, "gone"), filepath.Join(dir, "settings.toml")} {
		if err := Convert(other, t.Logf); err != nil {
			t.Errorf("Convert(%s) = %v, want it left to the caller", other, err)
		}
	}
}
