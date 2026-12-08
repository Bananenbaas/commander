// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// stored16 is the 0x16 table the fake holds before anything is applied: the
// five names of a fresh keyboard, slot 3 with bytes after its NUL.
func stored16(t *testing.T) *proto.Table16 {
	t.Helper()
	b := make([]byte, proto.Len16)
	b[0], b[1] = 0x16, 0x68
	for i, n := range []string{"DESKTOP", "SC", "DEFAULT 03", "DEFAULT 04", "DEFAULT 05"} {
		copy(b[2+20*i:], n)
	}
	copy(b[2+20*3+11:], []byte{0x04, 0x00, 0x00, 0x05})
	t16, err := proto.ParseTable16(seal(b))
	if err != nil {
		t.Fatal(err)
	}
	return t16
}

func (f *fakeKB) ReadNamesTable() (*proto.Table16, error) {
	f.record("read16")
	f.event = false
	if f.b16 == nil {
		f.b16 = stored16(f.t)
	}
	return proto.ParseTable16(f.b16.Bytes())
}

// WriteNamesTable is refused directly after a keyboard event; see fakeKB.
func (f *fakeKB) WriteNamesTable(t *proto.Table16) error {
	f.record("write16")
	if err := f.refuse("names table"); err != nil {
		return err
	}
	if f.namesErr != nil {
		return f.namesErr
	}
	c, err := proto.ParseTable16(t.Bytes())
	if err != nil {
		return err
	}
	f.b16 = c
	return nil
}

func nameCalls(f *fakeKB) []string {
	var out []string
	for _, c := range f.calls {
		if c == "read16" || c == "write16" {
			out = append(out, c)
		}
	}
	return out
}

func TestApplyRenamesProfiles(t *testing.T) {
	f := newFake(t)
	before := stored16(t).Bytes()
	p1 := prof(1, "sc.toml", "", btn(3, "One"))
	p1.Name = "SC" // already the name
	p2 := prof(2, "two.toml", "", btn(4, "Two"))
	p2.Name = "TEST"
	p4 := prof(4, "four.toml", "")
	p4.Name = "Edit"
	rep := mustApply(t, f, cfgOf(p1, p2, p4, prof(0, "d.toml", "", btn(5, "D"))), &ledger.Ledger{}, false)

	want := []Rename{{Profile: 2, Name: "TEST"}, {Profile: 4, Name: "Edit"}}
	if len(rep.Renamed) != len(want) || rep.Renamed[0] != want[0] || rep.Renamed[1] != want[1] {
		t.Fatalf("Renamed = %v, want %v", rep.Renamed, want)
	}
	if got := nameCalls(f); strings.Join(got, ",") != "read16,write16" {
		t.Errorf("calls %v, want one read and one write", got)
	}
	after := f.b16.Bytes()
	for i := range after[:102] {
		inTwo, inFour := i >= 42 && i < 62, i >= 82 && i < 102
		if !inTwo && !inFour && after[i] != before[i] {
			t.Fatalf("byte %d changed outside the renamed fields", i)
		}
	}
	if f.b16.Name(2) != "TEST" || f.b16.Name(4) != "Edit" || f.b16.Name(0) != "DESKTOP" || f.b16.Name(1) != "SC" || f.b16.Name(3) != "DEFAULT 04" {
		t.Errorf("names %q %q %q %q %q", f.b16.Name(0), f.b16.Name(1), f.b16.Name(2), f.b16.Name(3), f.b16.Name(4))
	}
	if !bytes.Equal(after[2+20*3:2+20*4], before[2+20*3:2+20*4]) {
		t.Error("slot 3 not written as read")
	}

	// A second apply finds the names as asked and writes nothing.
	n := len(f.calls)
	rep = mustApply(t, f, cfgOf(p1, p2, p4, prof(0, "d.toml", "", btn(5, "D"))), &ledger.Ledger{}, false)
	if len(rep.Renamed) != 0 {
		t.Errorf("second apply: Renamed = %v", rep.Renamed)
	}
	for _, c := range f.calls[n:] {
		if c == "write16" {
			t.Error("second apply wrote the names")
		}
	}
}

func TestApplyNoNameNoTable(t *testing.T) {
	f := newFake(t)
	rep := mustApply(t, f, cfgOf(prof(1, "sc.toml", "", btn(3, "One"))), &ledger.Ledger{}, false)
	if c := nameCalls(f); len(c) != 0 || len(rep.Renamed) != 0 {
		t.Errorf("name calls %v, Renamed %v", c, rep.Renamed)
	}
}

func names(f *fakeKB) [5]string {
	var out [5]string
	for p := range out {
		out[p] = f.b16.Name(p)
	}
	return out
}

func namedProf(p byte, name string, bs ...layout.Button) layout.Profile {
	pr := prof(p, fmt.Sprintf("p%d.toml", p), "", bs...)
	pr.Name = name
	return pr
}

// TestApplyFreedProfileGetsFactoryName: a game profile taken off the KB7
// (its profile no longer in the configuration) gets its factory name back in
// the one names write of the next apply, its buttons get their originals
// back, and the apply after that writes no name.
func TestApplyFreedProfileGetsFactoryName(t *testing.T) {
	f := newFake(t)
	i29, err := proto.Entry29Index(1, 4)
	if err != nil {
		t.Fatal(err)
	}
	orig := f.b29[2].Entry(i29)
	l := &ledger.Ledger{}
	mustApply(t, f, cfgOf(namedProf(0, "DESKTOP", btn(5, "D")), namedProf(1, "SC"), namedProf(2, "DayZ", btn(4, "Z"))), l, false)
	if got := names(f); got != [5]string{"DESKTOP", "SC", "DayZ", "DEFAULT 04", "DEFAULT 05"} {
		t.Fatalf("names after the first apply: %q", got)
	}
	if got := fmt.Sprint(l.Named()); got != "[0 1 2]" {
		t.Fatalf("named = %s", got)
	}

	n := len(f.calls)
	rep := mustApply(t, f, cfgOf(namedProf(0, "DESKTOP", btn(5, "D")), namedProf(1, "SC")), l, false)
	if len(rep.Renamed) != 1 || rep.Renamed[0] != (Rename{Profile: 2, Name: "DEFAULT 03"}) {
		t.Fatalf("Renamed = %v", rep.Renamed)
	}
	var calls []string
	for _, c := range f.calls[n:] {
		if c == "read16" || c == "write16" {
			calls = append(calls, c)
		}
	}
	if strings.Join(calls, ",") != "read16,write16" {
		t.Errorf("name calls %v, want one read and one write", calls)
	}
	if got := names(f); got != [5]string{"DESKTOP", "SC", "DEFAULT 03", "DEFAULT 04", "DEFAULT 05"} {
		t.Errorf("names after the take off: %q", got)
	}
	if got := fmt.Sprint(l.Named()); got != "[0 1]" {
		t.Errorf("named = %s after the factory name was written", got)
	}
	// The buttons of the freed profile: the ledger gives them back.
	if len(rep.Restored) != 1 || rep.Restored[0] != (ledger.Owner{Profile: 2, Page: 1, Position: 4}) {
		t.Errorf("Restored = %v", rep.Restored)
	}
	if got := f.b29[2].Entry(i29); got != orig {
		t.Errorf("profile 2 page 1 position 4 = %+v, want its original %+v", got, orig)
	}
	if len(l.Owners(2)) != 0 {
		t.Errorf("the ledger still holds %v", l.Owners(2))
	}

	n = len(f.calls)
	rep = mustApply(t, f, cfgOf(namedProf(0, "DESKTOP", btn(5, "D")), namedProf(1, "SC")), l, false)
	if len(rep.Renamed) != 0 || strings.Contains(f.since(n), "write16") {
		t.Errorf("third apply: Renamed %v, calls %s", rep.Renamed, f.since(n))
	}
}

// TestApplyKeepsNamesItNeverManaged: a profile no layout ever named keeps
// the name the keyboard has, also with other names to write.
func TestApplyKeepsNamesItNeverManaged(t *testing.T) {
	f := newFake(t)
	f.b16 = stored16(t)
	if err := f.b16.SetName(3, "MINE"); err != nil {
		t.Fatal(err)
	}
	l := &ledger.Ledger{}
	mustApply(t, f, cfgOf(namedProf(0, "DESK"), namedProf(1, "SC")), l, false)
	if got := names(f); got != [5]string{"DESK", "SC", "DEFAULT 03", "MINE", "DEFAULT 05"} {
		t.Errorf("names %q", got)
	}
}

// TestApplyFreedWithoutNamedLayout: with no layout that has a name, a freed
// profile still has the names table read and written.
func TestApplyFreedWithoutNamedLayout(t *testing.T) {
	f := newFake(t)
	f.b16 = stored16(t)
	if err := f.b16.SetName(2, "DayZ"); err != nil {
		t.Fatal(err)
	}
	l := &ledger.Ledger{}
	l.Name(2)
	rep := mustApply(t, f, cfgOf(prof(0, "d.toml", "", btn(5, "D"))), l, false)
	if got := strings.Join(nameCalls(f), ","); got != "read16,write16" {
		t.Errorf("name calls %s", got)
	}
	if f.b16.Name(2) != "DEFAULT 03" || len(rep.Renamed) != 1 || len(l.Named()) != 0 {
		t.Errorf("name %q, Renamed %v, named %v", f.b16.Name(2), rep.Renamed, l.Named())
	}
}

// TestApplyFreedProfileUsedAgain: a freed profile given to another game
// profile before the apply gets that one's name, and one that a game profile
// is on without a KB7 file keeps its name.
func TestApplyFreedProfileUsedAgain(t *testing.T) {
	f := newFake(t)
	f.b16 = stored16(t)
	for p, n := range map[int]string{2: "DayZ", 3: "Old"} {
		if err := f.b16.SetName(p, n); err != nil {
			t.Fatal(err)
		}
	}
	l := &ledger.Ledger{}
	l.Name(2)
	l.Name(3)
	cfg := cfgOf(namedProf(2, "Other"))
	three := byte(3)
	cfg.Games = append(cfg.Games, layout.Game{Name: "No file", KB7: &three})
	rep := mustApply(t, f, cfg, l, false)
	if len(rep.Renamed) != 1 || rep.Renamed[0] != (Rename{Profile: 2, Name: "Other"}) {
		t.Errorf("Renamed = %v", rep.Renamed)
	}
	if f.b16.Name(3) != "Old" {
		t.Errorf("profile 3 is named %q", f.b16.Name(3))
	}
}

// TestApplyFreedNameWriteFails: a names write that fails keeps the record,
// so the next apply tries again.
func TestApplyFreedNameWriteFails(t *testing.T) {
	f := newFake(t)
	f.b16 = stored16(t)
	if err := f.b16.SetName(2, "DayZ"); err != nil {
		t.Fatal(err)
	}
	f.namesErr = errors.New("status 05 00 00 00")
	l := &ledger.Ledger{}
	l.Name(2)
	if _, err := Apply(context.Background(), f, cfgOf(namedProf(0, "DESKTOP")), l, false, nothingRuns, nil); err == nil {
		t.Fatal("no error")
	}
	if got := fmt.Sprint(l.Named()); got != "[0 2]" {
		t.Errorf("named = %s after a failed write", got)
	}
}

func TestApplyRenameError(t *testing.T) {
	f := newFake(t)
	f.namesErr = errors.New("status 05 00 00 00")
	p := prof(2, "two.toml", "", btn(4, "Two"))
	p.Name = "TEST"
	rep, err := Apply(context.Background(), f, cfgOf(p), &ledger.Ledger{}, false, nothingRuns, nil)
	if err == nil || !strings.Contains(err.Error(), "profile names") {
		t.Fatalf("err = %v", err)
	}
	if len(rep.Renamed) != 0 {
		t.Errorf("Renamed = %v after a failed write", rep.Renamed)
	}
}
