// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/secondfile"
)

const (
	stopAtEnv   = "COMMANDER_UPDATE_STOP_AT"
	stopExeEnv  = "COMMANDER_UPDATE_STOP_EXE"
	stopFailEnv = "COMMANDER_UPDATE_STOP_FAILS"
	stopCode    = 7
)

func TestMain(m *testing.M) {
	if os.Getenv(stopAtEnv) != "" {
		os.Exit(stoppedUpdate())
	}
	os.Exit(m.Run())
}

func halfDownloads(dir string) []string {
	found, _ := filepath.Glob(filepath.Join(dir, "*.new*"))
	return found
}

func stoppedUpdate() int {
	left, _ := strconv.Atoi(os.Getenv(stopAtEnv))
	var mu sync.Mutex
	at := func() {
		mu.Lock()
		defer mu.Unlock()
		if left--; left == 0 {
			os.Exit(stopCode)
		}
	}
	version, devices = oldTag, "0.5.0:"+sumOf(oldProgram)
	exe := os.Getenv(stopExeEnv)
	g, end := newPretendGithub(func(string, ...any) {})
	defer end()
	g.before = func(http.ResponseWriter, *http.Request, string) { at() }
	g.half = func() {
		deadline := time.Now().Add(10 * time.Second)
		for !slices.ContainsFunc(halfDownloads(filepath.Dir(exe)), func(path string) bool {
			fi, err := os.Stat(path)
			return err == nil && fi.Size() == 2
		}) && len(g.requests()) > 1 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		at()
	}
	starts := 0
	u := &updater{
		current: oldTag, exe: exe, dir: filepath.Dir(exe),
		download: g.client.Download,
		confirm:  func(string) bool { return true },
		notify:   func(string, string, func()) {},
		logf:     func(string, ...any) { at() },
		start: func(string, []string) error {
			at()
			if starts++; starts == 1 && os.Getenv(stopFailEnv) != "" {
				return errors.New("it doesn't start")
			}
			return nil
		},
		files: updateFiles{load: savedUpdateFiles.load, save: func(newFile, oldFile string) error {
			at()
			err := savedUpdateFiles.save(newFile, oldFile)
			at()
			return err
		}},
	}
	newSecondFile(exe, g.client, u, u.logf)
	restart, err := u.install(context.Background(), g.release())
	if err != nil {
		return 1
	}
	_ = restart()
	return 0
}

func (b *startBench) stopUpdate(t *testing.T, n int, fails bool) (isStopped bool) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), stopAtEnv+"="+strconv.Itoa(n), stopExeEnv+"="+b.exe)
	if fails {
		cmd.Env = append(cmd.Env, stopFailEnv+"=1")
	}
	out, err := cmd.CombinedOutput()
	var ended *exec.ExitError
	if err != nil && (!errors.As(err, &ended) || ended.ExitCode() != stopCode) {
		t.Fatalf("%v: %s", err, out)
	}
	return err != nil
}

func (b *startBench) names(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(b.exe))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

func (b *startBench) startWhatIsThere(t *testing.T, parsed startArgs) (tag string) {
	t.Helper()
	tag, built := oldTag, "0.5.0:"+sumOf(oldProgram)
	if read(t, b.exe) == "new" {
		tag, built = newTag, "0.6.0:"+sumOf(newProgram)
	}
	beCommander(t, tag, built)
	c := b.start(t, t.Context(), parsed)
	if got := c.second.Look(); got != secondfile.Ready {
		t.Errorf("Commander %s finds its second file: %s", tag, got)
	}
	return tag
}

func TestAnUpdateBrokenOffAtEveryStep(t *testing.T) {
	for name, c := range map[string]struct {
		isInstalled, fails bool
	}{
		"installed": {isInstalled: true}, "bare": {}, "a new Commander that doesn't start": {isInstalled: true, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			ends := map[string]int{}
			for n := 1; ; n++ {
				b := newStartBench(t)
				write(t, b.exe, "old")
				write(t, b.at(oldSecond), oldProgram)
				noteSecond(t, b.at(oldSecond))
				if c.isInstalled {
					putInstallLocation(t, uninstallKey, filepath.Dir(b.exe))
				}
				isStopped := b.stopUpdate(t, n, c.fails)
				then := b.names(t)
				if got := read(t, b.exe); got != "old" && got != "new" {
					t.Fatalf("stopped at %d, commander.exe holds %q", n, got)
				}
				tag := b.startWhatIsThere(t, startArgs{})
				ends[tag]++
				if len(halfDownloads(filepath.Dir(b.exe))) > 0 {
					t.Error("a download stays")
				}
				if tag == oldTag {
					if want := "commander-devices-0.5.0.exe commander.exe"; b.names(t) != want {
						t.Errorf("after the start of the old one: %s", b.names(t))
					}
					if isStopped := b.stopUpdate(t, 1000, false); isStopped || read(t, b.exe) != "new" {
						t.Error("the next update didn't work")
					}
					b.startWhatIsThere(t, startArgs{updatedFrom: oldTag})
				}
				if want := "commander-devices-0.6.0.exe commander.exe"; b.names(t) != want {
					t.Errorf("at the end: %s", b.names(t))
				}
				if t.Failed() {
					t.Fatalf("stopped at %d with %s; now %s", n, then, b.names(t))
				}
				if !isStopped {
					break
				}
			}
			if ends[oldTag] < 10 || ends[newTag] < 1 {
				t.Errorf("stops that ended in each Commander: %v", ends)
			}
		})
	}
}
