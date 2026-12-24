// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
)

func TestAnUnreadableSnapshotIsNeverReplaced(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(defaults.Dir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(defaults.Dir(dir), "defaults.toml")
	const damaged = "taken = "
	if err := os.WriteFile(path, []byte(damaged), 0o644); err != nil {
		t.Fatal(err)
	}
	info := defaults.Info{Taken: takenAt, Version: "1.2.3"}
	f := newFake(t)
	if taken, err := EnsureDefaults(f, &ledger.Ledger{}, dir, info); err != nil || taken {
		t.Errorf("EnsureDefaults = %v, %v, want nothing taken", taken, err)
	}
	checkAllCalls(t, f, 0, "")
	taken, err := KeepAsIs(&ledger.Ledger{}, dir, info, func() (*defaults.Snapshot, error) {
		t.Error("KeepAsIs read the keyboard")
		return nil, errors.New("not to be called")
	})
	if err != nil || taken {
		t.Errorf("KeepAsIs = %v, %v, want nothing taken", taken, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != damaged {
		t.Errorf("defaults.toml holds %q, %v, want it as it was", got, err)
	}
}
