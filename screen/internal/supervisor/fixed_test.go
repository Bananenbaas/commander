// SPDX-License-Identifier: GPL-2.0-or-later

package supervisor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// fixedLine is the log line of a reload Commander makes by itself.
const fixedLine = "the configuration folder changed and loads again: reloading the configuration"

// testSettle is settleTime in these tests: several polls.
const testSettle = 6 * testPoll

// folder stands in for the configuration folder's mark, which the test
// changes by hand, and counts the loads and the calls of Options.Reloaded.
type folder struct {
	mu       sync.Mutex
	mark     int
	loads    atomic.Int32
	reloaded atomic.Int32
}

func (d *folder) change() {
	d.mu.Lock()
	d.mark++
	d.mu.Unlock()
}

func (d *folder) markOf(string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return fmt.Sprint(d.mark)
}

// fixedSupervisor serves a supervisor over f whose folder mark is d's. edit,
// when not nil, changes the options first.
func fixedSupervisor(t *testing.T, f *fake, d *folder, edit func(*Options, string)) *Supervisor {
	t.Helper()
	dir := t.TempDir()
	o := f.options()
	load := o.Load
	o.Load = func(dir string) (*layout.Config, error) {
		d.loads.Add(1)
		return load(dir)
	}
	o.Reloaded = func() { d.reloaded.Add(1) }
	if edit != nil {
		edit(&o, dir)
	}
	s, err := New(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	s.markOf = d.markOf
	s.settle = testSettle
	serve(t, s)
	return s
}

// failedToLoad serves a supervisor whose configuration does not load and
// waits for Failed.
func failedToLoad(t *testing.T, f *fake, d *folder) *Supervisor {
	t.Helper()
	f.loadErr = errors.New("a.toml: unknown key \"colour\"")
	s := fixedSupervisor(t, f, d, nil)
	eventually(t, "Failed", func() bool { return f.last().Phase == Failed })
	return s
}

// quiet waits long enough for an automatic reload to have fired.
func quiet() { time.Sleep(testSettle + 6*testPoll) }

func TestFixedFolderReloadsOnce(t *testing.T) {
	f := newFake()
	d := &folder{}
	failedToLoad(t, f, d)
	f.set(func() { f.loadErr = nil })
	d.change()
	eventually(t, "Running", func() bool { return f.last().Phase == Running && f.nStarts() == 1 })
	if st := f.last(); st.Err != "" {
		t.Fatalf("state %+v, want Running without an error", st)
	}
	quiet()
	if n := f.nStarts(); n != 1 {
		t.Fatalf("%d starts, want 1", n)
	}
	if n := f.logged(fixedLine); n != 1 {
		t.Fatalf("the automatic reload logged %d times, want 1", n)
	}
	if n := d.reloaded.Load(); n != 1 {
		t.Fatalf("Reloaded called %d times, want 1", n)
	}
}

func TestUnchangedFolderIsNotReloaded(t *testing.T) {
	f := newFake()
	d := &folder{}
	failedToLoad(t, f, d)
	// Fixed, but by nothing that shows in the folder: the tray's reload is
	// what is left.
	f.set(func() { f.loadErr = nil })
	n := d.loads.Load()
	quiet()
	if got := d.loads.Load(); got != n || f.nStarts() != 0 {
		t.Fatalf("%d loads and %d starts without a change, want none", got-n, f.nStarts())
	}
}

func TestFolderThatStillFailsIsNotReloaded(t *testing.T) {
	f := newFake()
	d := &folder{}
	failedToLoad(t, f, d)
	states := f.nStates()
	n := d.loads.Load()
	d.change() // saved, but still broken
	quiet()
	quiet()
	if got := d.loads.Load(); got != n+1 {
		t.Fatalf("%d loads after one change, want 1: no loop", got-n)
	}
	if f.nStarts() != 0 || f.logged(fixedLine) != 0 || d.reloaded.Load() != 0 {
		t.Fatal("a folder that still does not load was reloaded")
	}
	if got := f.nStates(); got != states {
		t.Fatalf("%d states after the change, want none: the failure is not told again", got-states)
	}
	// A half-saved file is the same case: once the rest is saved, it loads.
	f.set(func() { f.loadErr = nil })
	d.change()
	eventually(t, "Running", func() bool { return f.last().Phase == Running && f.nStarts() == 1 })
}

func TestFolderMustSettleFirst(t *testing.T) {
	f := newFake()
	d := &folder{}
	failedToLoad(t, f, d)
	f.set(func() { f.loadErr = nil })
	// An editor or a user that keeps writing: the folder changes at every
	// poll for longer than the settle time.
	end := time.Now().Add(2 * testSettle)
	var changed time.Time
	for time.Now().Before(end) {
		changed = time.Now()
		d.change()
		time.Sleep(testPoll / 2)
	}
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d starts while the folder kept changing, want none", n)
	}
	eventually(t, "Running", func() bool { return f.nStarts() == 1 })
	if waited := time.Since(changed); waited < testSettle {
		t.Fatalf("reloaded %v after the last change, want at least %v", waited, testSettle)
	}
}

func TestRunningCommanderIsNotReloadedOnAChange(t *testing.T) {
	f := newFake()
	d := &folder{}
	fixedSupervisor(t, f, d, nil)
	eventually(t, "Running", func() bool { return f.nStarts() == 1 })
	n := d.loads.Load()
	d.change()
	quiet()
	if got := d.loads.Load(); got != n || f.nStarts() != 1 || f.logged(fixedLine) != 0 {
		t.Fatalf("%d loads and %d starts after a change, want the running loop left alone", got-n, f.nStarts())
	}
}

func TestLoopErrorIsNotReloadedOnAChange(t *testing.T) {
	f := newFake()
	d := &folder{}
	f.loopErr = errors.New("run: broken")
	fixedSupervisor(t, f, d, nil)
	eventually(t, "Failed", func() bool { return f.last().Phase == Failed })
	d.change()
	quiet()
	if n := f.nStarts(); n != 1 || f.logged(fixedLine) != 0 {
		t.Fatalf("%d starts after a change, want 1: the loop's failure waits for the user", n)
	}
}

func TestNoReloadWhileWorkRuns(t *testing.T) {
	f := newFake()
	d := &folder{}
	s := failedToLoad(t, f, d)
	f.set(func() { f.defaultsFor = 2 * testSettle })
	s.SaveDefaultsAgain()
	<-f.defaultsStarted
	f.set(func() { f.loadErr = nil })
	d.change()
	time.Sleep(testSettle + 4*testPoll)
	if n := f.nStarts(); n != 0 {
		t.Fatalf("%d starts while the defaults were saved, want none", n)
	}
	eventually(t, "Running after the work", func() bool { return f.nStarts() == 1 })
	f.mu.Lock()
	end := f.defaultsEnd
	f.mu.Unlock()
	if end.IsZero() {
		t.Fatal("reloaded before the work ended")
	}
	if n := f.logged(fixedLine); n != 1 {
		t.Fatalf("the automatic reload logged %d times, want 1", n)
	}
}

func TestNoReloadWhileSwitchedOff(t *testing.T) {
	f := newFake()
	d := &folder{}
	f.loadErr = errors.New("a.toml: unknown key")
	fixedSupervisor(t, f, d, func(o *Options, _ string) { o.Off = true })
	eventually(t, "Off", func() bool { return f.last().Phase == Off })
	f.set(func() { f.loadErr = nil })
	d.change()
	quiet()
	if n := d.loads.Load(); n != 0 || f.nStarts() != 0 {
		t.Fatalf("%d loads and %d starts while off, want none", n, f.nStarts())
	}
}

func TestNoReloadAtRest(t *testing.T) {
	f := newFake()
	d := &folder{}
	f.loadErr = errors.New("a.toml: unknown key")
	fixedSupervisor(t, f, d, func(_ *Options, dir string) {
		if err := defaults.SetRest(dir, defaults.RestDefaults); err != nil {
			t.Fatal(err)
		}
	})
	eventually(t, "Resting", func() bool { return f.last().Phase == Resting })
	n := d.loads.Load()
	f.set(func() { f.loadErr = nil })
	d.change()
	quiet()
	if got := d.loads.Load(); got != n || f.nStarts() != 0 {
		t.Fatalf("%d loads and %d starts at rest, want none", got-n, f.nStarts())
	}
}

// A save from the window reloads or applies by itself; once that has worked
// the automatic reload has nothing left to do.
func TestSaveThatFixesItIsNotReloadedAgain(t *testing.T) {
	f := newFake()
	d := &folder{}
	s := failedToLoad(t, f, d)
	f.set(func() { f.loadErr = nil })
	d.change()
	s.Apply()
	eventually(t, "Running after the Apply", func() bool { return f.nStarts() == 1 && f.last().Phase == Running })
	quiet()
	if n := f.nStarts(); n != 1 || f.logged(fixedLine) != 0 {
		t.Fatalf("%d starts, want only the Apply's", n)
	}
}

// The real mark sees a TOML file written in the folder.
func TestFolderMarkSeesAWrite(t *testing.T) {
	dir := t.TempDir()
	before := layout.FolderMark(dir)
	if err := os.WriteFile(filepath.Join(dir, "a.toml"), []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if layout.FolderMark(dir) == before {
		t.Fatal("the mark did not change with a new file")
	}
}
