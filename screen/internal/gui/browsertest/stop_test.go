// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const endingEnv = "COMMANDER_BROWSERTEST_ENDING"

func TestStoppedBrowser(t *testing.T) {
	theBrowser(t)
	exe, err := browserPath()
	if err != nil {
		t.Fatal(err)
	}
	b, err := startBrowser(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer b.stop()
	pids, err := b.process.members()
	if err != nil {
		t.Fatal(err)
	}
	if len(pids) < 2 || !alive(pids[0]) {
		t.Fatalf("the browser runs as %v", pids)
	}
	b.stop()
	allGone(t, pids)
	if _, err := os.Stat(b.folder); !os.IsNotExist(err) {
		t.Errorf("its profile is still there: %v", err)
	}
}

func TestBrowserEndsWithTheTest(t *testing.T) {
	theBrowser(t)
	for _, ending := range []string{"panic", "exit", "fail"} {
		t.Run(ending, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestEnding$", "-test.count=1")
			cmd.Env = append(os.Environ(), endingEnv+"="+ending)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("the test did not end with an error:\n%s", out)
			}
			var pids []int
			var folder string
			for _, line := range strings.Split(string(out), "\n") {
				if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "browser "); ok {
					for _, word := range strings.Fields(rest) {
						var pid int
						if n, _ := fmt.Sscanf(word, "pid=%d", &pid); n == 1 {
							pids = append(pids, pid)
						}
					}
				}
				if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "folder "); ok {
					folder = rest
				}
			}
			if len(pids) < 2 || folder == "" {
				t.Fatalf("no browser ran:\n%s", out)
			}
			allGone(t, pids)
			if _, err := os.Stat(folder); ending == "fail" && !os.IsNotExist(err) {
				t.Errorf("its profile is still there: %v", err)
			}
			for end := time.Now().Add(5 * time.Second); os.RemoveAll(folder) != nil && time.Now().Before(end); {
				time.Sleep(50 * time.Millisecond)
			}
		})
	}
}

func TestEnding(t *testing.T) {
	ending := os.Getenv(endingEnv)
	if ending == "" {
		t.Skip("only for TestBrowserEndsWithTheTest")
	}
	b := theBrowser(t)
	pids, err := b.process.members()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Print("browser")
	for _, pid := range pids {
		fmt.Printf(" pid=%d", pid)
	}
	fmt.Printf("\nfolder %s\n", b.folder)
	switch ending {
	case "exit":
		os.Exit(3)
	case "fail":
		t.Fatal("a test that fails")
	}
	go panic("a test that panics")
	select {}
}

func TestMissingBrowserFailsInCI(t *testing.T) {
	for ci, want := range byName(map[string]bool{"true": true, "1": true, "": false, "false": false, "0": false}) {
		if got := mustHaveBrowser(ci); got != want {
			t.Errorf("CI=%q: %v, want %v", ci, got, want)
		}
	}
}

func allGone(t *testing.T, pids []int) {
	t.Helper()
	left := pids
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var still []int
		for _, pid := range left {
			if alive(pid) {
				still = append(still, pid)
			}
		}
		if left = still; len(left) == 0 {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("still running: %v of %v", left, pids)
		}
	}
}
