// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestSwapIn(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	write(t, exe, "old")
	write(t, exe+".new", "new")
	if _, err := swapIn(exe, exe+".new", exe+".old"); err != nil {
		t.Fatal(err)
	}
	if read(t, exe) != "new" || read(t, exe+".old") != "old" || exists(exe+".new") {
		t.Errorf("after swapIn: exe %q, .old %q, .new exists %v", read(t, exe), read(t, exe+".old"), exists(exe+".new"))
	}
}

func TestSwapInWithoutNew(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	write(t, exe, "old")
	if _, err := swapIn(exe, exe+".new", exe+".old"); err == nil {
		t.Fatal("swapIn without .new succeeded")
	}
	if read(t, exe) != "old" || exists(exe+".old") {
		t.Errorf("exe %q, .old exists %v", read(t, exe), exists(exe+".old"))
	}
}

func TestSwapUndo(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	write(t, exe, "old")
	write(t, exe+".new", "new")
	undo, err := swapIn(exe, exe+".new", exe+".old")
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if read(t, exe) != "old" || read(t, exe+".new") != "new" || exists(exe+".old") {
		t.Errorf("after undo: exe %q, .new %q, .old exists %v", read(t, exe), read(t, exe+".new"), exists(exe+".old"))
	}
}

func memUpdateFiles() updateFiles {
	var newFile, oldFile string
	return updateFiles{
		load: func() (string, string, error) { return newFile, oldFile, nil },
		save: func(n, o string) error { newFile, oldFile = n, o; return nil },
	}
}

func TestCleanLeftovers(t *testing.T) {
	for _, c := range []struct {
		name    string
		noted   [2]string
		updated bool
		left    []string
		after   [2]string
		ending  string
	}{
		{name: "nothing noted", left: []string{".old", ".new", ".old-2"}},
		{name: "noted", noted: [2]string{".new", ".old-2"}, left: []string{".old"}},
		{name: "after an update", noted: [2]string{".new", ".old-2"}, updated: true, left: []string{".old", ".old-2"}, after: [2]string{"", ".old-2"}, ending: ".old-2"},
		{name: "after an update by an older version", updated: true, left: []string{".old", ".new", ".old-2"}, ending: ".old"},
	} {
		exe := filepath.Join(t.TempDir(), "commander.exe")
		full := func(suffix string) string {
			if suffix == "" {
				return ""
			}
			return exe + suffix
		}
		for _, suffix := range []string{".old", ".new", ".old-2"} {
			write(t, exe+suffix, "x")
		}
		f := memUpdateFiles()
		f.save(full(c.noted[0]), full(c.noted[1]))
		if got := f.clean(exe, c.updated, t.Logf); got != full(c.ending) {
			t.Errorf("%s: ending %q", c.name, got)
		}
		for _, suffix := range []string{".old", ".new", ".old-2"} {
			if want := slices.Contains(c.left, suffix); exists(exe+suffix) != want {
				t.Errorf("%s: %s exists %v", c.name, suffix, !want)
			}
		}
		if n, o, _ := f.load(); n != full(c.after[0]) || o != full(c.after[1]) {
			t.Errorf("%s: noted %q, %q", c.name, n, o)
		}
	}
}

func TestCleanLeavesOtherPathsAlone(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	other := filepath.Join(t.TempDir(), "commander.exe.old")
	for _, path := range []string{other, exe, exe + ".new", exe + ".old-x", exe + ".oldest", filepath.Join(filepath.Dir(exe), "photo.old")} {
		write(t, path, "x")
		f := memUpdateFiles()
		f.save("", path)
		f.clean(exe, false, t.Logf)
		if !exists(path) {
			t.Errorf("removed %s", path)
		}
	}
}

func TestRemoveEnding(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	write(t, exe+".old", "x")
	f := memUpdateFiles()
	f.save(exe+".new", exe+".old")
	f.removeEnding(context.Background(), exe+".old", t.Logf)
	if n, o, _ := f.load(); exists(exe+".old") || n != exe+".new" || o != "" {
		t.Errorf("exists %v, noted %q, %q", exists(exe+".old"), n, o)
	}
	stays := filepath.Join(exe+".old", "file")
	if err := os.Mkdir(exe+".old", 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, stays, "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.removeEnding(ctx, exe+".old", t.Logf)
	if _, o, _ := f.load(); o != exe+".old" {
		t.Errorf("noted %q for a file that stays", o)
	}
}

func TestCheckWritable(t *testing.T) {
	dir := t.TempDir()
	if err := checkWritable(dir); err != nil {
		t.Errorf("temp dir: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("checkWritable left %d files", len(entries))
	}
	file := filepath.Join(dir, "file")
	write(t, file, "x")
	if err := checkWritable(file); err == nil {
		t.Error("a path that is a file was writable")
	}
}
