// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func setDevicesFiles(files ...DevicesFile) error {
	return ChangeDevicesFiles(func([]DevicesFile) []DevicesFile { return files })
}

func TestDevicesFiles(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, "Commander", "settings.toml")
	if got, err := LoadDevicesFiles(); err != nil || len(got) != 0 {
		t.Fatalf("without settings: %q, %v", got, err)
	}
	if err := errors.Join(SaveUpdateFiles(UpdateFiles{New: "a", Old: "b"}), SaveDevices([]string{"kb7"}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	want := []DevicesFile{{`D:\My games\commander-devices-0.5.0.exe`, "0a1b"}, {`C:\Commander\commander-devices-0.5.0.exe.new-7`, ""}}
	if err := setDevicesFiles(want...); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadDevicesFiles(); err != nil || !slices.Equal(got, want) {
		t.Errorf("LoadDevicesFiles = %q, %v", got, err)
	}
	raw, _ := os.ReadFile(path)
	line := `devices_files = "D:\\My games\\commander-devices-0.5.0.exe*0a1b|C:\\Commander\\commander-devices-0.5.0.exe.new-7"`
	if at := strings.Index(string(raw), line); at < 0 || at > strings.Index(string(raw), "\n[") {
		t.Errorf("not as the installer reads it:\n%s", raw)
	}
	if err := setDevicesFiles(); err != nil {
		t.Fatal(err)
	}
	if f, err := LoadUpdateFiles(); err != nil || f != (UpdateFiles{New: "a", Old: "b"}) {
		t.Errorf("the other notes became %q, %v", f, err)
	}
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "devices_files") {
		t.Errorf("the key stays:\n%s", raw)
	}
}

func TestDevicesFilesGivesWhatIsNoted(t *testing.T) {
	setDirs(t)
	if err := setDevicesFiles(DevicesFile{"a", "1"}, DevicesFile{"b", ""}); err != nil {
		t.Fatal(err)
	}
	if err := ChangeDevicesFiles(func(now []DevicesFile) []DevicesFile { return append(now, DevicesFile{"c", "3"}) }); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadDevicesFiles(); err != nil || !slices.Equal(got, []DevicesFile{{"a", "1"}, {"b", ""}, {"c", "3"}}) {
		t.Errorf("LoadDevicesFiles = %q, %v", got, err)
	}
}

func TestDevicesFilesRefusesAPathItCannotKeep(t *testing.T) {
	setDirs(t)
	for _, f := range []DevicesFile{{"a|b", ""}, {"", ""}, {"a*b", ""}, {"a", "1|2"}} {
		if err := setDevicesFiles(DevicesFile{"c", ""}, f); err == nil {
			t.Errorf("%q was noted", f)
		}
	}
	if got, err := LoadDevicesFiles(); err != nil || len(got) != 0 {
		t.Errorf("LoadDevicesFiles = %q, %v", got, err)
	}
}

func TestDevicesFilesAreSavedOnlyWhenDifferent(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, "Commander", "settings.toml")
	if err := setDevicesFiles(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("nothing to note made a file: %v", err)
	}
	if err := setDevicesFiles(DevicesFile{"a", ""}); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	if err := setDevicesFiles(DevicesFile{"a", ""}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || !fi.ModTime().Equal(past) {
		t.Errorf("the same notes were written again: %v, %v", fi.ModTime(), err)
	}
}

func TestDevicesFilesWithSettingsThatCannotBeRead(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, "Commander", "settings.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("this is = = no toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDevicesFiles(); err == nil {
		t.Error("LoadDevicesFiles read them")
	}
	var se *SettingsError
	if err := setDevicesFiles(DevicesFile{"a", ""}); !errors.As(err, &se) || !se.Read {
		t.Errorf("ChangeDevicesFiles = %v", err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "this is = = no toml" {
		t.Errorf("the settings became %q", raw)
	}
}

func TestSettingsReachTheDiskBeforeTheyCount(t *testing.T) {
	roaming, _ := setDirs(t)
	path := filepath.Join(roaming, "Commander", "settings.toml")
	if err := SaveFolder("before"); err != nil {
		t.Fatal(err)
	}
	was := syncFile
	t.Cleanup(func() { syncFile = was })
	flushed, counted := "", ""
	syncFile = func(f *os.File) error {
		a, _ := os.ReadFile(f.Name())
		b, _ := os.ReadFile(path)
		flushed, counted = string(a), string(b)
		return nil
	}
	if err := SaveFolder("after"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(flushed, `"after"`) || !strings.Contains(counted, `"before"`) {
		t.Errorf("flushed %q while %q counted", flushed, counted)
	}
	full := errors.New("the drive is full")
	syncFile = func(*os.File) error { return full }
	if err := SaveFolder("never"); !errors.Is(err, full) {
		t.Errorf("SaveFolder = %v", err)
	}
	if got, _ := LoadFolder(); got != "after" {
		t.Errorf("the folder became %q", got)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("%d files stay", len(entries))
	}
}
