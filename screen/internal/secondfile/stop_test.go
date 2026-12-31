// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"context"
	"errors"
	"fmt"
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

	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	stopAtEnv  = "COMMANDER_SECONDFILE_STOP_AT"
	stopInEnv  = "COMMANDER_SECONDFILE_STOP_IN"
	stopDirEnv = "COMMANDER_SECONDFILE_STOP_DIR"
	stopCode   = 7
)

type afterIt struct {
	Client
	do func()
}

func (c afterIt) DownloadSecond(ctx context.Context, tag string, s update.Second, dst string) error {
	err := c.Client.DownloadSecond(ctx, tag, s, dst)
	c.do()
	return err
}

func stopped() int {
	left, _ := strconv.Atoi(os.Getenv(stopAtEnv))
	var mu sync.Mutex
	at := func() {
		mu.Lock()
		defer mu.Unlock()
		if left--; left == 0 {
			os.Exit(stopCode)
		}
	}
	b := &bench{dir: os.Getenv(stopDirEnv), github: newGithub(), log: &lines{}}
	for path, content := range map[string]string{ownPath: ownData, newPath: newData} {
		b.github.files[path] = func(w http.ResponseWriter, _ *http.Request) {
			at()
			fmt.Fprint(w, content[:3])
			w.(http.Flusher).Flush()
			for !b.holdsHalf() {
				time.Sleep(time.Millisecond)
			}
			at()
			fmt.Fprint(w, content[3:])
		}
	}
	f := b.startOwn()
	f.o.Logf = func(string, ...any) { at() }
	f.o.Client = afterIt{b.client, at}
	f.aside = func(from, to string) error {
		at()
		err := os.Rename(from, to)
		at()
		return err
	}
	f.promote = func(h *ownfiles.Held, to string) error {
		at()
		err := h.MoveToFree(to)
		at()
		return err
	}
	switch os.Getenv(stopInEnv) {
	case "fetch":
		f.Fetch(context.Background())
	case "update":
		f.WithUpdate(context.Background(), nextTag, sums(newName, newData))
	case "start":
		f.Keep()
		f.Tidy()
	}
	return 0
}

func (b *bench) downloads() []string {
	found, _ := filepath.Glob(filepath.Join(b.dir, "*.new*"))
	return found
}

func (b *bench) holdsHalf() bool {
	return slices.ContainsFunc(b.downloads(), func(path string) bool {
		fi, err := os.Stat(path)
		return err == nil && fi.Size() > 0
	})
}

func (b *bench) stopIn(t *testing.T, what string, n int) (isStopped bool) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), stopAtEnv+"="+strconv.Itoa(n), stopInEnv+"="+what, stopDirEnv+"="+b.dir)
	out, err := cmd.CombinedOutput()
	var ended *exec.ExitError
	if err != nil && (!errors.As(err, &ended) || ended.ExitCode() != stopCode) {
		t.Fatalf("%v: %s", err, out)
	}
	return err != nil
}

func (b *bench) contents(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, e := range entries {
		data, _ := os.ReadFile(b.at(e.Name()))
		all = append(all, e.Name()+"="+string(data))
	}
	return strings.Join(all, ", ")
}

func TestBrokenOffAtEveryStep(t *testing.T) {
	for name, c := range map[string]struct {
		what         string
		own, next    string
		areOurs      bool
		steps        int
		isOwnLasting bool
	}{
		"a download that was missing":         {what: "fetch", steps: 6},
		"a download over a file of someone":   {what: "fetch", own: "mine", steps: 9},
		"a download over a wrong file, noted": {what: "fetch", own: "half", areOurs: true, steps: 9},
		"an update":                           {what: "update", own: ownData, areOurs: true, steps: 7, isOwnLasting: true},
		"an update over a file of someone":    {what: "update", own: ownData, next: "mine", steps: 10, isOwnLasting: true},
		"an update over a wrong file, noted":  {what: "update", own: ownData, next: "half", areOurs: true, steps: 10, isOwnLasting: true},
		"a start":                             {what: "start", own: ownData, next: newData, areOurs: true, steps: 1, isOwnLasting: true},
	} {
		t.Run(name, func(t *testing.T) {
			for n := 1; ; n++ {
				b := newBench(t)
				var ours []string
				for file, content := range map[string]string{ownName: c.own, newName: c.next} {
					if content != "" {
						if path := b.write(t, file, content); c.areOurs {
							ours = append(ours, path)
						}
					}
				}
				note(t, ours...)
				isStopped := b.stopIn(t, c.what, n)
				if !isStopped {
					if n <= c.steps {
						t.Errorf("only %d places to stop, want %d", n-1, c.steps)
					}
					return
				}
				then := b.contents(t)
				b.checkNewStart(t, c.own, c.next, c.what, c.isOwnLasting)
				if t.Failed() {
					t.Fatalf("stopped at %d with %s; now %s\n%s", n, then, b.contents(t), b.log)
				}
			}
		})
	}
}

func (b *bench) checkNewStart(t *testing.T, own, next, what string, isOwnLasting bool) {
	t.Helper()
	f := b.startOwn()
	f.Keep()
	f.Tidy()
	if left := b.downloads(); len(left) > 0 {
		t.Errorf("%q stays", left)
	}
	if data, err := os.ReadFile(b.at(ownName)); err == nil && string(data) != ownData && string(data) != own {
		t.Errorf("the own file holds %q", data)
	}
	if isOwnLasting && f.Look() != Ready {
		t.Errorf("the own file is %s", f.Look())
	}
	if (own == "mine" || next == "mine") && !strings.Contains(b.contents(t), "=mine") {
		t.Error("the file of someone else is gone")
	}
	if what != "update" {
		if got := f.Fetch(t.Context()); got != Fetched {
			t.Errorf("the next Fetch = %q", got)
		}
		return
	}
	f.WithUpdate(t.Context(), nextTag, sums(newName, newData))
	after := b.startNext()
	after.Keep()
	after.Tidy()
	if got := after.Look(); got != Ready {
		t.Errorf("the updated Commander finds %s", got)
	}
	if isThere(b.at(ownName)) || len(b.downloads()) > 0 {
		t.Error("the old file stays after the update")
	}
}
