// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

// TestDetailedWrites: at Detailed each write and backup of the folder is
// told by its path in the folder, never the full path or the contents.
func TestDetailedWrites(t *testing.T) {
	var lines []string
	appdata.SetDetailLog(func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) })
	appdata.SetLogDetail(appdata.LogDetailed)
	t.Cleanup(func() { appdata.SetDetailLog(nil); appdata.SetLogDetail(appdata.LogNormal) })
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "profiles", "sc.toml"), []byte("# by hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := newWriter(dir)
	w.now = func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC) }
	if _, err := w.backup("profiles/sc.toml", func([]byte) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if err := w.put("profiles/sc.toml", []byte("secret = 1\n")); err != nil {
		t.Fatal(err)
	}
	want := "configuration folder: copied profiles/sc.toml to backup/changed/profiles-sc-20261207-100000.toml before writing it\n" +
		"configuration folder: wrote profiles/sc.toml"
	got := strings.Join(lines, "\n")
	if got != want {
		t.Fatalf("detailed lines:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(got, dir) || strings.Contains(got, "secret") {
		t.Errorf("a detailed line tells too much: %s", got)
	}
}
