// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

var noLinksHere error = windows.ERROR_INVALID_FUNCTION

const pretendEnv = "COMMANDER_OWNFILES_PRETEND"

func TestMain(m *testing.M) {
	switch os.Getenv(pretendEnv) {
	case "":
		os.Exit(m.Run())
	case "lock":
		if _, err := Lock(os.Args[1], 0); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
	fmt.Println("runs")
	io.Copy(io.Discard, os.Stdin)
	os.Exit(0)
}

func running(t *testing.T, program, as string, args ...string) (end func()) {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Env = append(os.Environ(), pretendEnv+"="+as)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	isOver := false
	end = func() {
		if !isOver {
			isOver = true
			cmd.Process.Kill()
			in.Close()
			cmd.Wait()
		}
	}
	t.Cleanup(end)
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "runs\n" {
		t.Fatalf("the program says %q, %v", line, err)
	}
	return end
}

func (w *world) program(name, tail string) string {
	w.t.Helper()
	self, err := os.Executable()
	if err != nil {
		w.t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(w.at(name), append(b, tail...), 0o755); err != nil {
		w.t.Fatal(err)
	}
	got, err := SumOf(w.at(name))
	if err != nil {
		w.t.Fatal(err)
	}
	return got
}

func (w *world) isSum(name, want string) bool {
	got, err := SumOf(w.at(name))
	return err == nil && got == want
}

func (w *world) watch() (looks, missing func() int) {
	var n, gone atomic.Int64
	over, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-over:
				return
			default:
			}
			n.Add(1)
			if _, err := os.Lstat(w.at(exeName)); err != nil {
				gone.Add(1)
			}
		}
	}()
	w.t.Cleanup(func() { close(over); <-done })
	return func() int { return int(n.Load()) }, func() int { return int(gone.Load()) }
}

func TestARunningProgramIsReplacedBothWays(t *testing.T) {
	w := newDisk(t)
	w.disk.patience = time.Second
	oldOne := w.program(exeName, "")
	endOld := running(t, w.at(exeName), "stays")
	looks, missing := w.watch()
	for i := range 30 {
		oldName, newName := fmt.Sprintf("%s.old-%d", exeName, 100+i), fmt.Sprintf("%s.new-%d", exeName, 200+i)
		newOne := w.program(newName, "new")
		in, err := Hold(w.at(newName), newOne)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.disk.Swap(Journal{Old: oldName, New: newName, NewSum: newOne}, in); err != nil {
			t.Fatal(err)
		}
		if !w.isSum(exeName, newOne) || !w.isSum(oldName, oldOne) {
			t.Fatalf("after the swap: %s", w.names())
		}
		if err := os.WriteFile(w.at(exeName), []byte("evil"), 0o755); err == nil {
			t.Fatal("the new program can be replaced before it is started")
		}
		endNew := func() {}
		if i == 0 {
			endNew = running(t, w.at(exeName), "stays")
			w.disk.LetGo()
			if _, then, err := w.disk.Run(Start, Left{}); then != OnTrial || err != nil {
				t.Fatalf("then %s, %v", then, err)
			}
			if _, then, err := w.disk.Run(Start, wayBack); then != StartOld || err != nil {
				t.Fatalf("then %s, %v", then, err)
			}
		} else if _, then, err := w.disk.Run(Died, Left{}); then != StartOld || err != nil {
			t.Fatalf("then %s, %v", then, err)
		}
		w.disk.LetGo()
		if !w.isSum(exeName, oldOne) || !w.isSum(newName, newOne) || w.exists(oldName) {
			t.Fatalf("after the way back: %s", w.names())
		}
		if _, _, err := w.disk.Run(Start, Left{}); (err == nil) != (i > 0) {
			t.Fatalf("cleaning, run %d: %v", i, err)
		}
		endNew()
		if _, _, err := w.disk.Run(Start, Left{}); err != nil || !w.disk.IsClean() || w.exists(newName) {
			t.Fatalf("after its end: %v, %s", err, w.names())
		}
	}
	endOld()
	if looks() < 100 || missing() > 0 {
		t.Errorf("commander.exe was missing in %d of %d looks", missing(), looks())
	}
}

func TestASwapUndoneWhileTheOldProgramRuns(t *testing.T) {
	w := newDisk(t)
	w.program(exeName, "")
	running(t, w.at(exeName), "stays")
	w.put(exeName+".new-6", "new")
	in, err := Hold(w.at(exeName+".new-6"), newSum)
	if err != nil {
		t.Fatal(err)
	}
	in.Close()
	if err := w.disk.Swap(Journal{Old: exeName + ".old-5", New: exeName + ".new-6", NewSum: newSum}, in); err == nil {
		t.Fatal("a closed file was put in place")
	}
	if w.exists(exeName+".old-5") || w.exists(exeName+".new-6") || !w.exists(exeName) || !w.disk.IsClean() {
		t.Errorf("there is %s", w.names())
	}
}

func TestNobodyChangesAHeldFile(t *testing.T) {
	w := newDisk(t)
	w.put("a", "new")
	h, err := Hold(w.at("a"), newSum)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	w.put("b", "evil")
	for what, try := range map[string]func() error{
		"write":             func() error { return os.WriteFile(w.at("a"), []byte("evil"), 0o644) },
		"rename":            func() error { return os.Rename(w.at("a"), w.at("c")) },
		"delete":            func() error { return os.Remove(w.at("a")) },
		"replace":           func() error { return os.Rename(w.at("b"), w.at("a")) },
		"rename the folder": func() error { return os.Rename(w.dir, w.dir+"x") },
	} {
		if err := try(); err == nil {
			t.Errorf("%s works", what)
		}
	}
}

func TestAReadOnlyProgramIsReplacedToo(t *testing.T) {
	w := newDisk(t)
	w.put(exeName+".new-6", "new")
	if err := os.Chmod(w.at(exeName), 0o444); err != nil {
		t.Fatal(err)
	}
	in, err := Hold(w.at(exeName+".new-6"), newSum)
	if err == nil {
		err = w.disk.Swap(Journal{Old: exeName + ".old-5", New: exeName + ".new-6", NewSum: newSum}, in)
	}
	w.disk.LetGo()
	if err != nil || w.text(exeName) != "new" {
		t.Fatalf("%v, and commander.exe holds %q", err, w.text(exeName))
	}
	w.run(Start)
	w.run(Ready)
	w.run(Clean)
	w.check(true)
}

func TestAWayBackThatFailsLeavesTheNewProgramOnTrial(t *testing.T) {
	w := newDisk(t)
	w.put(exeName, "new")
	w.put(exeName+".old-5", "old")
	w.journal(Tried)
	letGo := w.open(exeName, windows.FILE_SHARE_READ)
	if _, then, err := w.disk.Run(Start, wayBack); then != OnTrial || err == nil {
		t.Errorf("then %s, %v", then, err)
	}
	letGo()
	w.disk.LetGo()
	if w.text(exeName) != "new" || w.text(exeName+".old-5") != "old" {
		t.Errorf("there is %s", w.names())
	}
	if _, then, err := w.disk.Run(Start, wayBack); then != StartOld || err != nil {
		t.Errorf("the next start: then %s, %v", then, err)
	}
	w.disk.LetGo()
	if _, _, err := w.disk.Run(Start, Left{}); err != nil {
		t.Error(err)
	}
	w.check(false)
}

func TestALinkIsNoFileOfOurs(t *testing.T) {
	w := newDisk(t)
	target := t.TempDir()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", w.at(exeName+".update"), target).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := w.disk.CheckRoom(); !errors.Is(err, ErrInTheWay) {
		t.Errorf("CheckRoom = %v", err)
	}
	if _, err := Hold(w.at(exeName+".update"), oldSum); !IsOther(err) {
		t.Errorf("Hold = %v", err)
	}
}

func TestTheLockEndsWithTheProgramThatHasIt(t *testing.T) {
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	end := running(t, self, "lock", dir)
	if release, err := Lock(dir, 0); release != nil || !errors.Is(err, ErrLocked) {
		t.Errorf("a second lock: %v", err)
	}
	time.AfterFunc(100*time.Millisecond, end)
	release, err := Lock(dir, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Error(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) > 0 {
		t.Errorf("%q stay", left)
	}
	if _, err := Lock(filepath.Join(dir, "gone"), 0); err == nil {
		t.Error("a lock in a folder that isn't there")
	}
}

func TestARefusalNeverLeavesAMomentWithoutTheProgram(t *testing.T) {
	refused := func(from, to string) error {
		return &os.LinkError{Op: "refused", Old: from, New: to, Err: windows.ERROR_ACCESS_DENIED}
	}
	for name, breaks := range map[string]func(d *Disk){
		"the second name": func(d *Disk) { d.link = refused },
		"a broken drive":  func(d *Disk) { d.link = func(string, string) error { return windows.ERROR_IO_DEVICE } },
		"the replacement": func(d *Disk) { d.replace = func(h *Held, to string) error { return refused(h.Path(), to) } },
		"too many names":  func(d *Disk) { d.link = func(string, string) error { return windows.ERROR_TOO_MANY_LINKS } },
	} {
		w := newDisk(t)
		breaks(w.disk)
		w.put(exeName+".new-6", "new")
		in, err := Hold(w.at(exeName+".new-6"), newSum)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.disk.Swap(Journal{Old: exeName + ".old-5", New: exeName + ".new-6", NewSum: newSum}, in); err == nil {
			t.Errorf("%s: the swap went on", name)
		}
		w.check(false)
		for _, what := range append(w.missing, w.trace...) {
			if strings.HasPrefix(what, exeName+" became") {
				t.Errorf("%s: %s", name, what)
			}
		}
	}
}

func (w *world) open(name string, share uint32) (letGo func()) {
	w.t.Helper()
	path, err := windows.UTF16PtrFromString(w.at(name))
	if err != nil {
		w.t.Fatal(err)
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		w.t.Fatal(err)
	}
	return sync.OnceFunc(func() { windows.CloseHandle(h) })
}

func (w *world) block(name string) {
	w.t.Helper()
	if out, err := exec.Command("icacls", w.at(name), "/deny", "*S-1-1-0:(RD)").CombinedOutput(); err != nil {
		w.t.Fatalf("%v: %s", err, out)
	}
	if _, err := SumOf(w.at(name)); err == nil {
		w.t.Fatalf("%s can still be read", name)
	}
}

func (w *world) swapped(content string) {
	w.t.Helper()
	w.put(exeName+".new-6", content)
	in, err := Hold(w.at(exeName+".new-6"), sum(content))
	if err == nil {
		err = w.disk.Swap(Journal{Old: exeName + ".old-5", New: exeName + ".new-6", NewSum: sum(content)}, in)
	}
	w.disk.LetGo()
	if err != nil {
		w.t.Fatal(err)
	}
}

func TestANewProgramThatWindowsBlocksIsPutAway(t *testing.T) {
	w := newDisk(t)
	w.swapped("new")
	w.block(exeName)
	if _, then, err := w.disk.Run(Died, Left{}); then != StartOld || err != nil {
		t.Errorf("then %s, %v", then, err)
	}
	w.disk.LetGo()
	if w.text(exeName) != "old" {
		t.Fatalf("commander.exe holds %q, and there is %s", w.text(exeName), w.names())
	}
	if _, _, err := w.disk.Run(Start, Left{}); err != nil {
		t.Error(err)
	}
	w.check(false)
}

func TestANewProgramThatRunsAndIsBlockedIsMovedAside(t *testing.T) {
	w := newDisk(t)
	oldOne := w.program(exeName, "")
	newOne := w.program(exeName+".new-6", "new")
	in, err := Hold(w.at(exeName+".new-6"), newOne)
	if err == nil {
		err = w.disk.Swap(Journal{Old: exeName + ".old-5", New: exeName + ".new-6", NewSum: newOne}, in)
	}
	if err != nil {
		t.Fatal(err)
	}
	w.disk.LetGo()
	end := running(t, w.at(exeName), "stays")
	w.block(exeName)
	if _, then, err := w.disk.Run(Died, Left{}); then != StartOld || err != nil {
		t.Errorf("then %s, %v", then, err)
	}
	w.disk.LetGo()
	if !w.isSum(exeName, oldOne) || !w.exists(exeName+".new-6") {
		t.Errorf("there is %s", w.names())
	}
	end()
}

func TestABlockedProgramThatIsRemovedInTheMeantime(t *testing.T) {
	w := newDisk(t)
	w.swapped("new")
	tries := 0
	replace := w.disk.replace
	w.block(exeName)
	w.disk.replace = func(h *Held, to string) error {
		if tries++; tries < 3 {
			return windows.ERROR_VIRUS_INFECTED
		}
		os.Remove(w.at(exeName))
		return replace(h, to)
	}
	_, then, err := w.disk.Run(Died, Left{})
	w.disk.LetGo()
	if then != StartOld || err != nil || w.text(exeName) != "old" {
		t.Errorf("then %s, %v, and commander.exe holds %q", then, err, w.text(exeName))
	}
}

func TestAFileThatIsHeldWhenANewVersionIsUp(t *testing.T) {
	for _, name := range []string{exeName, exeName + ".update"} {
		w := newDisk(t)
		w.swapped("new")
		if _, then, err := w.disk.Run(Start, Left{}); then != OnTrial || err != nil {
			t.Fatalf("then %s, %v", then, err)
		}
		letGo := w.open(name, 0)
		t.Cleanup(letGo)
		_, _, err := w.disk.Run(Ready, Left{})
		letGo()
		if j, jerr := w.disk.read(); jerr != nil || (j.State == Up) != (err == nil) {
			t.Errorf("%s is held: Run says %v, and the note %v, %v", name, err, j, jerr)
		}
	}
}

func TestAWrittenOverNoteStaysOne(t *testing.T) {
	w := newDisk(t)
	w.swapped("new")
	w.disk.create = noRoom
	for _, state := range []State{Tried, Undone, Up, Made, Undone} {
		j, err := w.disk.read()
		if err != nil {
			t.Fatal(err)
		}
		j.State = state
		if err := w.disk.write(*j); err != nil {
			t.Fatal(err)
		}
		if got, err := w.disk.read(); err != nil || *got != *j {
			t.Errorf("%s: read %v, %v", state, got, err)
		}
	}
	other := Journal{State: Made, Old: exeName + ".old-9", New: exeName + ".new-9", OldSum: oldSum, NewSum: newSum}
	if err := w.disk.write(other); !errors.Is(err, windows.ERROR_DISK_FULL) {
		t.Errorf("the note of another update is written over: %v", err)
	}
}

func noRoom(path string) (*os.File, error) {
	return nil, &os.PathError{Op: "open", Path: path, Err: windows.ERROR_DISK_FULL}
}
