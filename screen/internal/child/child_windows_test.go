// SPDX-License-Identifier: GPL-2.0-or-later

package child

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func onlyHere(mode string) int {
	self, err := os.Executable()
	if err != nil {
		return 1
	}
	switch mode {
	case "tells":
		dir, _ := os.Getwd()
		fmt.Printf("%q %q %q\n", os.Args[1:], dir, os.Getenv("COMMANDER_CHILD_TEST"))
		return 0
	case "marks":
		if os.WriteFile(os.Args[2], nil, 0o600) != nil {
			return 1
		}
		return 0
	case "starts", "breaks away":
		other := exec.Command(self, "deaf")
		if mode == "breaks away" {
			other.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
		}
		if err := other.Start(); err != nil {
			fmt.Println("refused")
			return 0
		}
		fmt.Println("started")
		other.Process.Kill()
		other.Wait()
		return 0
	case "crashes":
		c, err := Start(Options{Program: self, Args: []string{"deaf"}, Alone: true})
		if err != nil {
			return 1
		}
		pid := make([]byte, 16)
		n, err := c.Stdout.Read(pid)
		if err != nil {
			return 1
		}
		os.Stdout.Write(pid[:n])
		fmt.Scanln()
		return 0
	case "crashes before it runs":
		job, err := newJob(true)
		if err != nil {
			return 1
		}
		cmd := exec.Command(self, "deaf")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		made, err := create(cmd, job)
		if err != nil {
			return 1
		}
		fmt.Println(made.ProcessId)
		fmt.Scanln()
		return 0
	}
	return 1
}

func TestAProgramStartsNoOtherWhenAlone(t *testing.T) {
	for _, mode := range []string{"starts", "breaks away"} {
		for alone, want := range map[bool]string{true: "refused", false: "started"} {
			if got := line(t, started(t, mode, alone).Stdout); got != want {
				t.Errorf("%q, alone %v: %s, want %s", mode, alone, got, want)
			}
		}
	}
}

func TestEndedOnlyOnceWindowsSaysSo(t *testing.T) {
	c := started(t, "deaf", true)
	line(t, c.Stdout)
	empty, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(empty)
	own := c.group.job
	c.group.job = empty
	began := time.Now()
	ended := c.End(100 * time.Millisecond)
	took := time.Since(began)
	c.group.job = own
	if ended || c.Ended() || took < 100*time.Millisecond {
		t.Errorf("ended after %v: %v and %v, while it still runs", took, ended, c.Ended())
	}
	if !c.End(plenty) || !c.Ended() {
		t.Error("it still runs after the second End")
	}
}

func TestAProgramEndsWithTheOneThatStartedIt(t *testing.T) {
	for _, mode := range []string{"crashes", "crashes before it runs"} {
		c := started(t, mode, false)
		pid, err := strconv.ParseUint(line(t, c.Stdout), 10, 32)
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(h)
		defer windows.TerminateProcess(h, 1)
		c.Stdin.Close()
		if err := c.Wait(); err != nil {
			t.Fatal(err)
		}
		if result, err := windows.WaitForSingleObject(h, 5000); err != nil || result != windows.WAIT_OBJECT_0 {
			t.Errorf("%s: it is still there: %d, %v", mode, result, err)
		}
	}
}

func TestAProgramGetsItsArgumentsItsFolderAndItsSettings(t *testing.T) {
	t.Setenv("COMMANDER_CHILD_TEST", `a "b" \`)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "with a space")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	args := []string{"tells", "", `c "d" \`, "e\tf", "\u00e9\u4e16"}
	c, err := Start(Options{Program: self, Args: args, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	want := fmt.Sprintf("%q %q %q", args, dir, `a "b" \`)
	if got := line(t, c.Stdout); got != want {
		t.Errorf("%s, want %s", got, want)
	}
	c.Wait()
}

var handleCount = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount")

func handles(t *testing.T) int {
	t.Helper()
	var n uint32
	if ok, _, err := handleCount.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&n))); ok == 0 {
		t.Fatal(err)
	}
	return int(n)
}

func linked(t *testing.T, link, folder string) {
	t.Helper()
	os.Remove(link)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, folder).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func copied(t *testing.T, folder string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "program.exe")
	if err := os.WriteFile(path, text, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOnlyTheFileThatWasOpenedRuns(t *testing.T) {
	dir := t.TempDir()
	good, other, link := filepath.Join(dir, "good"), filepath.Join(dir, "other"), filepath.Join(dir, "link")
	copied(t, good)
	copied(t, other)
	linked(t, link, good)
	path := filepath.Join(link, "program.exe")
	image, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	marker := filepath.Join(dir, "marker")
	start := func() (*Child, error) {
		return Start(Options{Program: path, Args: []string{"marks", marker}, Alone: true, Image: image})
	}
	c, err := start()
	if err != nil {
		t.Fatal(err)
	}
	c.Wait()
	c.Close()
	if err := os.Remove(marker); err != nil {
		t.Fatalf("the program itself did not run: %v", err)
	}
	linked(t, link, other)
	if c, err := start(); c != nil || !errors.Is(err, ErrOtherFile) {
		t.Fatalf("another file in its place: %v, %v", c, err)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("the other file ran")
	}
	if err := os.WriteFile(filepath.Join(other, "program.exe"), []byte("free"), 0o600); err != nil {
		t.Errorf("the other file is still in use: %v", err)
	}
}

func TestStartCheckedRunsOnlyTheFileThatWasOpened(t *testing.T) {
	dir := t.TempDir()
	good, other := copied(t, filepath.Join(dir, "good")), copied(t, filepath.Join(dir, "other"))
	image, err := os.Open(good)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	marker := filepath.Join(dir, "marker")
	p, err := StartChecked(good, []string{"marks", marker}, image)
	if err != nil {
		t.Fatal(err)
	}
	if state, err := p.Wait(); err != nil || state.ExitCode() != 0 {
		t.Errorf("it ended with %v, %v", state, err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatalf("the program itself did not run: %v", err)
	}
	if p, err := StartChecked(other, []string{"marks", marker}, image); p != nil || !errors.Is(err, ErrOtherFile) {
		t.Fatalf("another file: %v, %v", p, err)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("the other file ran")
	}
	if err := os.WriteFile(other, []byte("free"), 0o600); err != nil {
		t.Errorf("the other file is still in use: %v", err)
	}
	if p, err := StartChecked(filepath.Join(dir, "gone.exe"), nil, image); p != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a program that isn't there: %v, %v", p, err)
	}
}
