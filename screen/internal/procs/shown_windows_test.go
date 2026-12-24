// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package procs

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const windowProgram = "COMMANDER_TEST_WINDOW"

func TestShownSeesRealWindows(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("commander-window-%d.exe", os.Getpid())
	file := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(file, data, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(file, "-test.run=^TestWindowProgram$")
	cmd.Env = append(os.Environ(), windowProgram+"=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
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
	t.Cleanup(func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("the program with the window: %v", err)
		}
	})
	answers := bufio.NewReader(out)
	for _, c := range []struct {
		do, answer string
		want       bool
	}{
		{"create", "visible=false minimized=false", false},
		{"show", "visible=true minimized=false", true},
		{"minimize", "visible=true minimized=true", true},
		{"hide", "visible=false", false},
		{"show", "visible=true", true},
		{"destroy", "visible=false", false},
	} {
		if _, err := io.WriteString(in, c.do+"\n"); err != nil {
			t.Fatal(err)
		}
		line, err := answers.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, c.answer) {
			t.Fatalf("%s: the program answered %q, %v", c.do, line, err)
		}
		got, err := Shown([]string{name})
		if err != nil {
			t.Fatal(err)
		}
		if on, ok := got[name]; !ok || on != c.want {
			t.Errorf("after %s: %v, want %v", c.do, got, c.want)
		}
		if ids, err := Here(name); err != nil || !slices.Equal(ids, []uint32{uint32(cmd.Process.Pid)}) {
			t.Errorf("after %s: here %v, %v", c.do, ids, err)
		}
		if on, err := HasWindow(uint32(cmd.Process.Pid)); err != nil || on != c.want {
			t.Errorf("after %s: a window %v, %v, want %v", c.do, on, err, c.want)
		}
		running, err := Running([]string{name})
		if err != nil || !running[name] {
			t.Errorf("after %s: running %v, %v", c.do, running, err)
		}
	}
}

func TestWindowProgram(t *testing.T) {
	if os.Getenv(windowProgram) == "" {
		t.Skip("only as the program of TestShownSeesRealWindows")
	}
	const (
		popup      = 0x80000000
		toolWindow = 0x00000080
		noActivate = 0x08000000
		hide       = 0
		show       = 4
		minimize   = 7
	)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user32 := windows.NewLazySystemDLL("user32.dll")
	class, err := windows.UTF16PtrFromString("STATIC")
	if err != nil {
		t.Fatal(err)
	}
	var window uintptr
	set := func(how uintptr) { user32.NewProc("ShowWindow").Call(window, how) }
	commands := bufio.NewScanner(os.Stdin)
	for commands.Scan() {
		switch commands.Text() {
		case "create":
			offscreen := int32(-30000)
			window, _, err = user32.NewProc("CreateWindowExW").Call(toolWindow|noActivate, uintptr(unsafe.Pointer(class)), 0, popup,
				uintptr(offscreen), uintptr(offscreen), 10, 10, 0, 0, 0, 0)
			if window == 0 {
				t.Fatal(err)
			}
		case "show":
			set(show)
		case "minimize":
			set(minimize)
		case "hide":
			set(hide)
		case "destroy":
			user32.NewProc("DestroyWindow").Call(window)
		}
		iconic, _, _ := user32.NewProc("IsIconic").Call(window)
		fmt.Printf("visible=%v minimized=%v\n", windows.IsWindowVisible(windows.HWND(window)), iconic != 0)
	}
}

func TestVisibleWindowsWhileTheStackGrows(t *testing.T) {
	const deepest = 60
	stop := make(chan struct{})
	var others sync.WaitGroup
	for range 8 {
		others.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				var many sync.WaitGroup
				for depth := range 100 {
					many.Go(func() { useStack(depth) })
				}
				many.Wait()
			}
		})
	}
	for range 10 {
		for depth := range deepest {
			var one sync.WaitGroup
			one.Go(func() {
				if err := listWindowsAt(depth); err != nil {
					t.Errorf("at depth %d: %v", depth, err)
				}
			})
			one.Wait()
		}
	}
	close(stop)
	others.Wait()
}

//go:noinline
func useStack(depth int) int {
	var room [64]byte
	for i := range room {
		room[i] = 0xff
	}
	if depth > 0 {
		return useStack(depth-1) + int(room[depth%len(room)])
	}
	return 0
}

//go:noinline
func listWindowsAt(depth int) error {
	var room [64]byte
	room[depth%len(room)] = 1
	if depth > 0 {
		err := listWindowsAt(depth - 1)
		runtime.KeepAlive(&room)
		return err
	}
	_, err := visibleWindows()
	return err
}
func TestTheSessionOfEveryProgramIsKnown(t *testing.T) {
	var ours uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &ours); err != nil {
		t.Fatal(err)
	}
	if here, err := inThisSession(windows.GetCurrentProcessId()); err != nil || !here {
		t.Errorf("this program: %v, %v", here, err)
	}
	running, err := snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range running {
		here, err := inThisSession(p.id)
		if err != nil {
			t.Errorf("%s: %v", p.name, err)
		}
		const system = 4
		if p.id == system && here != (ours == 0) {
			t.Errorf("%s: here %v, while this program runs in session %d", p.name, here, ours)
		}
	}
	const never = 0xfffffffd
	if here, err := inThisSession(never); err != nil || !here {
		t.Errorf("a program that ended: %v, %v", here, err)
	}
}
