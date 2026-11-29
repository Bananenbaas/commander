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

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

var takenAt = time.Date(2026, 11, 29, 18, 30, 0, 0, time.UTC)

// allReads is every call of one read of the defaults, in order.
const allReads = "read16, " +
	"read29 0, read25 0, read11 0, " +
	"read29 1, read25 1, read11 1, " +
	"read29 2, read25 2, read11 2, " +
	"read29 3, read25 3, read11 3, " +
	"read29 4, read25 4, read11 4"

// holds makes the fake hold the tables of s.
func holds(f *fakeKB, s *defaults.Snapshot) {
	f.b16 = s.Names
	for p := range defaults.Profiles {
		f.b29[byte(p)], f.b25[byte(p)], f.b11[byte(p)] = s.Buttons[p], s.Types[p], s.Lights[p]
	}
}

// held is what the fake holds, read without a recorded call. Tables the fake
// makes on their first read are made here.
func held(t *testing.T, f *fakeKB) *defaults.Snapshot {
	t.Helper()
	if f.b16 == nil {
		f.b16 = stored16(t)
	}
	s := &defaults.Snapshot{Names: f.b16}
	for p := range defaults.Profiles {
		if f.b11[byte(p)] == nil {
			f.b11[byte(p)] = stored11(t, byte(p))
		}
		s.Buttons[p], s.Types[p], s.Lights[p] = f.b29[byte(p)], f.b25[byte(p)], f.b11[byte(p)]
	}
	return s
}

// sameTables compares two snapshots table by table, by their bytes.
func sameTables(t *testing.T, what string, got, want *defaults.Snapshot) {
	t.Helper()
	if got == nil || want == nil {
		t.Fatalf("%s: snapshot %v, want %v", what, got, want)
	}
	if !bytes.Equal(got.Names.Bytes(), want.Names.Bytes()) {
		t.Errorf("%s: the names table differs", what)
	}
	for p := range defaults.Profiles {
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

func TestReadDefaultsReadsEverythingOnce(t *testing.T) {
	f := newFake(t)
	s, err := ReadDefaults(f)
	if err != nil {
		t.Fatal(err)
	}
	// No notification, no switch and no write: only the sixteen reads.
	checkAllCalls(t, f, 0, allReads)
	if err := s.Check(); err != nil {
		t.Error(err)
	}
	sameTables(t, "ReadDefaults", s, held(t, f))
}

func TestReadDefaultsStopsAtTheFirstFailure(t *testing.T) {
	f := newFake(t)
	f.activeOnly = true
	s, err := ReadDefaults(f)
	if err == nil || !strings.Contains(err.Error(), "profile 0") || !strings.Contains(err.Error(), "lighting table") {
		t.Errorf("err = %v, want one naming profile 0 and the lighting table", err)
	}
	if s != nil {
		t.Error("a read that failed gave a snapshot")
	}
	checkAllCalls(t, f, 0, "read16, read29 0, read25 0, read11 0")
}

func TestEnsureDefaultsTakesOnce(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	dir := t.TempDir()
	info := defaults.Info{Taken: takenAt, Version: "1.2.3"}
	taken, err := EnsureDefaults(f, l, dir, info)
	if err != nil || !taken {
		t.Fatalf("EnsureDefaults = %v, %v, want a snapshot taken", taken, err)
	}
	checkAllCalls(t, f, 0, allReads)
	s, got, err := defaults.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameTables(t, "the saved snapshot", s, held(t, f))
	// The fake's tables are not the factory ones.
	if got.Kind != defaults.KindFound || got.Version != "1.2.3" || !got.Taken.Equal(takenAt) {
		t.Errorf("info = %+v", got)
	}

	n := len(f.calls)
	taken, err = EnsureDefaults(f, l, dir, defaults.Info{Taken: takenAt.Add(time.Hour), Version: "2"})
	if err != nil || taken {
		t.Fatalf("second EnsureDefaults = %v, %v, want nothing taken", taken, err)
	}
	checkAllCalls(t, f, n, "")
	if again, err := defaults.ReadInfo(dir); err != nil || again.Version != "1.2.3" {
		t.Errorf("after the second call: info %+v, %v", again, err)
	}
}

func TestEnsureDefaultsFactory(t *testing.T) {
	f := newFake(t)
	holds(f, defaults.Factory())
	dir := t.TempDir()
	taken, err := EnsureDefaults(f, &ledger.Ledger{}, dir, defaults.Info{Taken: takenAt, Version: "1.2.3", Kind: defaults.KindFound})
	if err != nil || !taken {
		t.Fatalf("EnsureDefaults = %v, %v", taken, err)
	}
	if got, err := defaults.ReadInfo(dir); err != nil || got.Kind != defaults.KindFactory {
		t.Errorf("info = %+v, %v, want kind factory", got, err)
	}
}

func TestEnsureDefaultsLeavesAManagedKeyboardAlone(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	if _, _, err := l.Assign(own(0, 3), "h"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	taken, err := EnsureDefaults(f, l, dir, defaults.Info{Taken: takenAt, Version: "1.2.3"})
	if err != nil || taken {
		t.Fatalf("EnsureDefaults = %v, %v, want nothing taken", taken, err)
	}
	checkAllCalls(t, f, 0, "")
	if _, err := os.Stat(defaults.Dir(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("defaults/ exists for a managed keyboard (stat: %v)", err)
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
// still kb7screen's, and must not become the defaults.
func TestEnsureDefaultsNeedsAnUntouchedLedger(t *testing.T) {
	for name, l := range written(t) {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			dir := t.TempDir()
			taken, err := EnsureDefaults(f, l, dir, defaults.Info{Taken: takenAt, Version: "1.2.3"})
			if err != nil || taken {
				t.Fatalf("EnsureDefaults = %v, %v, want nothing taken", taken, err)
			}
			checkAllCalls(t, f, 0, "")
			if _, err := os.Stat(defaults.Dir(dir)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("defaults/ exists for a keyboard that was written to (stat: %v)", err)
			}
		})
	}
}

// Such a folder goes back to the builtin factory defaults: nothing is taken
// from the keyboard.
func TestRestoreDefaultsWithoutPositionsButWrittenTo(t *testing.T) {
	for name, l := range written(t) {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			dir := t.TempDir()
			rep, err := RestoreDefaults(context.Background(), f, l, f.save, dir, defaults.Info{Taken: takenAt, Version: "1.2.3"}, false, NoProfile)
			if err != nil {
				t.Fatal(err)
			}
			checkAllCalls(t, f, 0, defaultsWrites("fresh 0", false))
			fakeHolds(t, f, defaults.Builtin())
			if got, err := defaults.ReadInfo(dir); err != nil || got.Kind != defaults.KindBuiltin {
				t.Errorf("info = %+v, %v, want kind builtin", got, err)
			}
			if !hasNote(rep, builtinNote) || len(rep.Written) != defaults.Profiles {
				t.Errorf("notes %q, Written %v, want the builtin note and every profile", rep.Notes, rep.Written)
			}
		})
	}
}

func TestEnsureDefaultsIsAllOrNothing(t *testing.T) {
	f := newFake(t)
	f.activeOnly = true
	dir := t.TempDir()
	taken, err := EnsureDefaults(f, &ledger.Ledger{}, dir, defaults.Info{Taken: takenAt, Version: "1.2.3"})
	if err == nil || taken {
		t.Fatalf("EnsureDefaults = %v, %v, want an error", taken, err)
	}
	if _, err := defaults.ReadInfo(dir); !errors.Is(err, defaults.ErrNone) {
		t.Errorf("ReadInfo: err = %v, want ErrNone", err)
	}
	if _, err := os.Stat(filepath.Join(defaults.Dir(dir), "defaults.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("defaults.toml exists after a failed read (stat: %v)", err)
	}
}

// defaultsWrites is every call of a whole WriteDefaults with a save function:
// the button and type tables of every profile, then the stored lighting of
// every profile, then the names. first is the switch to profile 0, or empty
// when the keyboard is known to be on it. With same, the keyboard already
// holds the lighting tables and the names of the defaults: they are read and
// not written.
func defaultsWrites(first string, same bool) string {
	calls := []string{"notify"}
	for p := range defaults.Profiles {
		switch {
		case p > 0:
			calls = append(calls, fmt.Sprintf("switch %d", p))
		case first != "":
			calls = append(calls, first)
		}
		calls = append(calls, fmt.Sprintf("write29 %d", p), fmt.Sprintf("write25 %d", p),
			fmt.Sprintf("redraw %d", p), "save")
	}
	for p := range defaults.Profiles {
		calls = append(calls, fmt.Sprintf("read11 %d", p))
		if !same {
			calls = append(calls, fmt.Sprintf("switch %d", p), fmt.Sprintf("write11 %d", p))
		}
	}
	calls = append(calls, "read16")
	if !same {
		calls = append(calls, "write16")
	}
	return strings.Join(append(calls, "switch 0"), ", ")
}

// noButtons is a keyboard that takes no button table.
type noButtons struct{ *fakeKB }

func (noButtons) WriteButtons(*proto.Table29) error { return errors.New("no answer") }

// fakeHolds checks that the fake holds the tables of s. The fake takes only
// the types of a 0x25 table over, so that table is compared by its types.
func fakeHolds(t *testing.T, f *fakeKB, s *defaults.Snapshot) {
	t.Helper()
	if f.b16 == nil || !bytes.Equal(f.b16.Bytes(), s.Names.Bytes()) {
		t.Error("the keyboard does not hold the names table of the defaults")
	}
	for p := range defaults.Profiles {
		if !bytes.Equal(f.b29[byte(p)].Bytes(), s.Buttons[p].Bytes()) {
			t.Errorf("profile %d: the keyboard does not hold the button table of the defaults", p)
		}
		for i := 0; i < 38; i++ {
			if got, want := f.b25[byte(p)].Type(i), s.Types[p].Type(i); got != want {
				t.Errorf("profile %d type %d = %+v, want %+v", p, i, got, want)
			}
		}
		if f.b11[byte(p)] == nil || !bytes.Equal(f.b11[byte(p)].Bytes(), s.Lights[p].Bytes()) {
			t.Errorf("profile %d: the keyboard does not hold the lighting table of the defaults", p)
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

func TestWriteDefaultsOrder(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	s := defaults.Factory()
	rep, err := WriteDefaults(context.Background(), f, s, l, f.save, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	// The tables of every profile first, then the stored lighting in a pass
	// of its own, each table read before it is written, and the names last.
	checkAllCalls(t, f, 0, "notify, "+
		"fresh 0, write29 0, write25 0, redraw 0, save, "+
		"switch 1, write29 1, write25 1, redraw 1, save, "+
		"switch 2, write29 2, write25 2, redraw 2, save, "+
		"switch 3, write29 3, write25 3, redraw 3, save, "+
		"switch 4, write29 4, write25 4, redraw 4, save, "+
		"read11 0, switch 0, write11 0, "+
		"read11 1, switch 1, write11 1, "+
		"read11 2, switch 2, write11 2, "+
		"read11 3, switch 3, write11 3, "+
		"read11 4, switch 4, write11 4, "+
		"read16, write16, switch 0")
	// The other tests take this order from defaultsWrites.
	checkAllCalls(t, f, 0, defaultsWrites("fresh 0", false))
	fakeHolds(t, f, s)
	if fmt.Sprint(rep.Written) != "[0 1 2 3 4]" {
		t.Errorf("Written = %v, want every profile", rep.Written)
	}
	if rep.On != 0 || f.active != 0 {
		t.Errorf("On = %d, active = %d, want both 0", rep.On, f.active)
	}
	sameOwners(t, "Restored", rep.Restored, []ledger.Owner{own(0, 3), own(2, 4)})
	// No report but the tables, the switches and the notifications, and no
	// read but those of the stored tables it is about to write.
	for _, c := range f.calls {
		if strings.HasPrefix(c, "upload") || strings.HasPrefix(c, "read29") || strings.HasPrefix(c, "read25") || strings.HasPrefix(c, "type ") {
			t.Errorf("unexpected call %q", c)
		}
	}
}

// tailNames is the names table of s with a byte changed after the NUL of the
// first name: other bytes, the same five names.
func tailNames(t *testing.T, s *defaults.Snapshot) *proto.Table16 {
	t.Helper()
	b := append([]byte(nil), s.Names.Bytes()...)
	at := 2 + len(s.Names.Name(0)) + 1
	b[at] ^= 0x04
	t16, err := proto.ParseTable16(seal(b))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(t16.Bytes(), s.Names.Bytes()) {
		t.Fatal("the names table did not change")
	}
	for i := range defaults.Profiles {
		if t16.Name(i) != s.Names.Name(i) {
			t.Fatalf("name %d = %q, want %q", i, t16.Name(i), s.Names.Name(i))
		}
	}
	return t16
}

func TestWriteDefaultsSkipsLightingAndNamesThatAlreadyMatch(t *testing.T) {
	t.Run("everything matches", func(t *testing.T) {
		f := newFake(t)
		s := defaults.Factory()
		for p := range defaults.Profiles {
			f.b11[byte(p)] = s.Lights[p]
		}
		// The names count, not the bytes after them.
		f.b16 = tailNames(t, s)
		rep, err := WriteDefaults(context.Background(), f, s, seeded(t), f.save, NoProfile)
		if err != nil {
			t.Fatal(err)
		}
		checkAllCalls(t, f, 0, defaultsWrites("fresh 0", true))
		for _, c := range f.calls {
			if strings.HasPrefix(c, "write11") || c == "write16" {
				t.Errorf("%s although the keyboard held the table", c)
			}
		}
		if fmt.Sprint(rep.Written) != "[0 1 2 3 4]" || rep.On != 0 {
			t.Errorf("Written = %v, On = %d, want every profile and 0", rep.Written, rep.On)
		}
	})
	t.Run("one lighting table differs", func(t *testing.T) {
		f := newFake(t)
		s := defaults.Factory()
		holds(f, s)
		f.b11[2] = stored11(t, 2)
		if _, err := WriteDefaults(context.Background(), f, s, &ledger.Ledger{}, nil, NoProfile); err != nil {
			t.Fatal(err)
		}
		if got, want := f.since(max(slices.Index(f.calls, "read11 0"), 0)),
			"read11 0, read11 1, read11 2, switch 2, write11 2, read11 3, read11 4, read16, switch 0"; got != want {
			t.Errorf("calls after the first pass:\n got %s\nwant %s", got, want)
		}
		fakeHolds(t, f, s)
	})
	t.Run("only the names differ", func(t *testing.T) {
		f := newFake(t)
		s := defaults.Factory()
		for p := range defaults.Profiles {
			f.b11[byte(p)] = s.Lights[p]
		}
		if _, err := WriteDefaults(context.Background(), f, s, &ledger.Ledger{}, nil, NoProfile); err != nil {
			t.Fatal(err)
		}
		if got, want := fmt.Sprint(nameCalls(f)), "[read16 write16]"; got != want {
			t.Errorf("name calls = %s, want %s", got, want)
		}
		if len(lightCalls(f, 0)) != defaults.Profiles {
			t.Errorf("lighting calls = %v, want five reads", lightCalls(f, 0))
		}
		fakeHolds(t, f, s)
	})
}

// The keyboard was seen going deaf for 5 s when a stored table (0x16, 0x11)
// was written at the instant of the redraw request that follows 0x0e or a
// type table. The fake refuses such a write; a table read between them is
// what a whole WriteDefaults always has.
func TestWriteDefaultsNeverWritesAStoredTableRightAfterARedrawRequest(t *testing.T) {
	t.Run("a whole run", func(t *testing.T) {
		f := newFake(t)
		s := defaults.Factory()
		if _, err := WriteDefaults(context.Background(), f, s, seeded(t), f.save, NoProfile); err != nil {
			t.Fatal(err)
		}
		for i, c := range f.calls {
			if !strings.HasPrefix(c, "write11") && c != "write16" {
				continue
			}
			for j := i - 1; ; j-- {
				if j < 0 || f.calls[j] == "notify" || strings.HasPrefix(f.calls[j], "redraw") {
					t.Fatalf("%s follows a redraw request with no read between them: %s", c, f.since(0))
				}
				if strings.HasPrefix(f.calls[j], "read") {
					break
				}
			}
		}
	})
	t.Run("the names right after the notifications", func(t *testing.T) {
		f := newFake(t)
		if err := f.EnableNotifications(); err != nil {
			t.Fatal(err)
		}
		if err := f.WriteNamesTable(defaults.Factory().Names); err == nil || !strings.Contains(err.Error(), "redraw request") {
			t.Errorf("err = %v, want the fake to refuse the names table", err)
		}
	})
	t.Run("the lighting right after the type table", func(t *testing.T) {
		f := newFake(t)
		s := defaults.Factory()
		// The old order: the names read nothing before them, and each
		// profile's lighting followed the redraw of its type table.
		steps := []func() error{
			f.EnableNotifications,
			func() error { return f.SwitchProfileFresh(0) },
			f.WaitDrawn,
			func() error { return f.WriteButtons(s.Buttons[0]) },
			func() error { return writeTypes(f, s.Types[0]) },
		}
		for i, step := range steps {
			if err := step(); err != nil {
				t.Fatalf("step %d: %v", i, err)
			}
		}
		if err := f.WriteLightsTable(s.Lights[0]); err == nil || !strings.Contains(err.Error(), "redraw request") {
			t.Errorf("err = %v, want the fake to refuse the lighting table", err)
		}
		// A read between them is enough.
		if _, err := f.ReadLightsTable(0); err != nil {
			t.Fatal(err)
		}
		if err := f.WriteLightsTable(s.Lights[0]); err != nil {
			t.Errorf("after a read: %v", err)
		}
	})
}

// A failure in the second pass names the stored lighting. The first pass is
// done by then: every profile is written and released.
func TestWriteDefaultsLightingFailureKeepsTheFirstPass(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	f.hook = func(call string) {
		if call == "read11 2" {
			f.lightStatus = []byte{0x05, 0x00, 0x00, 0x00}
		}
	}
	rep, err := WriteDefaults(context.Background(), f, defaults.Factory(), l, f.save, NoProfile)
	if err == nil || !strings.Contains(err.Error(), "profile 2: stored lighting") {
		t.Fatalf("err = %v, want one naming the stored lighting of profile 2", err)
	}
	if last := f.calls[len(f.calls)-1]; last != "write11 2" {
		t.Errorf("last call %q, want write11 2; calls: %s", last, f.since(0))
	}
	if !slices.Contains(f.calls, "write11 1") || slices.Contains(f.calls, "read16") {
		t.Errorf("want the lighting of profile 1 written and the names not read: %s", f.since(0))
	}
	if fmt.Sprint(rep.Written) != "[0 1 2 3 4]" || !rep.Began || rep.On != 2 {
		t.Errorf("Written = %v, Began = %v, On = %d, want every profile, true and 2", rep.Written, rep.Began, rep.On)
	}
	sameOwners(t, "Restored", rep.Restored, []ledger.Owner{own(0, 3), own(2, 4)})
	noOriginals(t, l, []ledger.Owner{own(0, 3), own(2, 4)})
}

func TestWriteDefaultsFromAKnownProfile(t *testing.T) {
	f := newFake(t)
	f.active = 0
	rep, err := WriteDefaults(context.Background(), f, defaults.Factory(), &ledger.Ledger{}, f.save, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The first profile gets no switch at all in the first pass.
	checkAllCalls(t, f, 0, defaultsWrites("", false))
	if rep.On != 0 || f.active != 0 {
		t.Errorf("On = %d, active = %d, want both 0", rep.On, f.active)
	}
}

func TestWriteDefaultsLedger(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	cfg, owners := threeButtons()
	mustApply(t, f, cfg, l, false)
	rep, err := WriteDefaults(context.Background(), f, defaults.Factory(), l, nil, NoProfile)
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
			t.Errorf("no %s in the apply after the defaults: %s", want, f.since(n))
		}
	}
	shows(t, f, 0, 3, "Zero")
	shows(t, f, 2, 4, "Two")
	shows(t, f, 2, 5, "Three")
}

// stoppedAtProfile2 runs WriteDefaults on a keyboard that does not redraw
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
	rep, err := WriteDefaults(context.Background(), f, defaults.Factory(), l, f.save, NoProfile)
	return f, l, rep, err
}

func TestWriteDefaultsStopsWithItsProfile(t *testing.T) {
	f, l, rep, err := stoppedAtProfile2(t)
	if err == nil || !strings.Contains(err.Error(), "profile 2") {
		t.Fatalf("err = %v, want one naming profile 2", err)
	}
	// Nothing follows the redraw that did not come: no lighting table, no
	// names and, above all, no switch, which could move the type table
	// elsewhere.
	if last := f.calls[len(f.calls)-1]; last != "redraw 2" {
		t.Errorf("last call %q, want redraw 2; calls: %s", last, f.since(0))
	}
	if len(lightCalls(f, 0)) != 0 || len(nameCalls(f)) != 0 {
		t.Errorf("a lighting table or the names were read or written: %s", f.since(0))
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

func TestWriteDefaultsCanBeRunAgain(t *testing.T) {
	f, l, _, err := stoppedAtProfile2(t)
	if err == nil {
		t.Fatal("the first run did not fail")
	}
	f.hook, f.redrawErr = nil, nil
	n := len(f.calls)
	s := defaults.Factory()
	rep, err := WriteDefaults(context.Background(), f, s, l, f.save, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	// It is written whole again, from profile 0.
	checkAllCalls(t, f, n, defaultsWrites("fresh 0", false))
	fakeHolds(t, f, s)
	if fmt.Sprint(rep.Written) != "[0 1 2 3 4]" || l.Positions() != 0 {
		t.Errorf("Written = %v, %d positions left", rep.Written, l.Positions())
	}
}

func TestWriteDefaultsStopsBetweenProfiles(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	ctx := cancelAt(f, "write29 1")
	rep, err := WriteDefaults(ctx, f, defaults.Factory(), l, f.save, NoProfile)
	wantStopped(t, err)
	// Profile 1 is still written whole; no profile is left half written.
	checkAllCalls(t, f, 0, "notify, "+
		"fresh 0, write29 0, write25 0, redraw 0, save, "+
		"switch 1, write29 1, write25 1, redraw 1, save")
	if fmt.Sprint(rep.Written) != "[0 1]" || rep.On != 1 {
		t.Errorf("Written = %v, On = %d, want [0 1] and 1", rep.Written, rep.On)
	}
	sameOwners(t, "Owners(2)", l.Owners(2), []ledger.Owner{own(2, 4)})
}

// The second pass and the names stop the same way: between two profiles, and
// before the names, never between a switch and its table.
func TestWriteDefaultsStopsInTheSecondPass(t *testing.T) {
	firstPass := strings.TrimSuffix(defaultsWrites("fresh 0", true), "read11 0, read11 1, read11 2, read11 3, read11 4, read16, switch 0")
	for _, tc := range []struct{ at, rest string }{
		{"read11 1", "read11 0, switch 0, write11 0, read11 1, switch 1, write11 1"},
		{"write11 4", "read11 0, switch 0, write11 0, read11 1, switch 1, write11 1, read11 2, switch 2, write11 2, " +
			"read11 3, switch 3, write11 3, read11 4, switch 4, write11 4"},
	} {
		t.Run(tc.at, func(t *testing.T) {
			f := newFake(t)
			l := seeded(t)
			rep, err := WriteDefaults(cancelAt(f, tc.at), f, defaults.Factory(), l, f.save, NoProfile)
			wantStopped(t, err)
			checkAllCalls(t, f, 0, firstPass+tc.rest)
			if fmt.Sprint(rep.Written) != "[0 1 2 3 4]" || l.Positions() != 0 {
				t.Errorf("Written = %v, %d positions left, want the first pass whole", rep.Written, l.Positions())
			}
		})
	}
}

func TestWriteDefaultsStopsBeforeTheKeyboard(t *testing.T) {
	f := newFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := WriteDefaults(ctx, f, defaults.Factory(), &ledger.Ledger{}, f.save, NoProfile)
	wantStopped(t, err)
	checkAllCalls(t, f, 0, "")
}

func TestWriteDefaultsRefusesADamagedSnapshot(t *testing.T) {
	f := newFake(t)
	s := defaults.Factory()
	s.Buttons[3] = nil
	l := seeded(t)
	if _, err := WriteDefaults(context.Background(), f, s, l, f.save, NoProfile); err == nil || !strings.Contains(err.Error(), "profile 3") {
		t.Errorf("err = %v, want one naming profile 3", err)
	}
	checkAllCalls(t, f, 0, "")
	if l.Positions() != 2 {
		t.Errorf("the ledger holds %d positions, want the 2 it had", l.Positions())
	}
}

// Began tells a caller whether the keyboard may hold part of the defaults:
// it is set from the first table sent, also when that write failed.
func TestWriteDefaultsSaysWhetherItBegan(t *testing.T) {
	t.Run("the first write fails", func(t *testing.T) {
		f := newFake(t)
		rep, err := WriteDefaults(context.Background(), noButtons{f}, defaults.Factory(), &ledger.Ledger{}, nil, NoProfile)
		if err == nil || !strings.Contains(err.Error(), "profile 0") || !rep.Began || len(rep.Written) != 0 {
			t.Errorf("Began = %v, Written = %v, err %v, want a failure at profile 0 after the write began", rep.Began, rep.Written, err)
		}
	})
	t.Run("the first switch fails", func(t *testing.T) {
		f := newFake(t)
		f.switchErr = func(byte) error { return errors.New("no answer") }
		rep, err := WriteDefaults(context.Background(), f, defaults.Factory(), &ledger.Ledger{}, nil, NoProfile)
		if err == nil || rep.Began {
			t.Errorf("Began = %v, err %v, want a failure before any table was sent", rep.Began, err)
		}
	})
	t.Run("stopped before the keyboard", func(t *testing.T) {
		f := newFake(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		rep, err := WriteDefaults(ctx, f, defaults.Factory(), &ledger.Ledger{}, nil, NoProfile)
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
		rep, err := WriteDefaults(context.Background(), f, defaults.Factory(), &ledger.Ledger{}, nil, NoProfile)
		if err != nil || !rep.Began {
			t.Errorf("Began = %v, err %v", rep.Began, err)
		}
	})
	t.Run("an untouched keyboard", func(t *testing.T) {
		f := newFake(t)
		rep, err := RestoreDefaults(context.Background(), f, &ledger.Ledger{}, f.save, t.TempDir(), defaults.Info{Taken: takenAt, Version: "1"}, false, NoProfile)
		if err != nil || rep.Began {
			t.Errorf("Began = %v, err %v, want nothing sent", rep.Began, err)
		}
	})
}

func TestWriteDefaultsNamesFailure(t *testing.T) {
	f := newFake(t)
	f.namesErr = errors.New("status 05 00")
	l := seeded(t)
	rep, err := WriteDefaults(context.Background(), f, defaults.Factory(), l, f.save, NoProfile)
	if err == nil || !strings.Contains(err.Error(), "profile names") {
		t.Errorf("err = %v, want one naming the profile names", err)
	}
	// The names come last: everything before them is done, and nothing
	// follows, not the switch to profile 0 either.
	checkAllCalls(t, f, 0, strings.TrimSuffix(defaultsWrites("fresh 0", false), ", switch 0"))
	if fmt.Sprint(rep.Written) != "[0 1 2 3 4]" || l.Positions() != 0 || rep.On != 4 {
		t.Errorf("Written = %v, %d positions left, On = %d, want every profile, none and 4", rep.Written, l.Positions(), rep.On)
	}
}

const builtinNote = "Commander did not see this keyboard before it changed it; the defaults are the factory layout"

func hasNote(rep Report, part string) bool {
	return slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.Contains(n, part) })
}

func TestRestoreDefaultsBuiltin(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	dir := t.TempDir()
	info := defaults.Info{Taken: takenAt, Version: "1.2.3"}
	rep, err := RestoreDefaults(context.Background(), f, l, f.save, dir, info, false, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f, 0, defaultsWrites("fresh 0", false))
	fakeHolds(t, f, defaults.Builtin())
	got, err := defaults.ReadInfo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != defaults.KindBuiltin || !got.Taken.Equal(takenAt) || got.Version != "1.2.3" {
		t.Errorf("info = %+v, want builtin with the given time and version", got)
	}
	if s, _, err := defaults.Load(dir); err != nil {
		t.Error(err)
	} else {
		sameTables(t, "the saved defaults", s, defaults.Builtin())
	}
	if !hasNote(rep, builtinNote) {
		t.Errorf("notes %q, want the builtin note", rep.Notes)
	}
	if l.Positions() != 0 {
		t.Errorf("%d positions left", l.Positions())
	}

	// A second time the defaults come from disk, still as builtin ones. The
	// keyboard holds their stored lighting and names by now, so those are
	// read and not written again.
	n := len(f.calls)
	rep, err = RestoreDefaults(context.Background(), f, l, f.save, dir, defaults.Info{Taken: takenAt.Add(time.Hour), Version: "2"}, false, rep.On)
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f, n, defaultsWrites("", true))
	fakeHolds(t, f, defaults.Builtin())
	if again, err := defaults.ReadInfo(dir); err != nil || again.Version != "1.2.3" || !hasNote(rep, builtinNote) {
		t.Errorf("second run: info %+v, %v, notes %q", again, err, rep.Notes)
	}
}

func TestRestoreDefaultsWritesTheSnapshot(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	dir := t.TempDir()
	if taken, err := EnsureDefaults(f, l, dir, defaults.Info{Taken: takenAt, Version: "1.2.3"}); err != nil || !taken {
		t.Fatalf("EnsureDefaults = %v, %v", taken, err)
	}
	before, _, err := defaults.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, owners := threeButtons()
	mustApply(t, f, cfg, l, false)
	rep, err := RestoreDefaults(context.Background(), f, l, nil, dir, defaults.Info{Taken: takenAt, Version: "2"}, false, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	fakeHolds(t, f, before)
	sameOwners(t, "Restored", rep.Restored, owners)
	if hasNote(rep, builtinNote) {
		t.Errorf("a snapshot that was found got the builtin note: %q", rep.Notes)
	}
}

func TestRestoreDefaultsDoubt(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	cfg, owners := threeButtons()
	mustApply(t, f, cfg, l, false)
	if _, err := RestoreDefaults(context.Background(), f, l, nil, t.TempDir(), defaults.Info{Taken: takenAt, Version: "1"}, true, NoProfile); err != nil {
		t.Fatal(err)
	}
	rep := mustApply(t, f, cfg, l, false)
	sameOwners(t, "Uploaded", rep.Uploaded, owners)
	sameOwners(t, "Skipped", rep.Skipped, nil)
}

func TestRestoreDefaultsOnAnUntouchedKeyboard(t *testing.T) {
	f := newFake(t)
	dir := t.TempDir()
	rep, err := RestoreDefaults(context.Background(), f, &ledger.Ledger{}, f.save, dir, defaults.Info{Taken: takenAt, Version: "1.2.3"}, false, NoProfile)
	if err != nil {
		t.Fatal(err)
	}
	// The sixteen reads of the snapshot and nothing else: no write.
	checkAllCalls(t, f, 0, allReads)
	s, info, err := defaults.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameTables(t, "the snapshot taken", s, held(t, f))
	if info.Kind != defaults.KindFound || info.Version != "1.2.3" {
		t.Errorf("info = %+v", info)
	}
	if !hasNote(rep, "nothing was written") || len(rep.Written) != 0 {
		t.Errorf("notes %q, Written %v", rep.Notes, rep.Written)
	}
	if rep.On != NoProfile {
		t.Errorf("On = %d, want NoProfile", rep.On)
	}
}

func TestRestoreDefaultsRefusesADamagedSnapshot(t *testing.T) {
	f := newFake(t)
	dir := t.TempDir()
	if err := defaults.Save(dir, defaults.Factory(), defaults.Info{Taken: takenAt, Version: "1", Kind: defaults.KindFactory}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(defaults.Dir(dir), "p1-lights.bin")); err != nil {
		t.Fatal(err)
	}
	l := seeded(t)
	_, err := RestoreDefaults(context.Background(), f, l, f.save, dir, defaults.Info{Taken: takenAt, Version: "2"}, true, NoProfile)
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
	info := defaults.Info{Taken: takenAt, Version: "1.2.3"}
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
		taken, err := KeepAsIs(l, dir, info, func() (*defaults.Snapshot, error) {
			reads++
			return ReadDefaults(f)
		})
		if err != nil || !taken || reads != 1 {
			t.Fatalf("KeepAsIs = %v, %v after %d reads, want a snapshot from one read", taken, err, reads)
		}
		s, got, err := defaults.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		sameTables(t, "the snapshot", s, held(t, f))
		if got.Kind != defaults.KindFound || got.Version != "1.2.3" || !got.Taken.Equal(takenAt) {
			t.Errorf("info = %+v", got)
		}
		rests(t, f, l, cfg, owners)
	})

	t.Run("with a snapshot", func(t *testing.T) {
		f, l, cfg, owners := applied(t)
		dir := t.TempDir()
		old := defaults.Info{Taken: takenAt.Add(-time.Hour), Version: "1.0.0", Kind: defaults.KindFactory}
		if err := defaults.Save(dir, defaults.Factory(), old); err != nil {
			t.Fatal(err)
		}
		taken, err := KeepAsIs(l, dir, info, func() (*defaults.Snapshot, error) {
			t.Error("the keyboard was read although there is a snapshot")
			return nil, errors.New("not to be called")
		})
		if err != nil || taken {
			t.Fatalf("KeepAsIs = %v, %v, want nothing taken", taken, err)
		}
		s, got, err := defaults.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		sameTables(t, "the snapshot", s, defaults.Factory())
		if got.Kind != old.Kind || got.Version != old.Version || !got.Taken.Equal(old.Taken) {
			t.Errorf("info = %+v, want %+v", got, old)
		}
		rests(t, f, l, cfg, owners)
	})

	t.Run("the read fails", func(t *testing.T) {
		f, l, cfg, owners := applied(t)
		dir := t.TempDir()
		taken, err := KeepAsIs(l, dir, info, func() (*defaults.Snapshot, error) {
			return nil, errors.New("keyboard gone")
		})
		if err == nil || taken {
			t.Fatalf("KeepAsIs = %v, %v, want an error", taken, err)
		}
		if _, err := defaults.ReadInfo(dir); !errors.Is(err, defaults.ErrNone) {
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

func TestSaveDefaultsAgain(t *testing.T) {
	f := newFake(t)
	dir := t.TempDir()
	if err := defaults.Save(dir, defaults.Factory(), defaults.Info{Taken: takenAt.Add(-time.Hour), Version: "1.0.0", Kind: defaults.KindFactory}); err != nil {
		t.Fatal(err)
	}
	kept, err := SaveDefaultsAgain(f, dir, defaults.Info{Taken: takenAt, Version: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	checkAllCalls(t, f, 0, allReads)
	s, info, err := defaults.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameTables(t, "the defaults", s, held(t, f))
	if info.Kind != defaults.KindFound || info.Version != "2.0.0" || !info.Taken.Equal(takenAt) {
		t.Errorf("info = %+v", info)
	}
	if filepath.Dir(kept) != defaults.Dir(dir) {
		t.Errorf("kept = %q, want a folder under %q", kept, defaults.Dir(dir))
	}
	old, err := os.ReadFile(filepath.Join(kept, "p4-buttons.bin"))
	if err != nil || !bytes.Equal(old, defaults.Factory().Buttons[4].Bytes()) {
		t.Errorf("the kept folder does not hold the old button table of profile 4 (%v)", err)
	}
	toml, err := os.ReadFile(filepath.Join(kept, "defaults.toml"))
	if err != nil || !strings.Contains(string(toml), `"1.0.0"`) {
		t.Errorf("the kept folder does not hold the old defaults.toml: %q, %v", toml, err)
	}
}

func TestSaveDefaultsAgainKeepsTheOldWhenTheReadFails(t *testing.T) {
	f := newFake(t)
	f.activeOnly = true
	dir := t.TempDir()
	if err := defaults.Save(dir, defaults.Factory(), defaults.Info{Taken: takenAt, Version: "1.0.0", Kind: defaults.KindFactory}); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveDefaultsAgain(f, dir, defaults.Info{Taken: takenAt, Version: "2.0.0"}); err == nil {
		t.Fatal("a failed read replaced the defaults")
	}
	if info, err := defaults.ReadInfo(dir); err != nil || info.Version != "1.0.0" {
		t.Errorf("info = %+v, %v, want the old one", info, err)
	}
}
