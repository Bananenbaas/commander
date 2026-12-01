// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// testSector reads a sector of the measured test data.
func testSector(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "g703", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testSnapshot(t *testing.T) Snapshot {
	return Snapshot{
		Directory: testSector(t, "sector-0000.bin"),
		Sectors:   map[uint16][]byte{1: testSector(t, "sector-0001.bin")},
	}
}

func TestSaveThenLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	info := Info{Taken: time.Now(), Version: "v1.2.3", Source: SourceMouse}
	s := testSnapshot(t)
	s.Sectors[0x0101] = testSector(t, "sector-0101.bin")
	if err := SaveDefaults(dir, s, info); err != nil {
		t.Fatal(err)
	}
	got, gotInfo, err := LoadDefaults(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Directory, s.Directory) || len(got.Sectors) != 2 ||
		!bytes.Equal(got.Sectors[1], s.Sectors[1]) || !bytes.Equal(got.Sectors[0x0101], s.Sectors[0x0101]) {
		t.Fatal("the snapshot differs")
	}
	if !gotInfo.Taken.Equal(info.Taken) || gotInfo.Version != info.Version || gotInfo.Source != info.Source {
		t.Fatalf("info %+v, want %+v", gotInfo, info)
	}
	if ri, err := ReadDefaultsInfo(dir); err != nil || !ri.Taken.Equal(info.Taken) {
		t.Fatalf("ReadDefaultsInfo: %+v, %v", ri, err)
	}
	for _, name := range []string{"directory.bin", "sector-0001.bin", "sector-0101.bin", "defaults.toml"} {
		if _, err := os.Stat(filepath.Join(DefaultsDir(dir), name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if DefaultsDir(dir) != filepath.Join(dir, "g703", "defaults") {
		t.Errorf("DefaultsDir %s", DefaultsDir(dir))
	}
	toml, _ := os.ReadFile(filepath.Join(DefaultsDir(dir), "defaults.toml"))
	for _, want := range []string{"taken = ", `version = "v1.2.3"`, `source = "mouse"`, "sectors = [1, 257]"} {
		if !strings.Contains(string(toml), want) {
			t.Errorf("defaults.toml lacks %q:\n%s", want, toml)
		}
	}
}

func TestLoadWithoutDefaults(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := LoadDefaults(dir); !errors.Is(err, ErrNoDefaults) {
		t.Fatalf("empty folder: %v", err)
	}
	if _, err := ReadDefaultsInfo(dir); !errors.Is(err, ErrNoDefaults) {
		t.Fatalf("ReadDefaultsInfo: %v", err)
	}
	if err := os.MkdirAll(DefaultsDir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(DefaultsDir(dir), "directory.bin"), testSector(t, "sector-0000.bin"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadDefaults(dir); !errors.Is(err, ErrNoDefaults) {
		t.Fatalf("without defaults.toml: %v", err)
	}
}

func TestSaveDefaultsNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	first := Info{Taken: time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC), Source: SourceFile}
	if err := SaveDefaults(dir, testSnapshot(t), first); err != nil {
		t.Fatal(err)
	}
	s := testSnapshot(t)
	s.Sectors[1] = testSector(t, "sector-0101.bin")
	if err := SaveDefaults(dir, s, Info{Taken: time.Now(), Source: SourceMouse}); err == nil {
		t.Fatal("the defaults were replaced")
	}
	got, info, err := LoadDefaults(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Sectors[1], testSector(t, "sector-0001.bin")) || info.Source != SourceFile {
		t.Fatal("the first defaults are gone")
	}
}

func TestSaveDefaultsRefusesWhatCannotBeLoaded(t *testing.T) {
	info := Info{Taken: time.Now(), Source: SourceMouse}
	short := testSnapshot(t)
	short.Sectors[1] = short.Sectors[1][:254]
	directory := testSnapshot(t)
	directory.Sectors[0] = testSector(t, "sector-0000.bin")
	cases := map[string]struct {
		s    Snapshot
		info Info
	}{
		"a short sector":       {short, info},
		"the directory itself": {directory, info},
		"no sector":            {Snapshot{Directory: testSector(t, "sector-0000.bin")}, info},
		"no directory":         {Snapshot{Sectors: testSnapshot(t).Sectors}, info},
		"an unknown source":    {testSnapshot(t), Info{Taken: time.Now(), Source: "elsewhere"}},
	}
	for name, c := range cases {
		dir := t.TempDir()
		if err := SaveDefaults(dir, c.s, c.info); err == nil {
			t.Errorf("%s: saved", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "g703")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: something was written", name)
		}
	}
	if err := SaveDefaults("", testSnapshot(t), info); err == nil {
		t.Error("saved without a folder")
	}
}

func TestLoadRefusesADamagedFile(t *testing.T) {
	dir := t.TempDir()
	if err := SaveDefaults(dir, testSnapshot(t), Info{Taken: time.Now(), Source: SourceMouse}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(DefaultsDir(dir), "sector-0001.bin")
	if err := os.WriteFile(path, testSector(t, "sector-0001.bin")[:254], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadDefaults(dir); err == nil || !strings.Contains(err.Error(), "sector-0001.bin") {
		t.Fatalf("a short sector file: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadDefaults(dir); err == nil || !strings.Contains(err.Error(), "sector-0001.bin") {
		t.Fatalf("a missing sector file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(DefaultsDir(dir), "directory.bin"), []byte{1, 2}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadDefaults(dir); err == nil || !strings.Contains(err.Error(), "directory.bin") {
		t.Fatalf("a short directory file: %v", err)
	}
}

func TestDefaultsTomlComesLast(t *testing.T) {
	dir := t.TempDir()
	var order []string
	oldPut, oldInfo := putFile, putInfo
	t.Cleanup(func() { putFile, putInfo = oldPut, oldInfo })
	putFile = func(dir, name string, data []byte) error {
		order = append(order, name)
		return oldPut(dir, name, data)
	}
	putInfo = func(path string, data []byte) error {
		order = append(order, filepath.Base(path))
		return errors.New("the disk is full")
	}
	if err := SaveDefaults(dir, testSnapshot(t), Info{Taken: time.Now(), Source: SourceMouse}); err == nil {
		t.Fatal("no error")
	}
	if !slices.Equal(order, []string{"directory.bin", "sector-0001.bin", "defaults.toml"}) {
		t.Fatalf("order %q", order)
	}
	if _, err := os.Stat(filepath.Join(DefaultsDir(dir), "defaults.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("defaults.toml: %v", err)
	}
	if _, _, err := LoadDefaults(dir); !errors.Is(err, ErrNoDefaults) {
		t.Fatalf("Load: %v", err)
	}
}

func TestDefaultsTomlIsCreatedExclusively(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(DefaultsDir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	// Another writer finishes between the check and the end of this one.
	oldPut := putFile
	t.Cleanup(func() { putFile = oldPut })
	putFile = func(d, name string, data []byte) error {
		if name == "directory.bin" {
			os.WriteFile(filepath.Join(d, "defaults.toml"), []byte("taken = \"x\"\n"), 0o644)
		}
		return oldPut(d, name, data)
	}
	if err := SaveDefaults(dir, testSnapshot(t), Info{Taken: time.Now(), Source: SourceMouse}); err == nil {
		t.Fatal("a second writer won")
	}
	if b, _ := os.ReadFile(filepath.Join(DefaultsDir(dir), "defaults.toml")); string(b) != "taken = \"x\"\n" {
		t.Fatal("the first writer's defaults.toml was replaced")
	}
}
