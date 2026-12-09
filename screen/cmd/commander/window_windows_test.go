// SPDX-License-Identifier: GPL-2.0-or-later

//go:build windows

package main

import (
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

	"github.com/Bananenbaas/commander/screen/internal/control"
	"github.com/Bananenbaas/commander/screen/internal/pipe"
)

// helperPipeEnv makes this test binary, started again by a test, dial the
// pipe it names as a window would (TestHelperWindow). Only the tests read it.
const helperPipeEnv = "COMMANDER_TEST_HELPER_PIPE"

var testPipes atomic.Int64

// testPipeName returns a pipe name of this test and process only, never
// the name of the Commander that may run on this machine.
func testPipeName(t *testing.T) string {
	n := strings.NewReplacer("/", "-", " ", "-").Replace(t.Name())
	return fmt.Sprintf(`\\.\pipe\Commander-test-%s-%d-%d`, n, os.Getpid(), testPipes.Add(1))
}

// logLines records log lines.
type logLines struct {
	mu    sync.Mutex
	lines []string
}

func (l *logLines) logf(format string, args ...any) {
	l.mu.Lock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
	l.mu.Unlock()
}

func (l *logLines) with(part string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for _, s := range l.lines {
		if strings.Contains(s, part) {
			out = append(out, s)
		}
	}
	return out
}

// testServer is a window server on a pipe of the test's own.
func testServer(t *testing.T, newName func() (string, error)) (*windowServer, *logLines) {
	t.Helper()
	logs := &logLines{}
	ws := &windowServer{svc: control.New(control.Deps{Dir: t.TempDir()}), logf: logs.logf, newName: newName}
	ws.ctl = &windowCtl{connected: ws.conn.connected}
	if err := ws.listen(); err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(ws.stop)
	return ws, logs
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestHelperWindow is not a test: started by the tests below with
// helperPipeEnv set, it dials that pipe and reads until it is closed.
func TestHelperWindow(t *testing.T) {
	name := os.Getenv(helperPipeEnv)
	if name == "" {
		t.Skip("only run as a helper process")
	}
	c, err := pipe.Dial(name, 5*time.Second)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	io.Copy(io.Discard, c)
	c.Close()
}

// startHelper starts this test binary as a window that ws started.
func startHelper(t *testing.T, ws *windowServer) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperWindow$", "-test.count=1")
	cmd.Env = append(withoutEnv(os.Environ(), helperPipeEnv), helperPipeEnv+"="+ws.pipeName())
	if err := ws.kids.start(cmd, t.Logf); err != nil {
		t.Fatalf("start the helper: %v", err)
	}
	return cmd
}

// readEnds reports whether a read on c ends within a few seconds.
func readEnds(c io.Reader) bool {
	done := make(chan struct{})
	go func() {
		io.Copy(io.Discard, c)
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(5 * time.Second):
		return false
	}
}

func TestWindowServerRefusesOtherClients(t *testing.T) {
	ws, logs := testServer(t, func() (string, error) { return testPipeName(t), nil })

	// This test process did not start as a window of ws: it is cut off and
	// holds nothing, twice in a row.
	for i := range 2 {
		c, err := pipe.Dial(ws.pipeName(), 5*time.Second)
		if err != nil {
			t.Fatalf("Dial %d: %v", i, err)
		}
		if !readEnds(c) {
			t.Fatalf("the connection of a client ws did not start stays open")
		}
		c.Close()
		if ws.conn.connected() {
			t.Fatal("a client ws did not start holds the connection")
		}
	}
	waitFor(t, "a refusal is logged", func() bool { return len(logs.with("was refused")) > 0 })
	lines := logs.with("was refused")
	if len(lines) != 1 {
		t.Fatalf("refusal lines = %q; want one for two refusals within a minute", lines)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	want := fmt.Sprintf("a window connection was refused: %s (process %d) is not a window Commander started", filepath.Base(self), os.Getpid())
	if lines[0] != want {
		t.Fatalf("refusal line = %q; want %q", lines[0], want)
	}
	if strings.Contains(lines[0], `\`) {
		t.Fatalf("refusal line %q holds a folder", lines[0])
	}

	// The next client, a window ws started, connects.
	cmd := startHelper(t, ws)
	pid := uint32(cmd.Process.Pid)
	waitFor(t, "the started window is connected", ws.conn.connected)
	if got := ws.conn.livePID(); got != pid {
		t.Fatalf("live window process = %d; want %d", got, pid)
	}
	if !ws.kids.has(pid) {
		t.Fatal("the running window is not listed")
	}
	// When its connection ends, the window exits; it is no longer listed
	// then.
	ws.conn.closeAll()
	waitFor(t, "the window process has ended", func() bool { return !ws.kids.has(pid) })
}

func TestWindowServerServesAWindowAgain(t *testing.T) {
	ws, _ := testServer(t, func() (string, error) { return testPipeName(t), nil })
	for i := range 2 {
		cmd := startHelper(t, ws)
		pid := uint32(cmd.Process.Pid)
		waitFor(t, "the started window is connected", func() bool { return ws.conn.livePID() == pid })
		// Closing the window: Commander's side of it is closed here, as
		// when the window process ends.
		ws.conn.mu.Lock()
		live := ws.conn.live
		ws.conn.mu.Unlock()
		live.Close()
		waitFor(t, fmt.Sprintf("window %d has ended", i), func() bool { return !ws.kids.has(pid) })
		if ws.conn.connected() {
			t.Fatalf("window %d still counts as connected", i)
		}
	}
}

func TestWindowKidsHasNoStranger(t *testing.T) {
	var k windowKids
	if k.has(0) || k.has(uint32(os.Getpid())) {
		t.Fatal("an empty list has a process")
	}
}

func TestListenTakesAnotherNameWhenTaken(t *testing.T) {
	taken := testPipeName(t)
	other, err := pipe.Listen(taken)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() { other.Close() })
	fresh := testPipeName(t)
	names := []string{taken, fresh}
	ws, _ := testServer(t, func() (string, error) {
		n := names[0]
		names = names[1:]
		return n, nil
	})
	if got := ws.pipeName(); got != fresh {
		t.Fatalf("pipe name = %q; want the second name %q", got, fresh)
	}
}

func TestWindowPipeName(t *testing.T) {
	fixed, err := pipe.Name()
	if err != nil {
		t.Fatalf("pipe.Name: %v", err)
	}
	handed, err := pipe.NewName()
	if err != nil {
		t.Fatalf("pipe.NewName: %v", err)
	}
	for _, c := range []struct {
		env  string
		set  bool
		want string
	}{
		{handed, true, handed},
		// Started by a Commander older than this one, during an update.
		{"", false, fixed},
		// Not a name of this user's: the fixed one, as without it.
		{`\\.\pipe\somewhere-else`, true, fixed},
	} {
		if c.set {
			t.Setenv(windowPipeEnv, c.env)
		} else {
			os.Unsetenv(windowPipeEnv)
		}
		got, err := windowPipeName(t.Logf)
		if err != nil {
			t.Fatalf("windowPipeName: %v", err)
		}
		if got != c.want {
			t.Fatalf("windowPipeName with %q = %q; want %q", c.env, got, c.want)
		}
		if _, ok := os.LookupEnv(windowPipeEnv); ok {
			t.Fatalf("%s is still in the environment", windowPipeEnv)
		}
	}
}

func TestWithoutEnv(t *testing.T) {
	got := withoutEnv([]string{"A=1", "commander_window_pipe=x", windowPipeEnv + "=y", "B=2=3"}, windowPipeEnv)
	if strings.Join(got, ";") != "A=1;B=2=3" {
		t.Fatalf("withoutEnv = %q", got)
	}
}
