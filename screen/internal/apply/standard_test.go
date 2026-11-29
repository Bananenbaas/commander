// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/standard"
)

var takenAt = time.Date(2026, 11, 29, 18, 30, 0, 0, time.UTC)

// allReads is every call of one read of the standard, in order.
const allReads = "read16, " +
	"read29 0, read25 0, read11 0, " +
	"read29 1, read25 1, read11 1, " +
	"read29 2, read25 2, read11 2, " +
	"read29 3, read25 3, read11 3, " +
	"read29 4, read25 4, read11 4"

// holds makes the fake hold the tables of s.
func holds(f *fakeKB, s *standard.Snapshot) {
	f.b16 = s.Names
	for p := range standard.Profiles {
		f.b29[byte(p)], f.b25[byte(p)], f.b11[byte(p)] = s.Buttons[p], s.Types[p], s.Lights[p]
	}
}

// held is what the fake holds, read without a recorded call. Tables the fake
// makes on their first read are made here.
func held(t *testing.T, f *fakeKB) *standard.Snapshot {
	t.Helper()
	if f.b16 == nil {
		f.b16 = stored16(t)
	}
	s := &standard.Snapshot{Names: f.b16}
	for p := range standard.Profiles {
		if f.b11[byte(p)] == nil {
			f.b11[byte(p)] = stored11(t, byte(p))
		}
		s.Buttons[p], s.Types[p], s.Lights[p] = f.b29[byte(p)], f.b25[byte(p)], f.b11[byte(p)]
	}
	return s
}

// sameTables compares two snapshots table by table, by their bytes.
func sameTables(t *testing.T, what string, got, want *standard.Snapshot) {
	t.Helper()
	if got == nil || want == nil {
		t.Fatalf("%s: snapshot %v, want %v", what, got, want)
	}
	if !bytes.Equal(got.Names.Bytes(), want.Names.Bytes()) {
		t.Errorf("%s: the names table differs", what)
	}
	for p := range standard.Profiles {
		if !bytes.Equal(got.Buttons[p].Bytes(), want.Buttons[p].Bytes()) {
			t.Errorf("%s: the button table of profile %d differs", what, p)
		}
		if !bytes.Equal(got.Types[p].Bytes(), want.Types[p].Bytes()) {
			t.Errorf("%s: the type table of profile %d differs", what, p)
		}
		if !bytes.Equal(got.Lights[p].Bytes(), want.Lights[p].Bytes()) {
			t.Errorf("%s: the lighting table of profile %d differs", what, p)
		}
	}
}

func TestReadStandardReadsEverythingOnce(t *testing.T) {
	f := newFake(t)
	s, err := ReadStandard(f)
	if err != nil {
		t.Fatal(err)
	}
	// No notification, no switch and no write: only the sixteen reads.
	checkAllCalls(t, f, 0, allReads)
	if err := s.Check(); err != nil {
		t.Error(err)
	}
	sameTables(t, "ReadStandard", s, held(t, f))
}

func TestReadStandardStopsAtTheFirstFailure(t *testing.T) {
	f := newFake(t)
	f.activeOnly = true
	s, err := ReadStandard(f)
	if err == nil || !strings.Contains(err.Error(), "profile 0") || !strings.Contains(err.Error(), "lighting table") {
		t.Errorf("err = %v, want one naming profile 0 and the lighting table", err)
	}
	if s != nil {
		t.Error("a read that failed gave a snapshot")
	}
	checkAllCalls(t, f, 0, "read16, read29 0, read25 0, read11 0")
}

func TestEnsureStandardTakesOnce(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	dir := t.TempDir()
	info := standard.Info{Taken: takenAt, Version: "1.2.3"}
	taken, err := EnsureStandard(f, l, dir, info)
	if err != nil || !taken {
		t.Fatalf("EnsureStandard = %v, %v, want a snapshot taken", taken, err)
	}
	checkAllCalls(t, f, 0, allReads)
	s, got, err := standard.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameTables(t, "the saved snapshot", s, held(t, f))
	// The fake's tables are not the factory ones.
	if got.Kind != standard.KindFound || got.Version != "1.2.3" || !got.Taken.Equal(takenAt) {
		t.Errorf("info = %+v", got)
	}

	n := len(f.calls)
	taken, err = EnsureStandard(f, l, dir, standard.Info{Taken: takenAt.Add(time.Hour), Version: "2"})
	if err != nil || taken {
		t.Fatalf("second EnsureStandard = %v, %v, want nothing taken", taken, err)
	}
	checkAllCalls(t, f, n, "")
	if again, err := standard.ReadInfo(dir); err != nil || again.Version != "1.2.3" {
		t.Errorf("after the second call: info %+v, %v", again, err)
	}
}

func TestEnsureStandardFactory(t *testing.T) {
	f := newFake(t)
	holds(f, standard.Factory())
	dir := t.TempDir()
	taken, err := EnsureStandard(f, &ledger.Ledger{}, dir, standard.Info{Taken: takenAt, Version: "1.2.3", Kind: standard.KindFound})
	if err != nil || !taken {
		t.Fatalf("EnsureStandard = %v, %v", taken, err)
	}
	if got, err := standard.ReadInfo(dir); err != nil || got.Kind != standard.KindFactory {
		t.Errorf("info = %+v, %v, want kind factory", got, err)
	}
}

func TestEnsureStandardLeavesAManagedKeyboardAlone(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	if _, _, err := l.Assign(own(0, 3), "h"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	taken, err := EnsureStandard(f, l, dir, standard.Info{Taken: takenAt, Version: "1.2.3"})
	if err != nil || taken {
		t.Fatalf("EnsureStandard = %v, %v, want nothing taken", taken, err)
	}
	checkAllCalls(t, f, 0, "")
	if _, err := os.Stat(standard.Dir(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("standard/ exists for a managed keyboard (stat: %v)", err)
	}
}

func TestEnsureStandardIsAllOrNothing(t *testing.T) {
	f := newFake(t)
	f.activeOnly = true
	dir := t.TempDir()
	taken, err := EnsureStandard(f, &ledger.Ledger{}, dir, standard.Info{Taken: takenAt, Version: "1.2.3"})
	if err == nil || taken {
		t.Fatalf("EnsureStandard = %v, %v, want an error", taken, err)
	}
	if _, err := standard.ReadInfo(dir); !errors.Is(err, standard.ErrNone) {
		t.Errorf("ReadInfo: err = %v, want ErrNone", err)
	}
	if _, err := os.Stat(filepath.Join(standard.Dir(dir), "standard.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("standard.toml exists after a failed read (stat: %v)", err)
	}
}
