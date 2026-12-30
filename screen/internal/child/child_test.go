// SPDX-License-Identifier: GPL-2.0-or-later

package child

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const (
	fakeEnv = "COMMANDER_FAKE_CHILD"
	plenty  = 30 * time.Second
)

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) == "1" {
		os.Exit(fakeProgram(os.Args[1]))
	}
	os.Setenv(fakeEnv, "1")
	os.Exit(m.Run())
}

func fakeProgram(mode string) int {
	switch mode {
	case "echo":
		fmt.Fprintln(os.Stderr, "ready")
		io.Copy(os.Stdout, os.Stdin)
		return 3
	case "deaf":
		fmt.Println(os.Getpid())
		time.Sleep(10 * time.Minute)
		return 0
	}
	return onlyHere(mode)
}

func started(t *testing.T, mode string, alone bool) *Child {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c, err := Start(Options{Program: self, Args: []string{mode}, Dir: t.TempDir(), Alone: alone})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !c.End(plenty) {
			t.Error("the program still runs")
		}
		c.Close()
	})
	return c
}

func line(t *testing.T, r io.Reader) string {
	t.Helper()
	s, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatalf("read %q: %v", s, err)
	}
	return s[:len(s)-1]
}

func TestAProgramTalksOverItsPipes(t *testing.T) {
	c := started(t, "echo", false)
	if got := line(t, c.Stderr); got != "ready" {
		t.Errorf("standard error: %q", got)
	}
	fmt.Fprintln(c.Stdin, "hello")
	if got := line(t, c.Stdout); got != "hello" {
		t.Errorf("standard output: %q", got)
	}
	if c.Ended() {
		t.Error("it counts as ended while it reads")
	}
	c.Stdin.Close()
	for range 2 {
		var exit *exec.ExitError
		if err := c.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 3 {
			t.Errorf("Wait: %v, want exit code 3", err)
		}
	}
	if !c.Ended() {
		t.Error("it doesn't count as ended after its end")
	}
}

func TestEndStopsAProgramThatDoesNotListen(t *testing.T) {
	c := started(t, "deaf", true)
	line(t, c.Stdout)
	if c.Ended() {
		t.Error("it counts as ended while it runs")
	}
	for range 2 {
		if !c.End(plenty) || !c.Ended() {
			t.Fatal("it still runs")
		}
	}
	if err := c.Wait(); err == nil {
		t.Error("a program that was stopped ended without an error")
	}
	c.Close()
	c.Close()
	if !c.End(0) {
		t.Error("End after Close says that it runs")
	}
}

func TestAProgramThatIsNotThere(t *testing.T) {
	c, err := Start(Options{Program: filepath.Join(t.TempDir(), "gone.exe")})
	if c != nil || !errors.Is(err, fs.ErrNotExist) || Refused(err) {
		t.Errorf("Start: %v, %v", c, err)
	}
}
