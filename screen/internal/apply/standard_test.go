// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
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

// written returns ledgers without a position that still record something
// kb7screen wrote: a picture in a free slot, and an original of a position
// that was given back.
func written(t *testing.T) map[string]*ledger.Ledger {
	t.Helper()
	picture := &ledger.Ledger{}
	if _, _, err := picture.Assign(own(0, 3), "h"); err != nil {
		t.Fatal(err)
	}
	picture.Release(own(0, 3))
	original := &ledger.Ledger{}
	original.RecordOriginal(own(0, 3), ledger.Original{Entry: keyEntry(3), Type: keyType(3)})
	for name, l := range map[string]*ledger.Ledger{"a known picture": picture, "an original": original} {
		if l.Positions() != 0 {
			t.Fatalf("%s: the ledger holds %d positions, want none", name, l.Positions())
		}
	}
	return map[string]*ledger.Ledger{"a known picture": picture, "an original": original}
}

// No position is not enough: after a restore of every profile, or once every
// button was removed, the names and the stored lighting on the keyboard are
// still kb7screen's, and must not become the standard.
func TestEnsureStandardNeedsAnUntouchedLedger(t *testing.T) {
	for name, l := range written(t) {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			dir := t.TempDir()
			taken, err := EnsureStandard(f, l, dir, standard.Info{Taken: takenAt, Version: "1.2.3"})
			if err != nil || taken {
				t.Fatalf("EnsureStandard = %v, %v, want nothing taken", taken, err)
			}
			checkAllCalls(t, f, 0, "")
			if _, err := os.Stat(standard.Dir(dir)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("standard/ exists for a keyboard that was written to (stat: %v)", err)
			}
		})
	}
}

// Such a folder goes back to the builtin factory standard: nothing is taken
// from the keyboard.
func TestBackToStandardWithoutPositionsButWrittenTo(t *testing.T) {
	for name, l := range written(t) {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			dir := t.TempDir()
			rep, err := BackToStandard(context.Background(), f, l, f.save, dir, standard.Info{Taken: takenAt, Version: "1.2.3"}, false, NoProfile)
			if err != nil {
				t.Fatal(err)
			}
			checkAllCalls(t, f, 0, standardWrites("fresh 0"))
			fakeHolds(t, f, standard.Builtin())
			if got, err := standard.ReadInfo(dir); err != nil || got.Kind != standard.KindBuiltin {
				t.Errorf("info = %+v, %v, want kind builtin", got, err)
			}
			if !hasNote(rep, builtinNote) || len(rep.Written) != standard.Profiles {
				t.Errorf("notes %q, Written %v, want the builtin note and every profile", rep.Notes, rep.Written)
			}
		})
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

// standardWrites is every call of a whole WriteStandard with a save function.
// first is the switch to profile 0, or empty when the keyboard is known to
// be on it.
func standardWrites(first string) string {
	calls := []string{"notify", "write16"}
	for p := range standard.Profiles {
		switch {
		case p > 0:
			calls = append(calls, fmt.Sprintf("switch %d", p))
		case first != "":
			calls = append(calls, first)
		}
		calls = append(calls, fmt.Sprintf("write29 %d", p), fmt.Sprintf("write25 %d", p),
			fmt.Sprintf("redraw %d", p), fmt.Sprintf("write11 %d", p), "save")
	}
	return strings.Join(append(calls, "switch 0"), ", ")
}

// fakeHolds checks that the fake holds the tables of s. The fake takes only
// the types of a 0x25 table over, so that table is compared by its types.
func fakeHolds(t *testing.T, f *fakeKB, s *standard.Snapshot) {
	t.Helper()
	if f.b16 == nil || !bytes.Equal(f.b16.Bytes(), s.Names.Bytes()) {
		t.Error("the keyboard does not hold the names table of the standard")
	}
	for p := range standard.Profiles {
		if !bytes.Equal(f.b29[byte(p)].Bytes(), s.Buttons[p].Bytes()) {
			t.Errorf("profile %d: the keyboard does not hold the button table of the standard", p)
		}
		for i := 0; i < 38; i++ {
			if got, want := f.b25[byte(p)].Type(i), s.Types[p].Type(i); got != want {
				t.Errorf("profile %d type %d = %+v, want %+v", p, i, got, want)
			}
		}
		if f.b11[byte(p)] == nil || !bytes.Equal(f.b11[byte(p)].Bytes(), s.Lights[p].Bytes()) {
			t.Errorf("profile %d: the keyboard does not hold the lighting table of the standard", p)
		}
	}
}

// seeded is a ledger with a position on profile 0 and one on profile 2, each
// with a picture in its slot.
func seeded(t *testing.T) *ledger.Ledger {
	t.Helper()
	l := &ledger.Ledger{}
	for i, o := range []ledger.Owner{own(0, 3), own(2, 4)} {
		if _, _, err := l.Assign(o, fmt.Sprintf("h%d", i)); err != nil {
			t.Fatal(err)
		}
		l.RecordOriginal(o, ledger.Original{Entry: keyEntry(o.Position), Type: keyType(o.Position)})
	}
	return l
}

// threeButtons is a configuration with a button on profile 0 and two on
// profile 2.
func threeButtons() (*layout.Config, []ledger.Owner) {
	cfg := cfgOf(
		prof(0, "desktop.toml", "", btn(3, "Zero")),
		prof(2, "game.toml", "", btn(4, "Two"), btn(5, "Three")),
	)
	return cfg, []ledger.Owner{own(0, 3), own(2, 4), own(2, 5)}
}

func noOriginals(t *testing.T, l *ledger.Ledger, owners []ledger.Owner) {
	t.Helper()
	if n := l.Positions(); n != 0 {
		t.Errorf("the ledger still holds %d positions", n)
	}
	for _, o := range owners {
		if _, ok := l.Original(o); ok {
			t.Errorf("the original of %v is still recorded", o)
		}
	}
}

func TestWriteStandardOrder(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	s := standard.Factory()
	rep, err := WriteStandard(context.Background(), f, s, l, f.save, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f, 0, standardWrites("fresh 0"))
	fakeHolds(t, f, s)
	if fmt.Sprint(rep.Written) != "[0 1 2 3 4]" {
		t.Errorf("Written = %v, want every profile", rep.Written)
	}
	if rep.On != 0 || f.active != 0 {
		t.Errorf("On = %d, active = %d, want both 0", rep.On, f.active)
	}
	sameOwners(t, "Restored", rep.Restored, []ledger.Owner{own(0, 3), own(2, 4)})
	// No report but the tables, the switches and the notifications.
	for _, c := range f.calls {
		if strings.HasPrefix(c, "upload") || strings.HasPrefix(c, "read") || strings.HasPrefix(c, "type ") {
			t.Errorf("unexpected call %q", c)
		}
	}
}

func TestWriteStandardFromAKnownProfile(t *testing.T) {
	f := newFake(t)
	f.active = 0
	rep, err := WriteStandard(context.Background(), f, standard.Factory(), &ledger.Ledger{}, f.save, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The first profile gets no switch at all.
	checkAllCalls(t, f, 0, standardWrites(""))
	if rep.On != 0 || f.active != 0 {
		t.Errorf("On = %d, active = %d, want both 0", rep.On, f.active)
	}
}

func TestWriteStandardLedger(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	cfg, owners := threeButtons()
	mustApply(t, f, cfg, l, false)
	rep, err := WriteStandard(context.Background(), f, standard.Factory(), l, nil, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	sameOwners(t, "Restored", rep.Restored, owners)
	noOriginals(t, l, owners)

	// The pictures are still in their slots: the next apply sends none, and
	// writes the tables again.
	n := len(f.calls)
	rep = mustApply(t, f, cfg, l, false)
	sameOwners(t, "Skipped", rep.Skipped, owners)
	sameOwners(t, "Uploaded", rep.Uploaded, nil)
	for _, want := range []string{"write29 0", "write25 0", "write29 2", "write25 2"} {
		if !slices.Contains(f.calls[n:], want) {
			t.Errorf("no %s in the apply after the standard: %s", want, f.since(n))
		}
	}
	shows(t, f, 0, 3, "Zero")
	shows(t, f, 2, 4, "Two")
	shows(t, f, 2, 5, "Three")
}

// stoppedAtProfile2 runs WriteStandard on a keyboard that does not redraw
// after the type table of profile 2.
func stoppedAtProfile2(t *testing.T) (*fakeKB, *ledger.Ledger, Report, error) {
	t.Helper()
	f := newFake(t)
	l := seeded(t)
	f.hook = func(call string) {
		if call == "redraw 2" {
			f.redrawErr = errors.New("no redraw")
		}
	}
	rep, err := WriteStandard(context.Background(), f, standard.Factory(), l, f.save, NoProfile)
	return f, l, rep, err
}

func TestWriteStandardStopsWithItsProfile(t *testing.T) {
	f, l, rep, err := stoppedAtProfile2(t)
	if err == nil || !strings.Contains(err.Error(), "profile 2") {
		t.Fatalf("err = %v, want one naming profile 2", err)
	}
	// Nothing follows the redraw that did not come: no lighting table and,
	// above all, no switch, which could move the type table elsewhere.
	if last := f.calls[len(f.calls)-1]; last != "redraw 2" {
		t.Errorf("last call %q, want redraw 2; calls: %s", last, f.since(0))
	}
	if slices.Contains(f.calls, "write11 2") {
		t.Error("the lighting table of profile 2 was written")
	}
	if len(l.Owners(0)) != 0 {
		t.Errorf("profile 0 was written but its positions are held: %v", l.Owners(0))
	}
	sameOwners(t, "Owners(2)", l.Owners(2), []ledger.Owner{own(2, 4)})
	if _, ok := l.Original(own(2, 4)); !ok {
		t.Error("the original of a position that was not written is gone")
	}
	if fmt.Sprint(rep.Written) != "[0 1]" {
		t.Errorf("Written = %v, want [0 1]", rep.Written)
	}
	sameOwners(t, "Restored", rep.Restored, []ledger.Owner{own(0, 3)})
}

func TestWriteStandardCanBeRunAgain(t *testing.T) {
	f, l, _, err := stoppedAtProfile2(t)
	if err == nil {
		t.Fatal("the first run did not fail")
	}
	f.hook, f.redrawErr = nil, nil
	n := len(f.calls)
	s := standard.Factory()
	rep, err := WriteStandard(context.Background(), f, s, l, f.save, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	// It is written whole again, from profile 0.
	checkAllCalls(t, f, n, standardWrites("fresh 0"))
	fakeHolds(t, f, s)
	if fmt.Sprint(rep.Written) != "[0 1 2 3 4]" || l.Positions() != 0 {
		t.Errorf("Written = %v, %d positions left", rep.Written, l.Positions())
	}
}

func TestWriteStandardStopsBetweenProfiles(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	ctx := cancelAt(f, "write29 1")
	rep, err := WriteStandard(ctx, f, standard.Factory(), l, f.save, NoProfile)
	wantStopped(t, err)
	// Profile 1 is still written whole; no profile is left half written.
	checkAllCalls(t, f, 0, "notify, write16, "+
		"fresh 0, write29 0, write25 0, redraw 0, write11 0, save, "+
		"switch 1, write29 1, write25 1, redraw 1, write11 1, save")
	if fmt.Sprint(rep.Written) != "[0 1]" || rep.On != 1 {
		t.Errorf("Written = %v, On = %d, want [0 1] and 1", rep.Written, rep.On)
	}
	sameOwners(t, "Owners(2)", l.Owners(2), []ledger.Owner{own(2, 4)})
}

func TestWriteStandardStopsBeforeTheKeyboard(t *testing.T) {
	f := newFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := WriteStandard(ctx, f, standard.Factory(), &ledger.Ledger{}, f.save, NoProfile)
	wantStopped(t, err)
	checkAllCalls(t, f, 0, "")
}

func TestWriteStandardRefusesADamagedSnapshot(t *testing.T) {
	f := newFake(t)
	s := standard.Factory()
	s.Buttons[3] = nil
	l := seeded(t)
	if _, err := WriteStandard(context.Background(), f, s, l, f.save, NoProfile); err == nil || !strings.Contains(err.Error(), "profile 3") {
		t.Errorf("err = %v, want one naming profile 3", err)
	}
	checkAllCalls(t, f, 0, "")
	if l.Positions() != 2 {
		t.Errorf("the ledger holds %d positions, want the 2 it had", l.Positions())
	}
}

// Began tells a caller whether the keyboard may hold part of the standard:
// it is set from the first table sent, also when that write failed.
func TestWriteStandardSaysWhetherItBegan(t *testing.T) {
	t.Run("the first write fails", func(t *testing.T) {
		f := newFake(t)
		f.namesErr = errors.New("no answer")
		rep, err := WriteStandard(context.Background(), f, standard.Factory(), &ledger.Ledger{}, nil, NoProfile)
		if err == nil || !rep.Began {
			t.Errorf("Began = %v, err %v, want a failure after the write began", rep.Began, err)
		}
	})
	t.Run("stopped before the keyboard", func(t *testing.T) {
		f := newFake(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		rep, err := WriteStandard(ctx, f, standard.Factory(), &ledger.Ledger{}, nil, NoProfile)
		if !errors.Is(err, ErrStopped) || rep.Began {
			t.Errorf("Began = %v, err %v, want a stop before anything was sent", rep.Began, err)
		}
	})
	t.Run("stopped part-way", func(t *testing.T) {
		_, _, rep, err := stoppedAtProfile2(t)
		if err == nil || !rep.Began {
			t.Errorf("Began = %v, err %v, want a failure after the write began", rep.Began, err)
		}
	})
	t.Run("written whole", func(t *testing.T) {
		f := newFake(t)
		rep, err := WriteStandard(context.Background(), f, standard.Factory(), &ledger.Ledger{}, nil, NoProfile)
		if err != nil || !rep.Began {
			t.Errorf("Began = %v, err %v", rep.Began, err)
		}
	})
	t.Run("an untouched keyboard", func(t *testing.T) {
		f := newFake(t)
		rep, err := BackToStandard(context.Background(), f, &ledger.Ledger{}, f.save, t.TempDir(), standard.Info{Taken: takenAt, Version: "1"}, false, NoProfile)
		if err != nil || rep.Began {
			t.Errorf("Began = %v, err %v, want nothing sent", rep.Began, err)
		}
	})
}

func TestWriteStandardNamesFailure(t *testing.T) {
	f := newFake(t)
	f.namesErr = errors.New("status 05 00")
	_, err := WriteStandard(context.Background(), f, standard.Factory(), &ledger.Ledger{}, f.save, NoProfile)
	if err == nil || !strings.Contains(err.Error(), "profile names") {
		t.Errorf("err = %v, want one naming the profile names", err)
	}
	checkAllCalls(t, f, 0, "notify, write16")
}

const builtinNote = "Commander did not see this keyboard before it changed it; the standard is the factory layout"

func hasNote(rep Report, part string) bool {
	return slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.Contains(n, part) })
}

func TestBackToStandardBuiltin(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	dir := t.TempDir()
	info := standard.Info{Taken: takenAt, Version: "1.2.3"}
	rep, err := BackToStandard(context.Background(), f, l, f.save, dir, info, false, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f, 0, standardWrites("fresh 0"))
	fakeHolds(t, f, standard.Builtin())
	got, err := standard.ReadInfo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != standard.KindBuiltin || !got.Taken.Equal(takenAt) || got.Version != "1.2.3" {
		t.Errorf("info = %+v, want builtin with the given time and version", got)
	}
	if s, _, err := standard.Load(dir); err != nil {
		t.Error(err)
	} else {
		sameTables(t, "the saved standard", s, standard.Builtin())
	}
	if !hasNote(rep, builtinNote) {
		t.Errorf("notes %q, want the builtin note", rep.Notes)
	}
	if l.Positions() != 0 {
		t.Errorf("%d positions left", l.Positions())
	}

	// A second time the standard comes from disk, still as a builtin one.
	n := len(f.calls)
	rep, err = BackToStandard(context.Background(), f, l, f.save, dir, standard.Info{Taken: takenAt.Add(time.Hour), Version: "2"}, false, rep.On)
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f, n, standardWrites(""))
	if again, err := standard.ReadInfo(dir); err != nil || again.Version != "1.2.3" || !hasNote(rep, builtinNote) {
		t.Errorf("second run: info %+v, %v, notes %q", again, err, rep.Notes)
	}
}

func TestBackToStandardWritesTheSnapshot(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	dir := t.TempDir()
	if taken, err := EnsureStandard(f, l, dir, standard.Info{Taken: takenAt, Version: "1.2.3"}); err != nil || !taken {
		t.Fatalf("EnsureStandard = %v, %v", taken, err)
	}
	before, _, err := standard.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, owners := threeButtons()
	mustApply(t, f, cfg, l, false)
	rep, err := BackToStandard(context.Background(), f, l, nil, dir, standard.Info{Taken: takenAt, Version: "2"}, false, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	fakeHolds(t, f, before)
	sameOwners(t, "Restored", rep.Restored, owners)
	if hasNote(rep, builtinNote) {
		t.Errorf("a snapshot that was found got the builtin note: %q", rep.Notes)
	}
}

func TestBackToStandardDoubt(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	cfg, owners := threeButtons()
	mustApply(t, f, cfg, l, false)
	if _, err := BackToStandard(context.Background(), f, l, nil, t.TempDir(), standard.Info{Taken: takenAt, Version: "1"}, true, NoProfile); err != nil {
		t.Fatal(err)
	}
	rep := mustApply(t, f, cfg, l, false)
	sameOwners(t, "Uploaded", rep.Uploaded, owners)
	sameOwners(t, "Skipped", rep.Skipped, nil)
}

func TestBackToStandardOnAnUntouchedKeyboard(t *testing.T) {
	f := newFake(t)
	dir := t.TempDir()
	rep, err := BackToStandard(context.Background(), f, &ledger.Ledger{}, f.save, dir, standard.Info{Taken: takenAt, Version: "1.2.3"}, false, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	// The sixteen reads of the snapshot and nothing else: no write.
	checkAllCalls(t, f, 0, allReads)
	s, info, err := standard.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameTables(t, "the snapshot taken", s, held(t, f))
	if info.Kind != standard.KindFound || info.Version != "1.2.3" {
		t.Errorf("info = %+v", info)
	}
	if !hasNote(rep, "nothing was written") || len(rep.Written) != 0 {
		t.Errorf("notes %q, Written %v", rep.Notes, rep.Written)
	}
	if rep.On != NoProfile {
		t.Errorf("On = %d, want NoProfile", rep.On)
	}
}

func TestBackToStandardRefusesADamagedSnapshot(t *testing.T) {
	f := newFake(t)
	dir := t.TempDir()
	if err := standard.Save(dir, standard.Factory(), standard.Info{Taken: takenAt, Version: "1", Kind: standard.KindFactory}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(standard.Dir(dir), "p1-lights.bin")); err != nil {
		t.Fatal(err)
	}
	l := seeded(t)
	_, err := BackToStandard(context.Background(), f, l, f.save, dir, standard.Info{Taken: takenAt, Version: "2"}, true, NoProfile)
	if err == nil || !strings.Contains(err.Error(), "p1-lights.bin") {
		t.Errorf("err = %v, want one naming p1-lights.bin", err)
	}
	checkAllCalls(t, f, 0, "")
	// The slots are not forgotten for a write that did not happen.
	if _, up, err := l.Assign(own(0, 3), "h0"); err != nil || up {
		t.Errorf("Assign: upload %v, %v; the ledger was changed", up, err)
	}
}

func TestKeepAsIs(t *testing.T) {
	info := standard.Info{Taken: takenAt, Version: "1.2.3"}
	// applied is a keyboard with the three buttons applied to it.
	applied := func(t *testing.T) (*fakeKB, *ledger.Ledger, *layout.Config, []ledger.Owner) {
		f := newFake(t)
		l := &ledger.Ledger{}
		cfg, owners := threeButtons()
		mustApply(t, f, cfg, l, false)
		return f, l, cfg, owners
	}
	// rests checks the ledger of a keyboard that is kept as it is.
	rests := func(t *testing.T, f *fakeKB, l *ledger.Ledger, cfg *layout.Config, owners []ledger.Owner) {
		t.Helper()
		noOriginals(t, l, owners)
		rep := mustApply(t, f, cfg, l, false)
		sameOwners(t, "Uploaded", rep.Uploaded, owners)
		sameOwners(t, "Skipped", rep.Skipped, nil)
	}

	t.Run("without a snapshot", func(t *testing.T) {
		f, l, cfg, owners := applied(t)
		dir := t.TempDir()
		reads := 0
		taken, err := KeepAsIs(l, dir, info, func() (*standard.Snapshot, error) {
			reads++
			return ReadStandard(f)
		})
		if err != nil || !taken || reads != 1 {
			t.Fatalf("KeepAsIs = %v, %v after %d reads, want a snapshot from one read", taken, err, reads)
		}
		s, got, err := standard.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		sameTables(t, "the snapshot", s, held(t, f))
		if got.Kind != standard.KindFound || got.Version != "1.2.3" || !got.Taken.Equal(takenAt) {
			t.Errorf("info = %+v", got)
		}
		rests(t, f, l, cfg, owners)
	})

	t.Run("with a snapshot", func(t *testing.T) {
		f, l, cfg, owners := applied(t)
		dir := t.TempDir()
		old := standard.Info{Taken: takenAt.Add(-time.Hour), Version: "1.0.0", Kind: standard.KindFactory}
		if err := standard.Save(dir, standard.Factory(), old); err != nil {
			t.Fatal(err)
		}
		taken, err := KeepAsIs(l, dir, info, func() (*standard.Snapshot, error) {
			t.Error("the keyboard was read although there is a snapshot")
			return nil, errors.New("not to be called")
		})
		if err != nil || taken {
			t.Fatalf("KeepAsIs = %v, %v, want nothing taken", taken, err)
		}
		s, got, err := standard.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		sameTables(t, "the snapshot", s, standard.Factory())
		if got.Kind != old.Kind || got.Version != old.Version || !got.Taken.Equal(old.Taken) {
			t.Errorf("info = %+v, want %+v", got, old)
		}
		rests(t, f, l, cfg, owners)
	})

	t.Run("the read fails", func(t *testing.T) {
		f, l, cfg, owners := applied(t)
		dir := t.TempDir()
		taken, err := KeepAsIs(l, dir, info, func() (*standard.Snapshot, error) {
			return nil, errors.New("keyboard gone")
		})
		if err == nil || taken {
			t.Fatalf("KeepAsIs = %v, %v, want an error", taken, err)
		}
		if _, err := standard.ReadInfo(dir); !errors.Is(err, standard.ErrNone) {
			t.Errorf("ReadInfo: err = %v, want ErrNone", err)
		}
		// The ledger is as it was: the positions are held and the pictures
		// known.
		if l.Positions() != len(owners) {
			t.Errorf("%d positions, want %d", l.Positions(), len(owners))
		}
		rep := mustApply(t, f, cfg, l, false)
		sameOwners(t, "Skipped", rep.Skipped, owners)
	})
}

func TestRetakeStandard(t *testing.T) {
	f := newFake(t)
	dir := t.TempDir()
	if err := standard.Save(dir, standard.Factory(), standard.Info{Taken: takenAt.Add(-time.Hour), Version: "1.0.0", Kind: standard.KindFactory}); err != nil {
		t.Fatal(err)
	}
	kept, err := RetakeStandard(f, dir, standard.Info{Taken: takenAt, Version: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f, 0, allReads)
	s, info, err := standard.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameTables(t, "the standard", s, held(t, f))
	if info.Kind != standard.KindFound || info.Version != "2.0.0" || !info.Taken.Equal(takenAt) {
		t.Errorf("info = %+v", info)
	}
	if filepath.Dir(kept) != standard.Dir(dir) {
		t.Errorf("kept = %q, want a folder under %q", kept, standard.Dir(dir))
	}
	old, err := os.ReadFile(filepath.Join(kept, "p4-buttons.bin"))
	if err != nil || !bytes.Equal(old, standard.Factory().Buttons[4].Bytes()) {
		t.Errorf("the kept folder does not hold the old button table of profile 4 (%v)", err)
	}
	toml, err := os.ReadFile(filepath.Join(kept, "standard.toml"))
	if err != nil || !strings.Contains(string(toml), `"1.0.0"`) {
		t.Errorf("the kept folder does not hold the old standard.toml: %q, %v", toml, err)
	}
}

func TestRetakeStandardKeepsTheOldWhenTheReadFails(t *testing.T) {
	f := newFake(t)
	f.activeOnly = true
	dir := t.TempDir()
	if err := standard.Save(dir, standard.Factory(), standard.Info{Taken: takenAt, Version: "1.0.0", Kind: standard.KindFactory}); err != nil {
		t.Fatal(err)
	}
	if _, err := RetakeStandard(f, dir, standard.Info{Taken: takenAt, Version: "2.0.0"}); err == nil {
		t.Fatal("a failed read replaced the standard")
	}
	if info, err := standard.ReadInfo(dir); err != nil || info.Version != "1.0.0" {
		t.Errorf("info = %+v, %v, want the old one", info, err)
	}
}
