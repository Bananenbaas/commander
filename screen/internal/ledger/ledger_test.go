// SPDX-License-Identifier: GPL-2.0-or-later

package ledger

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

func mustAssign(t *testing.T, l *Ledger, o Owner, hash string, wantSlot byte, wantUpload bool) {
	t.Helper()
	slot, up, err := l.Assign(o, hash)
	if err != nil {
		t.Fatalf("Assign(%v, %q): %v", o, hash, err)
	}
	if slot != wantSlot || up != wantUpload {
		t.Fatalf("Assign(%v, %q) = %d, %v; want %d, %v", o, hash, slot, up, wantSlot, wantUpload)
	}
}

var (
	a = Owner{1, 1, 0}
	b = Owner{1, 1, 1}
	c = Owner{2, 1, 0}
)

func TestAssignFirstAndRepeat(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, a, "h1", 1, false)
	if s, ok := l.SlotOf(a); !ok || s != 1 {
		t.Fatalf("SlotOf = %d, %v", s, ok)
	}
	if _, ok := l.SlotOf(b); ok {
		t.Fatal("SlotOf for unknown owner reported ok")
	}
}

func TestAssignShared(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h1", 1, false)
	mustAssign(t, l, c, "h2", 2, true)
}

func TestSharedOwnerChangesHash(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h1", 1, false)
	mustAssign(t, l, b, "h2", 2, true)
	// a still owns slot 1 with h1.
	mustAssign(t, l, a, "h1", 1, false)
}

func TestOwnerReusesOwnSlot(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, a, "h2", 1, true)
	mustAssign(t, l, a, "h2", 1, false)
}

func TestMoveToExistingHashFreesOldSlot(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h2", 2, true)
	mustAssign(t, l, b, "h1", 1, false)
	// Slot 2 is free but still holds h2: a new hash takes a slot whose
	// content is unknown, and h2 comes back without an upload.
	mustAssign(t, l, c, "h3", 3, true)
	mustAssign(t, l, a, "h2", 2, false)
}

func TestFreedSlotKeepsItsContent(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	l.Release(a)
	if _, ok := l.SlotOf(a); ok {
		t.Fatal("released owner still has a slot")
	}
	// A button moved to another position finds its picture again.
	mustAssign(t, l, b, "h1", 1, false)
}

func TestFreeSlotWithKnownContentIsTakenLast(t *testing.T) {
	l := &Ledger{}
	for i := 1; i <= MaxSlot; i++ {
		mustAssign(t, l, Owner{1, 1, i}, fmt.Sprintf("h%d", i), byte(i), true)
	}
	l.Release(Owner{1, 1, 4})
	mustAssign(t, l, Owner{2, 1, 0}, "new", 4, true)
	// h4 is gone with the slot's new content.
	if _, _, err := l.Assign(Owner{2, 1, 1}, "h4"); !errors.Is(err, ErrNoSlot) {
		t.Fatalf("err = %v, want ErrNoSlot", err)
	}
}

func TestForgetDropsTheContentOfFreeSlots(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h2", 2, true)
	l.Release(a)
	l.Release(b)
	l.Forget()
	mustAssign(t, l, c, "h1", 1, true)
	l.ForgetSlot(2)
	mustAssign(t, l, a, "h2", 2, true)
}

func TestNoSlot(t *testing.T) {
	l := &Ledger{}
	for i := 1; i <= MaxSlot; i++ {
		mustAssign(t, l, Owner{1, 1, i}, fmt.Sprintf("h%d", i), byte(i), true)
	}
	_, _, err := l.Assign(Owner{2, 1, 0}, "extra")
	if !errors.Is(err, ErrNoSlot) {
		t.Fatalf("err = %v, want ErrNoSlot", err)
	}
	// A failed assign leaves the ledger untouched.
	mustAssign(t, l, Owner{1, 1, 1}, "h1", 1, false)
}

func TestRelease(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h1", 1, false)
	l.Release(a)
	mustAssign(t, l, b, "h1", 1, false)
	l.Release(b)
	if _, ok := l.SlotOf(b); ok {
		t.Fatal("released owner still has a slot")
	}
	mustAssign(t, l, c, "h2", 2, true)  // a slot of unknown content first
	mustAssign(t, l, a, "h1", 1, false) // the free slot kept its picture
}

func TestOriginals(t *testing.T) {
	l := &Ledger{}
	if _, ok := l.Original(a); ok {
		t.Fatal("unexpected original")
	}
	first := Original{Entry: proto.Entry29{Mod: 1, Key: 2, Kind: 3, Slot: 4, Label: "x"}, Type: proto.TypeEntry{Type: 5, Value: 6}}
	second := Original{Entry: proto.Entry29{Key: 9}}
	l.RecordOriginal(a, first)
	l.RecordOriginal(a, second)
	got, ok := l.Original(a)
	if !ok || got != first {
		t.Fatalf("Original = %+v, %v; want %+v", got, ok, first)
	}
}

func TestForgetOriginal(t *testing.T) {
	l := &Ledger{}
	l.ForgetOriginal(a) // nothing recorded: nothing happens
	first := Original{Entry: proto.Entry29{Key: 1}}
	later := Original{Entry: proto.Entry29{Key: 2}}
	l.RecordOriginal(a, first)
	l.RecordOriginal(b, first)
	l.ForgetOriginal(a)
	if _, ok := l.Original(a); ok {
		t.Fatal("original still recorded")
	}
	if got, ok := l.Original(b); !ok || got != first {
		t.Fatalf("other original = %+v, %v", got, ok)
	}
	l.RecordOriginal(a, later)
	if got, _ := l.Original(a); got != later {
		t.Fatalf("Original after a new takeover = %+v, want %+v", got, later)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	l.ForgetOriginal(a)
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Original(a); ok {
		t.Fatal("forgotten original saved")
	}
}

func TestForget(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h1", 1, false)
	mustAssign(t, l, c, "h2", 2, true)
	l.Forget()
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h1", 1, false)
	mustAssign(t, l, c, "h2", 2, true)
	mustAssign(t, l, c, "h2", 2, false)
}

func TestForgetSlot(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h1", 1, false)
	mustAssign(t, l, c, "h2", 2, true)
	l.ForgetSlot(1)
	l.ForgetSlot(5) // a free slot: nothing happens
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h1", 1, false)
	mustAssign(t, l, c, "h2", 2, false)
	if _, ok := l.SlotOf(Owner{1, 1, 5}); ok {
		t.Fatal("forgetting a free slot created an owner")
	}
}

func TestOwners(t *testing.T) {
	l := &Ledger{}
	if got := l.Owners(1); len(got) != 0 {
		t.Fatalf("Owners of an empty ledger = %v", got)
	}
	mustAssign(t, l, Owner{1, 1, 7}, "h1", 1, true)
	mustAssign(t, l, Owner{2, 1, 0}, "h1", 1, false)
	mustAssign(t, l, Owner{1, 1, 2}, "h2", 2, true)
	mustAssign(t, l, Owner{1, 1, 4}, "h1", 1, false)
	l.RecordOriginal(Owner{1, 1, 9}, Original{}) // an original alone is not an owner
	want := []Owner{{1, 1, 2}, {1, 1, 4}, {1, 1, 7}}
	got := l.Owners(1)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Owners(1) = %v, want %v", got, want)
	}
	if got := l.Owners(2); fmt.Sprint(got) != fmt.Sprint([]Owner{{2, 1, 0}}) {
		t.Fatalf("Owners(2) = %v", got)
	}
	l.Release(Owner{1, 1, 4})
	if got := l.Owners(1); fmt.Sprint(got) != fmt.Sprint([]Owner{{1, 1, 2}, {1, 1, 7}}) {
		t.Fatalf("Owners(1) after release = %v", got)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h1", 1, false)
	mustAssign(t, l, c, "h2", 2, true)
	mustAssign(t, l, Owner{3, 1, 0}, "h3", 3, true)
	l.Release(Owner{3, 1, 0})
	orig := Original{Entry: proto.Entry29{Mod: 1, Key: 2, Kind: 3, Slot: 4, Label: "x"}, Type: proto.TypeEntry{Type: 5, Value: 6}}
	l.RecordOriginal(a, orig)

	path := filepath.Join(t.TempDir(), "state.json")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	mustAssign(t, m, a, "h1", 1, false)
	mustAssign(t, m, b, "h1", 1, false)
	mustAssign(t, m, c, "h2", 2, false)
	mustAssign(t, m, Owner{4, 1, 0}, "h3", 3, false) // a free slot keeps its content
	if got, ok := m.Original(a); !ok || got != orig {
		t.Fatalf("Original = %+v, %v", got, ok)
	}
}

func TestLoadMissingAndCorrupt(t *testing.T) {
	dir := t.TempDir()
	l, err := Load(filepath.Join(dir, "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	mustAssign(t, l, a, "h1", 1, true)

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad); err == nil {
		t.Fatal("corrupt file loaded without error")
	}
}

func TestLoadOlderFile(t *testing.T) {
	// A file written before free slots kept their content.
	path := filepath.Join(t.TempDir(), "state.json")
	data := `{"slots":[{"slot":2,"hash":"h2","users":["p1/1/0"]}],"originals":[]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	mustAssign(t, l, a, "h2", 2, false)
	mustAssign(t, l, b, "h9", 1, true)
}

func TestBlockedSlotIsNeitherMatchedNorTaken(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h2", 2, true)
	l.Release(b)
	l.Block(1)
	l.Block(2)
	l.Block(3)
	// a leaves its blocked slot for a new one, and the free slot 2 is not
	// matched either: a launcher kb7screen does not manage shows them.
	mustAssign(t, l, a, "h1", 4, true)
	mustAssign(t, l, c, "h2", 5, true)
	if !l.Blocked(3) || l.Blocked(6) {
		t.Fatal("Blocked does not report the blocked slots")
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if m.Blocked(3) {
		t.Fatal("a blocked slot was saved")
	}
}

func TestPositions(t *testing.T) {
	l := &Ledger{}
	if n := l.Positions(); n != 0 {
		t.Fatalf("empty ledger: Positions = %d", n)
	}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, c, "h2", 2, true)
	if n := l.Positions(); n != 2 {
		t.Fatalf("two positions on two profiles: Positions = %d", n)
	}
	// Two positions that share a slot are two positions.
	mustAssign(t, l, b, "h1", 1, false)
	if n := l.Positions(); n != 3 {
		t.Fatalf("three positions in two slots: Positions = %d", n)
	}
	l.Release(b)
	l.Release(c)
	// Slot 2 is free now and still holds h2: that is no position.
	if n := l.Positions(); n != 1 {
		t.Fatalf("after two releases: Positions = %d, want 1", n)
	}
	mustAssign(t, l, b, "h2", 2, false)
}

// released is a ledger with two positions on profile 0, one of which shares
// its slot with a position on profile 2, and an original for each.
func released(t *testing.T) (l *Ledger, p0a, p0b, p2 Owner) {
	t.Helper()
	p0a, p0b, p2 = Owner{0, 1, 3}, Owner{0, 2, 5}, Owner{2, 1, 0}
	l = &Ledger{}
	mustAssign(t, l, p0a, "h1", 1, true)
	mustAssign(t, l, p0b, "h2", 2, true)
	mustAssign(t, l, p2, "h1", 1, false)
	for i, o := range []Owner{p0a, p0b, p2} {
		l.RecordOriginal(o, Original{Entry: proto.Entry29{Key: byte(0x46 + i), Kind: 0x0c}})
	}
	return l, p0a, p0b, p2
}

func TestReleaseProfile(t *testing.T) {
	l, p0a, p0b, p2 := released(t)
	l.ReleaseProfile(0)
	if got := l.Owners(0); len(got) != 0 {
		t.Errorf("Owners(0) = %v after ReleaseProfile(0)", got)
	}
	for _, o := range []Owner{p0a, p0b} {
		if _, ok := l.Original(o); ok {
			t.Errorf("the original of %v is still recorded", o)
		}
	}
	// Profile 2 is untouched.
	if got := l.Owners(2); len(got) != 1 || got[0] != p2 {
		t.Errorf("Owners(2) = %v, want %v", got, p2)
	}
	if s, ok := l.SlotOf(p2); !ok || s != 1 {
		t.Errorf("SlotOf(%v) = %d, %v, want slot 1", p2, s, ok)
	}
	if _, ok := l.Original(p2); !ok {
		t.Errorf("the original of %v is gone", p2)
	}
	// The slots kept their content: the same pictures need no upload.
	mustAssign(t, l, Owner{0, 1, 7}, "h2", 2, false)
	mustAssign(t, l, Owner{0, 1, 8}, "h1", 1, false)
}

func TestReleaseAll(t *testing.T) {
	l, _, _, _ := released(t)
	l.ReleaseAll()
	check := func(what string, l *Ledger) {
		t.Helper()
		if n := l.Positions(); n != 0 {
			t.Errorf("%s: Positions = %d", what, n)
		}
		if len(l.originals) != 0 {
			t.Errorf("%s: %d originals remain", what, len(l.originals))
		}
		if len(l.slots) != 2 || l.slots[1].hash != "h1" || l.slots[2].hash != "h2" {
			t.Errorf("%s: the slots lost their content: %+v", what, l.slots)
		}
	}
	check("released", l)
	path := filepath.Join(t.TempDir(), "state.json")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	m, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	check("saved and loaded", m)
	mustAssign(t, m, a, "h2", 2, false)

	// An empty ledger has nothing to release.
	var empty Ledger
	empty.ReleaseAll()
	empty.ReleaseProfile(3)
}

func TestUntouched(t *testing.T) {
	l := &Ledger{}
	if !l.Untouched() {
		t.Fatal("an empty ledger is not Untouched")
	}
	// A position.
	mustAssign(t, l, a, "h1", 1, true)
	if l.Untouched() {
		t.Error("a ledger with a position is Untouched")
	}
	// A free slot whose content is known: kb7screen put that picture there.
	l.Release(a)
	if l.Positions() != 0 || l.Untouched() {
		t.Errorf("a ledger with a known slot content: Positions = %d, Untouched = %v", l.Positions(), l.Untouched())
	}
	l.Forget()
	if !l.Untouched() {
		t.Error("a ledger without positions, contents and originals is not Untouched")
	}
	// An original without a slot: the position was taken over once.
	l.RecordOriginal(b, Original{Entry: proto.Entry29{Key: 0x46, Kind: 0x0c}})
	if l.Untouched() {
		t.Error("a ledger with an original is Untouched")
	}
	l.ForgetOriginal(b)
	if !l.Untouched() {
		t.Error("a ledger whose last original was dropped is not Untouched")
	}
	// A position whose picture is not known is still a position.
	mustAssign(t, l, c, "", 1, true)
	if l.Untouched() {
		t.Error("a ledger with a position of unknown content is Untouched")
	}
	// Keeping the keyboard as it is empties the ledger whole.
	l, _, _, _ = released(t)
	l.ReleaseAll()
	l.Forget()
	if !l.Untouched() {
		t.Error("a ledger that was released and forgotten is not Untouched")
	}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	if m, err := Load(path); err != nil || !m.Untouched() {
		t.Errorf("saved and loaded: Untouched = %v, %v", m != nil && m.Untouched(), err)
	}
}

// A clone answers Assign as the ledger would and leaves the ledger alone.
func TestCloneSharesNothing(t *testing.T) {
	l := &Ledger{}
	mustAssign(t, l, a, "h1", 1, true)
	mustAssign(t, l, b, "h2", 2, true)
	l.Release(b) // slot 2 is free and still holds h2
	l.RecordOriginal(a, Original{Type: proto.TypeEntry{Type: 3}})
	l.Block(3)

	k := l.Clone()
	mustAssign(t, k, a, "h1", 1, false)
	mustAssign(t, k, c, "h2", 2, false)
	mustAssign(t, k, b, "h3", 4, true) // slot 3 is blocked in the clone too
	k.ForgetOriginal(a)
	k.Block(1)

	if _, ok := l.SlotOf(c); ok {
		t.Error("an Assign on the clone reached the ledger")
	}
	if _, ok := l.Original(a); !ok {
		t.Error("the clone dropped an original of the ledger")
	}
	if l.Blocked(1) || !l.Blocked(3) {
		t.Errorf("blocks of the ledger: slot 1 %v, slot 3 %v, want false and true", l.Blocked(1), l.Blocked(3))
	}
	mustAssign(t, l, c, "h2", 2, false)
	mustAssign(t, l, b, "h3", 4, true)
}
