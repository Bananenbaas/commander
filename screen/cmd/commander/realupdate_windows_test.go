// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
)

const (
	realEnv = "COMMANDER_REAL_UPDATE"
	realLog = "said.txt"
)

func pretendCommander(mode string) int {
	exe, err := os.Executable()
	if err != nil {
		return 9
	}
	said, err := os.OpenFile(beside(exe, realLog), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return 9
	}
	who := "old"
	if program, err := os.ReadFile(exe); err != nil {
		return 9
	} else if strings.HasSuffix(string(program), "new") {
		who = "new"
	}
	logf := func(format string, args ...any) { fmt.Fprintf(said, who+": "+format+"\n", args...) }
	version = oldTag
	if who == "new" {
		version = newTag
	}
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "update" {
		return pretendUpdate(exe, mode, logf)
	}
	c := &commanderRun{out: realOutside(), exe: exe, args: args, logf: logf}
	if _, ended := c.lookAtUpdate(); ended {
		return 0
	}
	if who == "new" && strings.Contains(mode, "dies") {
		logf("dies")
		return 1
	}
	c.own.trial = 50 * time.Millisecond
	isClean := c.own.settle(context.Background(), func() {})
	logf("runs, clean: %v, back: %v", isClean, c.own.isBack)
	return 0
}

func pretendUpdate(exe, mode string, logf func(string, ...any)) int {
	u := &updater{
		current: oldTag, exe: exe, dir: "folder", files: savedUpdateFiles, logf: logf, start: startProgram,
		hasLetGo: !strings.Contains(mode, "nobody waits"), upWait: time.Minute, upLook: 10 * time.Millisecond,
	}
	newFile := exe + ".new-6"
	sum, err := ownfiles.SumOf(newFile)
	if err != nil {
		logf("%v", err)
		return 9
	}
	u.disk = ownfiles.NewDisk(exe, logf)
	oldSum, err := ownfiles.SumOf(exe)
	if err == nil {
		err = u.files.save(appdata.UpdateFiles{New: newFile, Old: exe + ".old-5", OldSum: oldSum})
	}
	if err != nil {
		logf("%v", err)
		return 9
	}
	held, err := u.disk.Hold(newFile, sum)
	if err == nil {
		err = u.disk.Swap(ownfiles.Journal{From: oldTag, To: newTag, Old: filepath.Base(exe) + ".old-5", New: filepath.Base(newFile), NewSum: sum}, held)
	}
	if err == nil {
		err = u.startNew()
	}
	logf("the update ended: %v", err)
	return 0
}

func TestAnUpdateOfAProgramThatRuns(t *testing.T) {
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		mode   string
		clicks int
		want   string
		ends   string
	}{
		{mode: "good", want: "new", ends: "new: runs, clean: true, back: false"},
		{mode: "good, nobody waits", want: "new", ends: "new: runs, clean: true, back: false"},
		{mode: "dies", want: "", ends: "old: runs, clean: true, back: true"},
		{mode: "dies, nobody waits", clicks: 1, want: "", ends: "old: runs, clean: true, back: true"},
	} {
		t.Run(c.mode, func(t *testing.T) {
			useSettings(t)
			exe := filepath.Join(t.TempDir(), "commander.exe")
			write(t, exe, string(self))
			write(t, exe+".new-6", string(self)+"new")
			run := func(args ...string) {
				t.Helper()
				cmd := exec.Command(exe, args...)
				cmd.Env = append(os.Environ(), realEnv+"="+c.mode)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Logf("%v: %s", err, out)
				}
			}
			said := func() string {
				b, _ := os.ReadFile(beside(exe, realLog))
				return string(b)
			}
			waitFor := func(text string) {
				t.Helper()
				for deadline := time.Now().Add(20 * time.Second); !strings.Contains(said(), text); time.Sleep(20 * time.Millisecond) {
					if time.Now().After(deadline) {
						t.Fatalf("no %q in\n%s", text, said())
					}
				}
			}
			run("update")
			if c.clicks > 0 {
				waitFor("new: dies")
				time.Sleep(100 * time.Millisecond)
				run()
			}
			waitFor(c.ends)
			if program := read(t, exe); program != string(self)+c.want {
				t.Errorf("another program is in place\n%s", said())
			}
			entries, err := os.ReadDir(filepath.Dir(exe))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 2 {
				t.Errorf("there is %v\n%s", entries, said())
			}
		})
	}
}
