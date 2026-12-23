// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestSaveScreenOffAfter(t *testing.T) {
	dir := folder(t, map[string]string{"kb7-0.toml": "profile = 0\n"})
	res, err := SaveScreenOffAfter(dir, 30)
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Reload || !res.Written || len(res.Backups) != 0 {
		t.Fatalf("result = %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(dir, "devices", "kb7", "settings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), layout.Header) || res.Version != Version(data) {
		t.Errorf("file %q, version %q", data, res.Version)
	}
	if got := mustLoad(t, dir).KB7.ScreenOffAfter; got != 30 {
		t.Errorf("loads as %d minutes, want 30", got)
	}

	// Saved again: Commander's own file needs no backup.
	if res, err = SaveScreenOffAfter(dir, 4); err != nil || len(res.Backups) != 0 {
		t.Fatalf("second save: %+v, %v", res, err)
	}
	if got := mustLoad(t, dir).KB7.ScreenOffAfter; got != 4 {
		t.Errorf("loads as %d minutes, want 4", got)
	}
}

func TestSaveScreenOffAfterBacksUpAHandEdit(t *testing.T) {
	hand := "# mine\n[screen]\noff_after = 9\n"
	dir := folder(t, map[string]string{"kb7-0.toml": "profile = 0\n", "devices/kb7/settings.toml": hand})
	res, err := SaveScreenOffAfter(dir, 12)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Backups) != 1 {
		t.Fatalf("backups %v", res.Backups)
	}
	if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(res.Backups[0]))); err != nil || string(b) != hand {
		t.Errorf("backup does not hold the original (%v)", err)
	}
}

func TestSaveScreenOffAfterRefuses(t *testing.T) {
	dir := folder(t, map[string]string{"kb7-0.toml": "profile = 0\n"})
	before := snapshot(t, dir)
	for _, m := range []int{0, 31, -1} {
		if _, err := SaveScreenOffAfter(dir, m); err == nil {
			t.Errorf("%d minutes accepted", m)
		}
	}
	// Another file with an error: nothing is written.
	broken := folder(t, map[string]string{"kb7-0.toml": "profile = 9\n"})
	brokenBefore := snapshot(t, broken)
	if _, err := SaveScreenOffAfter(broken, 5); err == nil || !strings.Contains(err.Error(), "kb7-0.toml has an error") {
		t.Errorf("broken folder: %v", err)
	}
	if !reflect.DeepEqual(snapshot(t, dir), before) || !reflect.DeepEqual(snapshot(t, broken), brokenBefore) {
		t.Error("a refused save changed the folder")
	}
}
