// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func TestSaveScreen(t *testing.T) {
	dir := usedFolder(t)
	s, c := countingDeps(t, dir)
	m := call(t, s, "saveScreen", `{"minutes":25}`)
	if m["ok"] != true || m["change"] != "reload" {
		t.Fatalf("answer %v", m)
	}
	if c.reload != 1 || c.apply != 0 {
		t.Errorf("reloads %d, applies %d, want one reload", c.reload, c.apply)
	}
	cfg, err := layout.Load(dir)
	if err != nil || cfg.KB7.ScreenOffAfter != 25 {
		t.Fatalf("saved: %v, %+v", err, cfg)
	}
	if kb7 := call(t, s, "state", "")["kb7"].(map[string]any); kb7["screenOffAfter"] != 25.0 {
		t.Errorf("state kb7 %v", kb7)
	}
}

func TestSaveScreenRefuses(t *testing.T) {
	dir := usedFolder(t)
	s, c := countingDeps(t, dir)
	for _, args := range []string{`{}`, `{"minutes":0}`, `{"minutes":31}`, `{"minutes":"5"}`, `x`} {
		if _, err := s.Handle(context.Background(), "saveScreen", json.RawMessage(args)); err == nil {
			t.Errorf("%s: no error", args)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "devices", "kb7")); !os.IsNotExist(err) {
		t.Errorf("a refused save made devices/kb7/ (stat: %v)", err)
	}
	// A folder with an error elsewhere: nothing is written, the answer says
	// which file to fix.
	if err := os.WriteFile(filepath.Join(dir, "kb7-1.toml"), []byte("profile = 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := call(t, s, "saveScreen", `{"minutes":5}`)
	if m["ok"] != false || !strings.Contains(m["error"].(string), "kb7-1.toml has an error") {
		t.Errorf("broken folder: %v", m)
	}
	if c.reload != 0 || c.apply != 0 {
		t.Errorf("reloads %d, applies %d after refusals, want none", c.reload, c.apply)
	}
}
