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

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
)

const (
	stopAtEnv   = "COMMANDER_UPDATE_STOP_AT"
	stopExeEnv  = "COMMANDER_UPDATE_STOP_EXE"
	stopModeEnv = "COMMANDER_UPDATE_STOP_MODE"
	stopCode    = 7
)

func TestMain(m *testing.M) {
	if os.Getenv(stopAtEnv) != "" {
		os.Exit(stoppedUpdate())
	}
	if mode := os.Getenv(realEnv); mode != "" {
		os.Exit(pretendCommander(mode))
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
	mode := os.Getenv(stopModeEnv)
	logf := func(string, ...any) { at() }
	u := &updater{
		current: oldTag, exe: exe, dir: filepath.Dir(exe),
		download: g.client.Download,
		confirm:  func(string) bool { return true },
		notify:   func(string, string, func()) {},
		logf:     logf,
		hasLetGo: !strings.Contains(mode, "nobody waits"), upWait: 10 * time.Second, upLook: time.Millisecond,
		files: updateFiles{load: savedUpdateFiles.load, save: func(f appdata.UpdateFiles) error {
			at()
			err := savedUpdateFiles.save(f)
			at()
			return err
		}},
	}
	u.start = func(exe string, args []string, _ *os.File) (<-chan string, error) {
		at()
		content, err := readHeld(exe)
		if err != nil {
			return nil, err
		}
		isNew := string(content) == "new"
		if isNew && mode == "fails" {
			return nil, errors.New("it doesn't start")
		}
		version, devices = oldTag, "0.5.0:"+sumOf(oldProgram)
		parsed := startArgs{dir: args[0]}
		if isNew {
			version, devices = newTag, "0.6.0:"+sumOf(newProgram)
			parsed.updatedFrom = args[2]
		}
		c := &commanderRun{out: realOutside(), exe: exe, args: args, parsed: parsed, logf: logf, updCtx: context.Background(), upd: &updater{logf: logf, notify: u.notify}, guests: noGuests()}
		c.second = newSecondFile(exe, g.client, c.upd, logf)
		c.lookAtUpdate()
		c.own.trial, c.own.pause = time.Millisecond, time.Millisecond
		if isNew && strings.Contains(mode, "dies") {
			c.own.release()
		} else {
			c.settleFiles()
		}
		over := make(chan string, 1)
		over <- "exit status 1"
		return over, nil
	}
	newSecondFile(exe, g.client, u, u.logf)
	restart, err := u.install(context.Background(), g.release())
	if err != nil {
		return 1
	}
	_ = restart()
	return 0
}

func (b *startBench) stopUpdate(t *testing.T, n int, mode string) (isStopped bool) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), stopAtEnv+"="+strconv.Itoa(n), stopExeEnv+"="+b.exe, stopModeEnv+"="+mode)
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
	if b.isBack {
		return b.startWhatIsThere(t, startArgs{})
	}
	if got := c.second.Look(); got != secondfile.Ready {
		t.Errorf("Commander %s finds its second file: %s", tag, got)
	}
	return tag
}

func startsNothing(t *testing.T) {
	t.Helper()
	was := startProgram
	startProgram = starts(func(string, []string) error { return nil })
	t.Cleanup(func() { startProgram = was })
}

func TestAnUpdateBrokenOffAtEveryStep(t *testing.T) {
	startsNothing(t)
	for name, c := range map[string]struct {
		isInstalled bool
		mode        string
	}{
		"installed":                          {isInstalled: true},
		"bare":                               {},
		"nobody waits":                       {isInstalled: true, mode: "nobody waits"},
		"a new Commander that doesn't start": {isInstalled: true, mode: "fails"},
		"a new Commander that dies":          {isInstalled: true, mode: "dies"},
		"one that dies, and nobody waits":    {isInstalled: true, mode: "dies, nobody waits"},
	} {
		t.Run(name, func(t *testing.T) {
			ends := map[string]int{}
			for n := 1; ; n++ {
				b := newStartBench(t)
				write(t, b.exe, "old")
				write(t, b.exe+".old", "someone's copy")
				write(t, b.at(oldSecond), oldProgram)
				noteSecond(t, b.at(oldSecond))
				if c.isInstalled {
					putInstallLocation(t, uninstallKey, filepath.Dir(b.exe))
				}
				isStopped := b.stopUpdate(t, n, c.mode)
				then := b.names(t)
				if got, err := readFile(b.exe); err != nil || string(got) != "old" && string(got) != "new" {
					t.Fatalf("stopped at %d, commander.exe holds %q, %v; there is %s", n, got, err, then)
				}
				b.dies = strings.Contains(c.mode, "dies")
				tag, starts := "", 0
				for tag != oldTag && starts < 3 {
					starts++
					if tag = b.startWhatIsThere(t, startArgs{}); tag == newTag && !b.dies {
						break
					}
				}
				ends[tag]++
				if len(halfDownloads(filepath.Dir(b.exe))) > 0 {
					t.Error("a download stays")
				}
				if b.dies && tag != oldTag {
					t.Error("a Commander that dies stays")
				}
				if tag == oldTag {
					if want := "commander-devices-0.5.0.exe commander.exe commander.exe.old"; b.names(t) != want {
						t.Errorf("after the start of the old one: %s", b.names(t))
					}
					b.dies = false
					if isStopped := b.stopUpdate(t, 1000, ""); isStopped || read(t, b.exe) != "new" {
						t.Error("the next update didn't work")
					}
					b.startWhatIsThere(t, startArgs{updatedFrom: oldTag})
				}
				if want := "commander-devices-0.6.0.exe commander.exe commander.exe.old"; b.names(t) != want || read(t, b.exe+".old") != "someone's copy" {
					t.Errorf("at the end: %s", b.names(t))
				}
				if t.Failed() {
					t.Fatalf("stopped at %d with %s; now %s", n, then, b.names(t))
				}
				if !isStopped {
					t.Logf("%d steps, and at the end %v", n, ends)
					break
				}
			}
			if ends[oldTag] < 10 || ends[newTag] < 1 && !strings.Contains(c.mode, "dies") && c.mode != "fails" {
				t.Errorf("stops that ended in each Commander: %v", ends)
			}
		})
	}
}

func TestTheOldCommanderSaysOnceThatItIsBack(t *testing.T) {
	startsNothing(t)
	b := newStartBench(t)
	write(t, b.exe, "old")
	write(t, b.at(oldSecond), oldProgram)
	b.stopUpdate(t, 1000, "dies, nobody waits")
	b.dies = true
	for range 3 {
		b.startWhatIsThere(t, startArgs{})
	}
	if want := []string{installFailed + ": " + logReason}; !slices.Equal(b.told, want) || read(t, b.exe) != "old" {
		t.Errorf("told %q, and commander.exe holds %q", b.told, read(t, b.exe))
	}
}
