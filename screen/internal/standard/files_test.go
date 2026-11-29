// SPDX-License-Identifier: GPL-2.0-or-later

package standard

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

var t0 = time.Date(2026, 11, 29, 17, 11, 5, 0, time.FixedZone("", 3600))

// same reports whether two snapshots hold the same bytes in every table.
func same(a, b *Snapshot) bool {
	if !bytes.Equal(a.Names.Bytes(), b.Names.Bytes()) {
		return false
	}
	for p := range Profiles {
		if !bytes.Equal(a.Buttons[p].Bytes(), b.Buttons[p].Bytes()) ||
			!bytes.Equal(a.Types[p].Bytes(), b.Types[p].Bytes()) ||
			!bytes.Equal(a.Lights[p].Bytes(), b.Lights[p].Bytes()) {
			return false
		}
	}
	return true
}

func sameInfo(t *testing.T, what string, got, want Info) {
	t.Helper()
	if !got.Taken.Equal(want.Taken) || got.Version != want.Version || got.Kind != want.Kind {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

// changed is a snapshot that is not the factory one.
func changed(t *testing.T) *Snapshot {
	t.Helper()
	s := Factory()
	if err := s.Buttons[2].SetEntry(4, proto.AppEntry(7, "mine")); err != nil {
		t.Fatal(err)
	}
	if err := s.Names.SetName(1, "SC"); err != nil {
		t.Fatal(err)
	}
	return s
}

// tree reads every file under dir, by its path relative to dir.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameTree(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: %d files, want %d", what, len(got), len(want))
	}
	for name, data := range want {
		if got[name] != data {
			t.Errorf("%s: %s changed or is gone", what, name)
		}
	}
}

func TestSaveThenLoad(t *testing.T) {
	dir := t.TempDir()
	info := Info{Taken: t0, Version: "1.2.3", Kind: KindFactory}
	if err := Save(dir, Factory(), info); err != nil {
		t.Fatal(err)
	}
	for _, name := range fileNames() {
		got, err := os.ReadFile(filepath.Join(dir, "standard", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, embedded(t, name)) {
			t.Errorf("%s differs from the embedded file", name)
		}
	}
	entries, err := os.ReadDir(Dir(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(fileNames())+1 {
		t.Errorf("standard/ holds %d files, want the sixteen tables and standard.toml", len(entries))
	}
	s, got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !same(s, Factory()) {
		t.Error("the loaded tables differ from the saved ones")
	}
	sameInfo(t, "Load info", got, info)
	got, err = ReadInfo(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameInfo(t, "ReadInfo", got, info)
}

func TestSaveRefusesWhatCannotBeLoaded(t *testing.T) {
	dir := t.TempDir()
	s := Factory()
	s.Types[4] = nil
	if err := Save(dir, s, Info{Taken: t0, Version: "1", Kind: KindFound}); err == nil {
		t.Error("an incomplete snapshot was saved")
	}
	if err := Save(dir, Factory(), Info{Taken: t0, Version: "1", Kind: "other"}); err == nil {
		t.Error("an unknown kind was saved")
	}
	if _, err := os.Stat(Dir(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused Save left standard/ behind (stat: %v)", err)
	}
}

func TestLoadWithoutASnapshot(t *testing.T) {
	empty := t.TempDir()
	rest := t.TempDir()
	if err := SetRest(rest, true); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{empty, rest} {
		if _, _, err := Load(dir); !errors.Is(err, ErrNone) {
			t.Errorf("Load: err = %v, want ErrNone", err)
		}
		if _, err := ReadInfo(dir); !errors.Is(err, ErrNone) {
			t.Errorf("ReadInfo: err = %v, want ErrNone", err)
		}
	}
}

func TestLoadRefusesADamagedFile(t *testing.T) {
	saved := func(t *testing.T) (dir, file string) {
		dir = t.TempDir()
		if err := Save(dir, Factory(), Info{Taken: t0, Version: "1.2.3", Kind: KindFactory}); err != nil {
			t.Fatal(err)
		}
		return dir, filepath.Join(Dir(dir), "p3-types.bin")
	}
	refused := func(t *testing.T, dir string) {
		t.Helper()
		_, _, err := Load(dir)
		if err == nil || errors.Is(err, ErrNone) || !strings.Contains(err.Error(), "p3-types.bin") {
			t.Errorf("err = %v, want one naming p3-types.bin", err)
		}
	}
	t.Run("a flipped byte", func(t *testing.T) {
		dir, file := saved(t)
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		data[40] ^= 0x01
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
		refused(t, dir)
	})
	t.Run("a wrong length", func(t *testing.T) {
		dir, file := saved(t)
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data[:len(data)-1], 0o644); err != nil {
			t.Fatal(err)
		}
		refused(t, dir)
	})
	t.Run("a missing file", func(t *testing.T) {
		dir, file := saved(t)
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		refused(t, dir)
	})
	t.Run("the table of another profile", func(t *testing.T) {
		dir, file := saved(t)
		if err := os.WriteFile(file, embedded(t, "p2-types.bin"), 0o644); err != nil {
			t.Fatal(err)
		}
		refused(t, dir)
	})
}

func TestSaveNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Factory(), Info{Taken: t0, Version: "1.2.3", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	before := tree(t, dir)
	if err := Save(dir, changed(t), Info{Taken: t0.Add(time.Hour), Version: "2", Kind: KindFound}); err == nil {
		t.Error("a second Save replaced the snapshot")
	}
	sameTree(t, "after the refused Save", tree(t, dir), before)
}

func TestReplaceKeepsTheOld(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Factory(), Info{Taken: t0, Version: "1.2.3", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	if err := SetRest(dir, true); err != nil {
		t.Fatal(err)
	}
	old := tree(t, Dir(dir))
	delete(old, "rest")

	info := Info{Taken: t0.Add(48 * time.Hour), Version: "2.0.0", Kind: KindFound}
	kept, err := Replace(dir, changed(t), info)
	if err != nil {
		t.Fatal(err)
	}
	s, got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !same(s, changed(t)) {
		t.Error("Load does not give the new snapshot")
	}
	sameInfo(t, "info", got, info)
	if filepath.Dir(kept) != Dir(dir) || !strings.HasPrefix(filepath.Base(kept), "replaced-2026-12-01") {
		t.Errorf("kept = %q, want a folder replaced-2026-12-01 under %q", kept, Dir(dir))
	}
	sameTree(t, "the kept folder", tree(t, kept), old)
	if on, err := AtRest(dir); err != nil || !on {
		t.Errorf("AtRest = %v, %v after Replace, want true", on, err)
	}

	// A second replacement on the same day gets a folder of its own.
	again, err := Replace(dir, Factory(), info)
	if err != nil {
		t.Fatal(err)
	}
	if again == kept || filepath.Dir(again) != Dir(dir) {
		t.Errorf("second kept folder %q, first %q", again, kept)
	}
	sameTree(t, "the first kept folder", tree(t, kept), old)
}

func TestReplaceWithoutASnapshotSaves(t *testing.T) {
	dir := t.TempDir()
	info := Info{Taken: t0, Version: "1", Kind: KindFound}
	kept, err := Replace(dir, changed(t), info)
	if err != nil || kept != "" {
		t.Fatalf("Replace = %q, %v, want no kept folder and no error", kept, err)
	}
	if _, got, err := Load(dir); err != nil {
		t.Fatal(err)
	} else {
		sameInfo(t, "info", got, info)
	}
}

func TestResolve(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Resolve(dir, false); !errors.Is(err, ErrNone) {
		t.Errorf("no snapshot, not managed: err = %v, want ErrNone", err)
	}
	s, info, err := Resolve(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if !same(s, Builtin()) || info != (Info{Kind: KindBuiltin}) {
		t.Errorf("no snapshot, managed: info %+v, tables equal to Builtin: %v", info, same(s, Builtin()))
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("Resolve wrote to the folder: %v, %v", entries, err)
	}

	want := Info{Taken: t0, Version: "1.2.3", Kind: KindFound}
	if err := Save(dir, changed(t), want); err != nil {
		t.Fatal(err)
	}
	for _, managed := range []bool{false, true} {
		s, info, err := Resolve(dir, managed)
		if err != nil {
			t.Fatal(err)
		}
		if !same(s, changed(t)) {
			t.Errorf("managed %v: Resolve does not give the snapshot on disk", managed)
		}
		sameInfo(t, "info", info, want)
	}
}

func TestRest(t *testing.T) {
	dir := t.TempDir()
	if on, err := AtRest(dir); err != nil || on {
		t.Errorf("AtRest = %v, %v in an empty folder", on, err)
	}
	if err := SetRest(dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "standard", "rest")); err != nil {
		t.Error(err)
	}
	if on, err := AtRest(dir); err != nil || !on {
		t.Errorf("AtRest = %v, %v after SetRest(true)", on, err)
	}
	if err := SetRest(dir, true); err != nil {
		t.Errorf("SetRest(true) twice: %v", err)
	}
	for range 2 {
		if err := SetRest(dir, false); err != nil {
			t.Errorf("SetRest(false): %v", err)
		}
	}
	if on, err := AtRest(dir); err != nil || on {
		t.Errorf("AtRest = %v, %v after SetRest(false)", on, err)
	}
	if err := SetRest(t.TempDir(), false); err != nil {
		t.Errorf("SetRest(false) in an empty folder: %v", err)
	}

	if err := Save(dir, Factory(), Info{Taken: t0, Version: "1.2.3", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	if err := SetRest(dir, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dir); err != nil {
		t.Errorf("Load after SetRest(true): %v", err)
	}
}
