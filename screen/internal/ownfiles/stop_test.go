// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	exeName = "commander.exe"
	ownOld  = "a copy that someone made"
	photo   = "a photo"
)

type stopped struct{}

type world struct {
	t       *testing.T
	disk    *Disk
	dir     string
	noLinks bool
	isOlder bool
	good    map[string]bool
	left    Left
	stopAt  []int
	count   int
	stops   int
	missing []string
	trace   []string
}

func sum(text string) string {
	f, err := os.CreateTemp("", "sum-*")
	if err != nil {
		panic(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	f.WriteString(text)
	f.Seek(0, 0)
	got, err := sumOf(f)
	if err != nil {
		panic(err)
	}
	return got
}

var oldSum, newSum = sum("old"), sum("new")

func (w *world) at(name string) string { return filepath.Join(w.dir, name) }

func (w *world) put(name, text string) {
	w.t.Helper()
	if err := os.WriteFile(w.at(name), []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) text(name string) string {
	b, _ := os.ReadFile(w.at(name))
	return string(b)
}

func (w *world) names() string {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		w.t.Fatal(err)
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return strings.Join(all, " ")
}

func newWorld(t *testing.T, root string, stopAt ...int) *world {
	t.Helper()
	dir, err := os.MkdirTemp(root, "w")
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, dir: dir, stopAt: stopAt}
	w.put(exeName, "old")
	w.put(exeName+".old-3", ownOld)
	w.put(exeName+".new.jpg", photo)
	return w
}

func (w *world) begins() {
	w.disk = NewDisk(w.at(exeName), func(format string, args ...any) { w.after(fmt.Sprintf(format, args...)) })
	w.disk.pause, w.disk.patience = time.Millisecond, 20*time.Millisecond
	w.disk.between = func() { w.after("a note is ready") }
	if w.noLinks {
		w.disk.link = func(string, string) error { return noLinksHere }
	}
}

func (w *world) after(what string) {
	w.trace = append(w.trace, what)
	if _, err := os.Lstat(w.at(exeName)); err != nil {
		w.missing = append(w.missing, what)
	}
	w.count++
	if w.stops < len(w.stopAt) && w.count == w.stopAt[w.stops] {
		w.stops, w.count = w.stops+1, 0
		w.trace = append(w.trace, "STOP")
		panic(stopped{})
	}
}

func (w *world) isStopped(f func()) (isStopped bool) {
	defer func() {
		if w.disk != nil {
			w.disk.LetGo()
		}
		switch v := recover(); v.(type) {
		case nil:
		case stopped:
			isStopped = true
		default:
			panic(v)
		}
	}()
	f()
	return false
}

func (w *world) run(m Moment) Then {
	w.t.Helper()
	seen, then, err := w.disk.Run(m, w.left)
	if err != nil {
		w.t.Fatalf("%s: %v after %q", m, err, w.trace)
	}
	if m == Start && w.disk.IsClean() && then == GoOn {
		if seen.Journal == nil && w.left.New != "" {
			os.Remove(w.at(w.left.New))
		}
		w.left = Left{}
	}
	return then
}

func (w *world) start() (ended bool) {
	w.t.Helper()
	who := w.text(exeName)
	w.trace = append(w.trace, "start of "+who)
	if who == "old" && w.isOlder {
		for _, name := range []string{w.left.New, w.left.Old} {
			if name != "" {
				os.Remove(w.at(name))
			}
		}
		w.left = Left{}
		return true
	}
	w.begins()
	then := w.run(Start)
	w.left.IsFirst = false
	w.trace = append(w.trace, string(then))
	w.disk.LetGo()
	switch {
	case then == StartOld:
		return w.start()
	case who != "old" && !w.good[who]:
		return false
	case then == OnTrial:
		w.run(Ready)
		w.run(Clean)
	}
	return true
}

func (w *world) update(to string, isWaiting bool) {
	w.t.Helper()
	w.left = Left{Old: exeName + ".old-5", OldSum: sum(w.text(exeName)), New: exeName + ".new-6"}
	w.put(w.left.New, to[:1])
	w.after("half a download")
	w.put(w.left.New, to)
	w.after("a download")
	w.begins()
	in, err := Hold(w.at(w.left.New), sum(to))
	if err == nil {
		err = w.disk.Swap(Journal{Old: w.left.Old, New: w.left.New, NewSum: sum(to)}, in)
	}
	if err != nil {
		w.t.Fatal(err)
	}
	w.disk.LetGo()
	old := w.disk
	if w.start() || !isWaiting {
		return
	}
	w.disk = old
	if w.run(Died) == StartOld {
		w.disk.LetGo()
		w.start()
	}
}

func (w *world) olderUpdate(to string) {
	w.t.Helper()
	w.left = Left{Old: exeName + ".old", New: exeName + ".new"}
	w.put(w.left.New, to[:1])
	w.after("half a download")
	w.put(w.left.New, to)
	w.after("a download")
	for _, names := range [][2]string{{exeName, w.left.Old}, {w.left.New, exeName}} {
		if err := os.Rename(w.at(names[0]), w.at(names[1])); err != nil {
			w.t.Fatal(err)
		}
		w.after(names[0] + " became " + names[1])
	}
	w.left.IsFirst = true
	w.start()
}

func (w *world) settle(isStopped bool) (starts int) {
	w.t.Helper()
	for starts = 1; starts <= 6 && w.text(exeName) != ""; starts++ {
		isOver := false
		w.trace = append(w.trace, "the shortcut")
		isStopped = w.isStopped(func() { isOver = w.start() })
		if isOver && !isStopped {
			return starts
		}
	}
	return starts
}

func (w *world) check(isGood bool, extra ...string) {
	w.t.Helper()
	got := w.text(exeName)
	if got != "old" && (got != "new" || !isGood) {
		w.t.Errorf("at the end commander.exe holds %q", got)
	}
	if w.text(exeName+".old-3") != ownOld || w.text(exeName+".new.jpg") != photo {
		w.t.Error("a file of someone else is gone")
	}
	left := slices.DeleteFunc(strings.Fields(w.names()), func(name string) bool {
		return slices.Contains(append(extra, exeName, exeName+".old-3", exeName+".new.jpg"), name)
	})
	if len(left) > 0 {
		w.t.Errorf("%q stay", left)
	}
}

func eachStop(t *testing.T, begin func(at ...int) *world, try func(w *world)) {
	t.Helper()
	cases, most := 0, 0
	for a := 1; ; a++ {
		stops := 0
		for b := 0; ; b++ {
			at := []int{a}
			if b > 0 {
				at = append(at, b)
			}
			w := begin(at...)
			w.left = Left{}
			try(w)
			cases, most, stops = cases+1, max(most, len(w.trace)), w.stops
			if t.Failed() {
				t.Fatalf("stopped at %v of the steps: %s\n%s", at, w.names(), strings.Join(w.trace, "\n"))
			}
			if w.stops < len(at) {
				break
			}
		}
		if stops == 0 {
			t.Logf("%d cases, at most %d lines", cases, most)
			return
		}
	}
}

func TestEveryStop(t *testing.T) {
	for _, c := range []struct {
		name                     string
		noLinks, good, isWaiting bool
	}{
		{"a good version", false, true, true},
		{"a good version, and nobody waits", false, true, false},
		{"a version that dies", false, false, true},
		{"a version that dies, and nobody waits", false, false, false},
		{"no links, a good version", true, true, true},
		{"no links, a version that dies", true, false, true},
		{"no links, a version that dies, and nobody waits", true, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			eachStop(t, func(at ...int) *world { return newWorld(t, root, at...) }, func(w *world) {
				w.noLinks, w.good = c.noLinks, map[string]bool{"new": c.good}
				isStopped := w.isStopped(func() { w.update("new", c.isWaiting) })
				starts := w.settle(isStopped)
				if len(w.missing) > 0 && !c.noLinks {
					t.Errorf("commander.exe was missing after %q", w.missing)
				}
				if c.noLinks && w.text(exeName) == "" {
					last := w.missing[len(w.missing)-1]
					if w.text(exeName+".old-5") != "old" && w.text(exeName+".new-6") != "new" || !strings.Contains(last, " became ") {
						t.Errorf("no program after %q", last)
					}
					return
				}
				if starts > 3 {
					t.Errorf("it took %d starts", starts)
				}
				w.check(c.good)
			})
		})
	}
}

func TestEveryStopOfAnUpdateByAnOlderVersion(t *testing.T) {
	for _, c := range []struct {
		name string
		good bool
		next []string
	}{
		{"a good version", true, []string{"bad", "good"}},
		{"a good version, and the same one again", true, []string{"new"}},
		{"a version that dies", false, []string{"bad", "good"}},
		{"a version that dies, and the same one again", false, []string{"new", "good"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			eachStop(t, func(at ...int) *world { return newWorld(t, root, at...) }, func(w *world) {
				w.isOlder, w.good = true, map[string]bool{"new": c.good, "good": true}
				w.isStopped(func() { w.olderUpdate("new") })
				if w.text(exeName) == "" {
					if last := w.trace[len(w.trace)-2]; last != exeName+" became "+exeName+".old" {
						t.Errorf("no program after %q", last)
					}
					return
				}
				w.settle(false)
				w.check(c.good, exeName+".update", exeName+".update.tmp")
				if w.text(exeName) != "old" {
					w.check(c.good)
					return
				}
				w.stopAt = nil
				for _, next := range c.next {
					w.trace = nil
					w.olderUpdate(next)
					first := slices.IndexFunc(w.trace, func(what string) bool {
						return slices.Contains([]Then{GoOn, OnTrial, StartOld}, Then(what))
					})
					if first < 0 || w.trace[first] != string(OnTrial) {
						t.Errorf("the next update, to a %s one, isn't tried: %q", next, w.trace)
					}
					w.settle(false)
					want := next
					if !w.good[next] {
						want = "old"
					}
					if got := w.text(exeName); got != want {
						t.Errorf("after the next update, to a %s one, commander.exe holds %q", next, got)
					}
				}
				if names := w.names(); names != "commander.exe commander.exe.new.jpg commander.exe.old-3" {
					t.Errorf("after more updates: %s", names)
				}
			})
		})
	}
}
