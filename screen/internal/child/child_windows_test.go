// SPDX-License-Identifier: GPL-2.0-or-later

package child

import (
	"fmt"
	"os"
	"os/exec"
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
	c := started(t, "crashes", false)
	pid, err := strconv.ParseUint(line(t, c.Stdout), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	c.Stdin.Close()
	if err := c.Wait(); err != nil {
		t.Fatal(err)
	}
	if result, err := windows.WaitForSingleObject(h, uint32(plenty.Milliseconds())); err != nil || result != windows.WAIT_OBJECT_0 {
		t.Errorf("it still runs: %d, %v", result, err)
	}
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
