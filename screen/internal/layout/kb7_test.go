// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func kb7Folder(t *testing.T, settings string) string {
	t.Helper()
	dir := folder(t, map[string]string{"desktop.toml": desktopTOML})
	if err := os.MkdirAll(filepath.Join(dir, "devices", "kb7"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, filepath.Join("devices", "kb7", "settings.toml"), settings)
	return dir
}

func TestLoadKB7Settings(t *testing.T) {
	cfg, err := Load(kb7Folder(t, "[screen]\noff_after = 30\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.KB7.ScreenOffAfter != 30 {
		t.Fatalf("ScreenOffAfter %d, want 30", cfg.KB7.ScreenOffAfter)
	}
}

func TestLoadWithoutKB7Settings(t *testing.T) {
	emptyKB7 := folder(t, map[string]string{"desktop.toml": desktopTOML})
	if err := os.MkdirAll(filepath.Join(emptyKB7, "devices", "kb7"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"no file":   emptyKB7,
		"no key":    kb7Folder(t, "[screen]\n"),
		"no table":  kb7Folder(t, "# nothing\n"),
		"no folder": folder(t, map[string]string{"desktop.toml": desktopTOML}),
	} {
		cfg, err := Load(dir)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if cfg.KB7.ScreenOffAfter != 0 {
			t.Errorf("%s: ScreenOffAfter %d, want 0", name, cfg.KB7.ScreenOffAfter)
		}
	}
}

func TestKB7SettingsErrors(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"[screen]\noff_after = 0\n", "1 to 30"},
		{"[screen]\noff_after = 31\n", "1 to 30"},
		{"[screen]\noff_after = -5\n", "1 to 30"},
		{"[screen]\noff_after = \"5\"\n", "off_after"},
		{"[screen]\nofff_after = 5\n", "unknown key"},
		{"[screne]\noff_after = 5\n", "unknown key"},
	} {
		_, err := Load(kb7Folder(t, c.file))
		if err == nil || !strings.Contains(err.Error(), "devices/kb7/settings.toml") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want an error naming devices/kb7/settings.toml and %q", c.file, err, c.want)
		}
	}
}

func TestLoadWithKB7Settings(t *testing.T) {
	dir := kb7Folder(t, "[screen]\noff_after = 4\n")
	cfg, err := LoadWith(dir, map[string][]byte{KB7SettingsFile: []byte("[screen]\noff_after = 12\n")})
	if err != nil || cfg.KB7.ScreenOffAfter != 12 {
		t.Fatalf("from memory: %v, %d", err, cfg.KB7.ScreenOffAfter)
	}
	cfg, err = LoadWith(dir, map[string][]byte{KB7SettingsFile: nil})
	if err != nil || cfg.KB7.ScreenOffAfter != 0 {
		t.Fatalf("removed: %v, %d", err, cfg.KB7.ScreenOffAfter)
	}
	_, err = LoadWith(dir, map[string][]byte{KB7SettingsFile: []byte("[screen]\noff_after = 99\n")})
	if err == nil || !strings.Contains(err.Error(), "devices/kb7/settings.toml") {
		t.Fatalf("out of range from memory: %v", err)
	}
	// A folder without devices/kb7/ takes the file from memory too.
	plain := folder(t, map[string]string{"desktop.toml": desktopTOML})
	cfg, err = LoadWith(plain, map[string][]byte{KB7SettingsFile: []byte("[screen]\noff_after = 7\n")})
	if err != nil || cfg.KB7.ScreenOffAfter != 7 {
		t.Fatalf("new file: %v, %+v", err, cfg)
	}
}

func TestKB7FileEncode(t *testing.T) {
	m := int64(25)
	b, err := (&KB7File{Screen: &KB7Screen{OffAfter: &m}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), Header) {
		t.Errorf("no header: %q", b)
	}
	f, err := DecodeKB7File(b)
	if err != nil || f.Settings().ScreenOffAfter != 25 {
		t.Fatalf("round trip: %v, %q", err, b)
	}
}
