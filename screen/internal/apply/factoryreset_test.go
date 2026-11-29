// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/keyboard"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// FactoryReset is the keyboard's own reset: the fake then holds the factory
// tables, as the keyboard was read after it. Like an event of the keyboard,
// it must not be followed by a table write with no table read between them.
func (f *fakeKB) FactoryReset() error {
	f.record("factoryreset")
	if f.resetErr != nil {
		return f.resetErr
	}
	holds(f, defaults.Factory())
	f.event = true
	return nil
}

// waits is the wait of a factory reset for tests: it records the wait among
// the keyboard calls and does not sleep.
func (f *fakeKB) waits(d time.Duration) { f.record("wait %v", d) }

// deafAfter is a keyboard that stops answering the names read after its
// first n answers.
type deafAfter struct {
	*fakeKB
	n int
}

func (d *deafAfter) ReadNamesTable() (*proto.Table16, error) {
	if d.n == 0 {
		d.record("read16")
		return nil, errors.New("no answer")
	}
	d.n--
	return d.fakeKB.ReadNamesTable()
}

const (
	resetCalls = "read16, factoryreset, wait 3s, read16, save"
	resetNames = "names after the reset: DEFAULT 01, DEFAULT 02, DEFAULT 03, DEFAULT 04, DEFAULT 05"
)

func TestFactoryResetOrder(t *testing.T) {
	f := newFake(t)
	l := &ledger.Ledger{}
	cfg, owners := threeButtons()
	mustApply(t, f, cfg, l, false)
	n := len(f.calls)

	rep, err := factoryReset(context.Background(), f, l, f.save, f.waits)
	if err != nil {
		t.Fatal(err)
	}
	// A read before the command, the command, the wait, a read after it.
	checkAllCalls(t, f, n, resetCalls)
	if !rep.Began || rep.On != NoProfile {
		t.Errorf("Began = %v, On = %d, want the reset sent and no profile known", rep.Began, rep.On)
	}
	if len(rep.Notes) != 1 || rep.Notes[0] != resetNames {
		t.Errorf("notes %q, want %q", rep.Notes, resetNames)
	}
	fakeHolds(t, f, defaults.Factory())

	// The ledger is emptied whole: no position, no original, no picture
	// known. An apply afterwards sends every picture again.
	if !l.Untouched() {
		t.Error("the ledger still records something after the reset")
	}
	noOriginals(t, l, owners)
	again := mustApply(t, f, cfg, l, false)
	sameOwners(t, "Uploaded", again.Uploaded, owners)
	sameOwners(t, "Skipped", again.Skipped, nil)
}

// The reset is one command: no table is written, no profile switched to and
// no picture sent.
func TestFactoryResetWritesNoTable(t *testing.T) {
	f := newFake(t)
	if _, err := factoryReset(context.Background(), f, seeded(t), f.save, f.waits); err != nil {
		t.Fatal(err)
	}
	resets := 0
	for _, c := range f.calls {
		switch {
		case c == "factoryreset":
			resets++
		case strings.HasPrefix(c, "write"), strings.HasPrefix(c, "upload"), strings.HasPrefix(c, "switch"),
			strings.HasPrefix(c, "fresh"), strings.HasPrefix(c, "type"), c == "notify":
			t.Errorf("the factory reset made the call %q", c)
		}
	}
	if resets != 1 {
		t.Errorf("%d resets sent, want 1", resets)
	}
}

// The same through the keyboard package, down to the reports: exactly one
// feature report starts with a5, it is a5 f2 00 00, and every other report
// set is the selector of a table read. Nothing goes to the stream.
func TestFactoryResetSendsOneResetReportAndNoTable(t *testing.T) {
	d := &device.Fake{}
	names := defaults.Factory().Names.Bytes()
	ready := []byte{0x05, 0x01, 0, 0}
	d.QueueFeature(ready, names, ready, names)
	l := seeded(t)
	rep, err := factoryReset(context.Background(), keyboard.New(d), l, nil, func(time.Duration) {})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Began || !hasNote(rep, resetNames) {
		t.Errorf("Began = %v, notes %q", rep.Began, rep.Notes)
	}
	resets := 0
	for i, b := range d.Features() {
		switch {
		case bytes.Equal(b, []byte{0xa5, 0xf2, 0x00, 0x00}):
			resets++
		case bytes.Equal(b, proto.Select(0, proto.SelNames)):
		default:
			t.Errorf("report %d is % x, want the reset or the selector of the names read", i, b)
		}
	}
	if resets != 1 {
		t.Errorf("%d reset reports set, want 1", resets)
	}
	if frames := d.Frames(); len(frames) != 0 {
		t.Errorf("%d stream frames written, want none", len(frames))
	}
	if !l.Untouched() {
		t.Error("the ledger still records something after the reset")
	}
}

// Restoring the defaults never sends the reset: it writes its tables.
func TestWriteDefaultsNeverSendsTheFactoryReset(t *testing.T) {
	f := newFake(t)
	if _, err := WriteDefaults(context.Background(), f, defaults.Factory(), seeded(t), f.save, NoProfile); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if c == "factoryreset" {
			t.Fatalf("restoring the defaults sent the factory reset: %s", f.since(0))
		}
	}
}

func TestFactoryResetStopsBeforeTheKeyboard(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep, err := factoryReset(ctx, f, l, f.save, f.waits)
	if !errors.Is(err, ErrStopped) || rep.Began {
		t.Fatalf("err = %v, Began = %v, want ErrStopped before anything", err, rep.Began)
	}
	checkAllCalls(t, f, 0, "")
	if l.Positions() != 2 {
		t.Errorf("%d positions, want the ledger as it was", l.Positions())
	}
}

// A keyboard that does not answer the read before the command gets no reset.
func TestFactoryResetNeedsAnAnswerFirst(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	rep, err := factoryReset(context.Background(), &deafAfter{fakeKB: f}, l, f.save, f.waits)
	if err == nil || rep.Began {
		t.Fatalf("err = %v, Began = %v, want an error before the reset", err, rep.Began)
	}
	checkAllCalls(t, f, 0, "read16")
	if l.Positions() != 2 {
		t.Errorf("%d positions, want the ledger as it was", l.Positions())
	}
}

// A reset whose write failed may have reached the keyboard all the same: it
// counts as begun, nothing follows it, and the ledger is left as it was.
func TestFactoryResetWriteFailure(t *testing.T) {
	f := newFake(t)
	f.resetErr = errors.New("no answer")
	l := seeded(t)
	rep, err := factoryReset(context.Background(), f, l, f.save, f.waits)
	if err == nil || !strings.Contains(err.Error(), "no answer") || !rep.Began {
		t.Fatalf("err = %v, Began = %v, want the failure with Began set", err, rep.Began)
	}
	checkAllCalls(t, f, 0, "read16, factoryreset")
	if l.Positions() != 2 {
		t.Errorf("%d positions, want the ledger as it was", l.Positions())
	}
}

// A keyboard that does not answer after the reset is an error that says so.
// The ledger is left as it was: what the keyboard holds is not known.
func TestFactoryResetNeedsAnAnswerAfterwards(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	rep, err := factoryReset(context.Background(), &deafAfter{fakeKB: f, n: 1}, l, f.save, f.waits)
	if err == nil || !strings.HasPrefix(err.Error(), "the keyboard did not answer after the reset: ") || !rep.Began {
		t.Fatalf("err = %v, Began = %v, want the keyboard reported as not answering", err, rep.Began)
	}
	checkAllCalls(t, f, 0, "read16, factoryreset, wait 3s, read16")
	if len(rep.Notes) != 0 {
		t.Errorf("notes %q, want none", rep.Notes)
	}
	if l.Positions() != 2 {
		t.Errorf("%d positions, want the ledger as it was", l.Positions())
	}
}

func TestFactoryResetSaveFailure(t *testing.T) {
	f := newFake(t)
	l := seeded(t)
	rep, err := factoryReset(context.Background(), f, l, func() error { return errors.New("disk full") }, f.waits)
	if err == nil || !strings.Contains(err.Error(), "saving the ledger: disk full") || !rep.Began {
		t.Fatalf("err = %v, Began = %v", err, rep.Began)
	}
	if !l.Untouched() {
		t.Error("the ledger still records something after the reset")
	}
}

// The exported function waits 3 s with the real clock; only that is pinned
// here, without sleeping.
func TestFactoryResetWait(t *testing.T) {
	if resetWait != 3*time.Second {
		t.Errorf("the wait after the reset is %v, want 3 s", resetWait)
	}
}

// The fake refuses a table written right after the reset, as after an event
// of the keyboard; a table read between them is enough.
func TestNoTableRightAfterAFactoryReset(t *testing.T) {
	s := defaults.Factory()
	f := newFake(t)
	f.notified, f.active = true, 1
	if err := f.FactoryReset(); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteNamesTable(s.Names); err == nil || !strings.Contains(err.Error(), "directly after a keyboard event") {
		t.Fatalf("err = %v, want the fake to refuse the write", err)
	}
	if err := f.WriteButtons(s.Buttons[1]); err == nil {
		t.Fatal("the button table was taken right after the reset")
	}
	if _, err := f.ReadNamesTable(); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteNamesTable(s.Names); err != nil {
		t.Errorf("after a read: %v", err)
	}
}
