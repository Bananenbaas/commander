// SPDX-License-Identifier: GPL-2.0-or-later

package defaults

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
		got, err := os.ReadFile(filepath.Join(dir, "devices", "kb7", "defaults", name))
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
		t.Errorf("devices/kb7/defaults/ holds %d files, want the sixteen tables and defaults.toml", len(entries))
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
		t.Errorf("a refused Save left devices/kb7/defaults/ behind (stat: %v)", err)
	}
}

func TestLoadWithoutASnapshot(t *testing.T) {
	empty := t.TempDir()
	rest := t.TempDir()
	if err := SetRest(rest, RestDefaults); err != nil {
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
	if err := SetRest(dir, RestDefaults); err != nil {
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
	if kind, err := RestKind(dir); err != nil || kind != "" {
		t.Errorf("RestKind = %q, %v in an empty folder", kind, err)
	}
	if err := SetRest(dir, RestDefaults); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "devices", "kb7", "defaults", "rest")); err != nil {
		t.Error(err)
	}
	if on, err := AtRest(dir); err != nil || !on {
		t.Errorf("AtRest = %v, %v after SetRest(RestDefaults)", on, err)
	}
	if kind, err := RestKind(dir); err != nil || kind != RestDefaults {
		t.Errorf("RestKind = %q, %v after SetRest(RestDefaults)", kind, err)
	}
	// The kind follows the rest that began last.
	if err := SetRest(dir, RestAsIs); err != nil {
		t.Errorf("SetRest(RestAsIs) at rest: %v", err)
	}
	if kind, err := RestKind(dir); err != nil || kind != RestAsIs {
		t.Errorf("RestKind = %q, %v after SetRest(RestAsIs)", kind, err)
	}
	if on, err := AtRest(dir); err != nil || !on {
		t.Errorf("AtRest = %v, %v after SetRest(RestAsIs)", on, err)
	}
	for range 2 {
		if err := SetRest(dir, ""); err != nil {
			t.Errorf(`SetRest(""): %v`, err)
		}
	}
	if on, err := AtRest(dir); err != nil || on {
		t.Errorf(`AtRest = %v, %v after SetRest("")`, on, err)
	}
	if kind, err := RestKind(dir); err != nil || kind != "" {
		t.Errorf(`RestKind = %q, %v after SetRest("")`, kind, err)
	}
	if err := SetRest(t.TempDir(), ""); err != nil {
		t.Errorf(`SetRest("") in an empty folder: %v`, err)
	}
	if err := SetRest(dir, "other"); err == nil {
		t.Error("an unknown kind of rest was recorded")
	}
	if on, err := AtRest(dir); err != nil || on {
		t.Errorf("AtRest = %v, %v after a refused SetRest", on, err)
	}

	if err := Save(dir, Factory(), Info{Taken: t0, Version: "1.2.3", Kind: KindFactory}); err != nil {
		t.Fatal(err)
	}
	if err := SetRest(dir, RestDefaults); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dir); err != nil {
		t.Errorf("Load after SetRest(RestDefaults): %v", err)
	}
}

// A marker written before the kind was recorded is empty: that rest began
// with the defaults written back.
func TestRestKindOfAnOldMarker(t *testing.T) {
	for _, content := range []string{"", "\n", "something else\n"} {
		dir := t.TempDir()
		if err := os.MkdirAll(Dir(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(Dir(dir), "rest"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if on, err := AtRest(dir); err != nil || !on {
			t.Errorf("marker %q: AtRest = %v, %v", content, on, err)
		}
		if kind, err := RestKind(dir); err != nil || kind != RestDefaults {
			t.Errorf("marker %q: RestKind = %q, %v, want %q", content, kind, err, RestDefaults)
		}
	}
}

// A rest that began with a factory reset is a kind of its own, and is kept
// by the marker as the word "factory".
func TestRestKindFactory(t *testing.T) {
	dir := t.TempDir()
	if err := SetRest(dir, RestFactory); err != nil {
		t.Fatal(err)
	}
	if on, err := AtRest(dir); err != nil || !on {
		t.Errorf("AtRest = %v, %v after SetRest(RestFactory)", on, err)
	}
	if kind, err := RestKind(dir); err != nil || kind != RestFactory {
		t.Errorf("RestKind = %q, %v after SetRest(RestFactory)", kind, err)
	}
	data, err := os.ReadFile(filepath.Join(Dir(dir), "rest"))
	if err != nil || string(data) != "factory\n" {
		t.Errorf("the marker holds %q, %v, want the word factory", data, err)
	}
	if err := SetRest(dir, ""); err != nil {
		t.Fatal(err)
	}
	if kind, err := RestKind(dir); err != nil || kind != "" {
		t.Errorf(`RestKind = %q, %v after SetRest("")`, kind, err)
	}
}

// A marker that is there and cannot be read is an error, not "no rest".
func TestRestMarkerThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	// A folder where the file belongs cannot be read as one.
	if err := os.MkdirAll(filepath.Join(Dir(dir), "rest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if kind, err := RestKind(dir); err == nil {
		t.Errorf("RestKind = %q without an error for a marker that is a folder", kind)
	}
}

func TestChanged(t *testing.T) {
	dir := t.TempDir()
	if reason, err := Changed(dir); err != nil || reason != "" {
		t.Errorf("Changed = %q, %v in an empty folder", reason, err)
	}
	if err := SetChanged(dir, ""); err != nil {
		t.Errorf(`SetChanged("") in an empty folder: %v`, err)
	}
	if _, err := os.Stat(Dir(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("removing a marker that is not there made devices/kb7/defaults/ (stat: %v)", err)
	}
	for _, reason := range []string{ChangedFound, ChangedUnfinished, ChangedFound} {
		if err := SetChanged(dir, reason); err != nil {
			t.Fatal(err)
		}
		if got, err := Changed(dir); err != nil || got != reason {
			t.Errorf("Changed = %q, %v after SetChanged(%q)", got, err, reason)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "devices", "kb7", "defaults", "changed"))
	if err != nil || strings.TrimSpace(string(data)) != "found" {
		t.Errorf("devices/kb7/defaults/changed holds %q, %v, want the one word found", data, err)
	}
	if err := SetChanged(dir, "other"); err == nil {
		t.Error("an unknown reason was recorded")
	}
	if got, err := Changed(dir); err != nil || got != ChangedFound {
		t.Errorf("Changed = %q, %v after a refused SetChanged", got, err)
	}
	// The two markers do not touch each other, nor the snapshot.
	if err := SetRest(dir, RestAsIs); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := SetChanged(dir, ""); err != nil {
			t.Errorf(`SetChanged(""): %v`, err)
		}
	}
	if got, err := Changed(dir); err != nil || got != "" {
		t.Errorf(`Changed = %q, %v after SetChanged("")`, got, err)
	}
	if kind, err := RestKind(dir); err != nil || kind != RestAsIs {
		t.Errorf("RestKind = %q, %v after the changed marker was removed", kind, err)
	}
	if _, _, err := Load(dir); !errors.Is(err, ErrNone) {
		t.Errorf("Load: err = %v, want ErrNone with only markers in devices/kb7/defaults/", err)
	}
}

// A changed marker without a word Commander knows still says that the
// keyboard changed.
func TestChangedWithAnUnknownWord(t *testing.T) {
	for _, content := range []string{"", "something else\n"} {
		dir := t.TempDir()
		if err := os.MkdirAll(Dir(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(Dir(dir), "changed"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := Changed(dir); err != nil || got != ChangedFound {
			t.Errorf("marker %q: Changed = %q, %v, want %q", content, got, err, ChangedFound)
		}
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(Dir(dir), "changed"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := Changed(dir); err == nil {
		t.Errorf("Changed = %q without an error for a marker that is a folder", got)
	}
}

// When the new snapshot cannot be written, the old one is the defaults
// again: its files are moved back and what was written of the new one is
// removed.
func TestReplaceKeepsTheOldWhenWritingFails(t *testing.T) {
	for _, failAt := range []string{"names.bin", "p2-types.bin", "defaults.toml"} {
		t.Run(failAt, func(t *testing.T) {
			dir := t.TempDir()
			old := Info{Taken: t0, Version: "1.2.3", Kind: KindFactory}
			if err := Save(dir, Factory(), old); err != nil {
				t.Fatal(err)
			}
			if err := SetRest(dir, RestDefaults); err != nil {
				t.Fatal(err)
			}
			before := tree(t, dir)

			real := putFile
			defer func() { putFile = real }()
			putFile = func(d, name string, data []byte) error {
				if name == failAt {
					return errors.New("the disk is full")
				}
				return real(d, name, data)
			}
			kept, err := Replace(dir, changed(t), Info{Taken: t0.Add(48 * time.Hour), Version: "2.0.0", Kind: KindFound})
			if err == nil || !strings.Contains(err.Error(), "the disk is full") || !strings.Contains(err.Error(), failAt) {
				t.Fatalf("Replace = %q, %v, want the write error naming %s", kept, err, failAt)
			}
			if kept != "" {
				t.Errorf("kept = %q, want none: the old defaults are back in place", kept)
			}
			s, got, err := Load(dir)
			if err != nil {
				t.Fatalf("Load after the failed Replace: %v", err)
			}
			if !same(s, Factory()) {
				t.Error("Load does not give the old snapshot")
			}
			sameInfo(t, "info", got, old)
			sameTree(t, "after the failed Replace", tree(t, dir), before)
		})
	}
}

func TestComplete(t *testing.T) {
	without := func(missing string) func(string) bool {
		return func(name string) bool { return name != missing && name != screenFile }
	}
	if !Complete(without("")) {
		t.Error("every file but screen.bin is there, and it is not complete")
	}
	for _, name := range append(fileNames(), infoFile) {
		if Complete(without(name)) {
			t.Errorf("complete without %s", name)
		}
	}
}
