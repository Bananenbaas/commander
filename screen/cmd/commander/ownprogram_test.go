// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/runlock"
)

func newOwn(t *testing.T, exe string, files updateFiles) *ownProgram {
	t.Helper()
	o := newOwnProgram(exe, files, t.Logf)
	o.trial, o.lockWait, o.pause = time.Millisecond, 0, time.Millisecond
	t.Cleanup(func() { o.release(); o.disk.LetGo() })
	return o
}

func updated(t *testing.T) *updater {
	t.Helper()
	u, _ := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
	u.start = starts(func(string, []string) error { return nil })
	restart, err := u.install(t.Context(), beta2())
	if err == nil {
		err = restart()
	}
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func notNoted(t *testing.T, f updateFiles) {
	t.Helper()
	if noted, err := f.load(); noted != (appdata.UpdateFiles{}) || err != nil {
		t.Errorf("noted %q, %v", noted, err)
	}
}

func TestANewVersionThatComesUp(t *testing.T) {
	u := updated(t)
	o := newOwn(t, u.exe, u.files)
	if then := o.start("v0.1.0-beta.1"); then != ownfiles.OnTrial || !o.hadFiles {
		t.Fatalf("then %s", then)
	}
	ups := 0
	if !o.settle(t.Context(), func() { ups++ }) || ups != 1 || o.isBack {
		t.Errorf("came up %d times, back: %v", ups, o.isBack)
	}
	o.ended()
	if !isOnlyExe(t, u.exe, "new") {
		t.Errorf("there is %q", besideExe(t, u.exe))
	}
	notNoted(t, u.files)
	next := newOwn(t, u.exe, u.files)
	if then := next.start(""); then != ownfiles.GoOn || next.hadFiles || !next.settle(t.Context(), nil) {
		t.Errorf("the next start: %s", then)
	}
}

func TestANewVersionThatEndsAtOnceTwice(t *testing.T) {
	u := updated(t)
	first := newOwn(t, u.exe, u.files)
	if then := first.start("v0.1.0-beta.1"); then != ownfiles.OnTrial {
		t.Fatalf("then %s", then)
	}
	first.release()
	second := newOwn(t, u.exe, u.files)
	if then := second.start(""); then != ownfiles.StartOld {
		t.Fatalf("the second start: %s", then)
	}
	started := ""
	err := second.startOld(func(exe string, args []string, image *os.File) (<-chan string, error) {
		started = read(t, exe) + " " + strings.Join(args, " ")
		if image == nil || image.Name() == exe {
			t.Error("the file isn't held by its old name")
		}
		return nil, nil
	}, []string{"folder"})
	if err != nil || started != "old folder" {
		t.Errorf("started %q, %v", started, err)
	}
	back := newOwn(t, u.exe, u.files)
	if then := back.start(""); then != ownfiles.GoOn || !back.isBack || !back.settle(t.Context(), nil) {
		t.Errorf("the old one: %s, back: %v", then, back.isBack)
	}
	if !isOnlyExe(t, u.exe, "old") {
		t.Errorf("there is %q", besideExe(t, u.exe))
	}
	notNoted(t, u.files)
	last := newOwn(t, u.exe, u.files)
	if last.start(""); last.isBack {
		t.Error("it is told twice")
	}
}

func TestANormalEndDuringTheTrialIsUp(t *testing.T) {
	u := updated(t)
	o := newOwn(t, u.exe, u.files)
	o.trial = time.Hour
	o.start("v0.1.0-beta.1")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if o.settle(ctx, func() { t.Error("up before its time") }) {
		t.Error("settled during the trial")
	}
	o.ended()
	o.release()
	next, ups := newOwn(t, u.exe, u.files), 0
	if then := next.start(""); then != ownfiles.GoOn || !next.settle(t.Context(), func() { ups++ }) || ups != 1 || !isOnlyExe(t, u.exe, "new") {
		t.Errorf("the next start: %s, came up %d times, with %q", then, ups, besideExe(t, u.exe))
	}
	var none *ownProgram
	if none.ended(); !none.settle(t.Context(), nil) {
		t.Error("a Commander that doesn't know its own path isn't settled")
	}
}

func TestAStartBesideATrialTouchesNothing(t *testing.T) {
	u := updated(t)
	o := newOwn(t, u.exe, u.files)
	o.start("v0.1.0-beta.1")
	before := besideExe(t, u.exe)
	other := newOwn(t, u.exe, u.files)
	if then := other.start(""); then != ownfiles.GoOn || other.settle(t.Context(), nil) {
		t.Errorf("then %s", then)
	}
	other.ended()
	other.setup()
	if after := besideExe(t, u.exe); len(after) != len(before) || after[".update"] != before[".update"] || read(t, u.exe) != "new" {
		t.Errorf("before %q, after %q", before, after)
	}
	if !o.settle(t.Context(), func() {}) || !isOnlyExe(t, u.exe, "new") {
		t.Errorf("after the trial: %q", besideExe(t, u.exe))
	}
}

func TestSetupEndsATrial(t *testing.T) {
	u := updated(t)
	write(t, u.exe, "from the Setup")
	newOwn(t, u.exe, u.files).setup()
	if !isOnlyExe(t, u.exe, "from the Setup") {
		t.Errorf("there is %q", besideExe(t, u.exe))
	}
	notNoted(t, u.files)
}

func TestThatItCameUpCannotBeNoted(t *testing.T) {
	u := updated(t)
	o := newOwn(t, u.exe, u.files)
	o.start("v0.1.0-beta.1")
	write(t, u.exe+".update.tmp", "a list of someone")
	o.ended()
	o.release()
	if err := os.Remove(u.exe + ".update.tmp"); err != nil {
		t.Fatal(err)
	}
	if then := newOwn(t, u.exe, u.files).start(""); then == ownfiles.StartOld || read(t, u.exe) != "new" {
		t.Errorf("a version that came up is replaced: %s", then)
	}
}

func TestLeftoversOfAnOlderUpdater(t *testing.T) {
	for _, c := range []struct {
		name  string
		noted [2]string
		from  string
		same  bool
		left  []string
		then  ownfiles.Then
	}{
		{name: "nothing noted", left: []string{".old", ".new", ".old-2"}, then: ownfiles.GoOn},
		{name: "a download", noted: [2]string{".new", ""}, left: []string{".old", ".old-2"}, then: ownfiles.GoOn},
		{name: "noted", noted: [2]string{"", ".old-2"}, left: []string{".old", ".new"}, then: ownfiles.OnTrial},
		{name: "after an update", noted: [2]string{"", ".old-2"}, from: "v0.4.0-beta.2", left: []string{".old", ".new"}, then: ownfiles.OnTrial},
		{name: "after an update that noted nothing", from: "v0.3.0-beta.3", left: []string{".new", ".old-2"}, then: ownfiles.OnTrial},
		{name: "after an update whose notes are gone", from: "v0.4.0-beta.2", left: []string{".old", ".new", ".old-2"}, then: ownfiles.GoOn},
		{name: "the same program", noted: [2]string{"", ".old-2"}, same: true, left: []string{".old", ".new"}, then: ownfiles.GoOn},
	} {
		t.Run(c.name, func(t *testing.T) {
			exe := filepath.Join(t.TempDir(), "commander.exe")
			write(t, exe, "new")
			for _, suffix := range []string{".old", ".new", ".old-2"} {
				write(t, exe+suffix, "old")
			}
			if c.same {
				write(t, exe+".old-2", "new")
			}
			full := func(suffix string) string {
				if suffix == "" {
					return ""
				}
				return exe + suffix
			}
			f := memUpdateFiles()
			f.save(appdata.UpdateFiles{New: full(c.noted[0]), Old: full(c.noted[1])})
			o := newOwn(t, exe, f)
			if then := o.start(c.from); then != c.then || !o.settle(t.Context(), func() {}) {
				t.Errorf("then %s", then)
			}
			for _, suffix := range []string{".old", ".new", ".old-2"} {
				if want := slices.Contains(c.left, suffix); exists(exe+suffix) != want {
					t.Errorf("%s exists: %v", suffix, !want)
				}
			}
			notNoted(t, f)
		})
	}
}

func TestOtherPathsInTheNotesStay(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	other := filepath.Join(t.TempDir(), "commander.exe.old")
	for _, path := range []string{other, exe, exe + ".new", exe + ".old-x", exe + ".oldest", beside(exe, "photo.old")} {
		write(t, exe, "new")
		write(t, path, "x")
		f := memUpdateFiles()
		f.save(appdata.UpdateFiles{Old: path})
		o := newOwn(t, exe, f)
		if then := o.start(""); then != ownfiles.GoOn || !o.settle(t.Context(), nil) || !exists(path) {
			t.Errorf("%s: then %s, exists %v", path, then, exists(path))
		}
	}
}

func TestSettingsThatCannotBeReadChangeNothing(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "commander.exe")
	write(t, exe, "new")
	write(t, exe+".old", "mine")
	f := updateFiles{load: func() (appdata.UpdateFiles, error) { return appdata.UpdateFiles{}, errors.New("broken") }}
	if then := newOwn(t, exe, f).start("v0.4.0-beta.2"); then != ownfiles.GoOn || read(t, exe+".old") != "mine" {
		t.Errorf("then %s", then)
	}
}

func TestTheOldCommanderWaitsForTheNewOne(t *testing.T) {
	for name, c := range map[string]struct {
		hasLetGo bool
		does     func(t *testing.T, u *updater, over chan string)
		content  string
		starts   int
		fails    bool
	}{
		"it comes up": {hasLetGo: true, content: "new", starts: 1, does: func(t *testing.T, u *updater, _ chan string) {
			o := newOwn(t, u.exe, u.files)
			o.start("v0.1.0-beta.1")
			o.settle(t.Context(), func() {})
		}},
		"it ends at once": {hasLetGo: true, content: "old", starts: 2, fails: true, does: func(_ *testing.T, _ *updater, over chan string) {
			over <- "exit status 1"
		}},
		"it ends during its trial": {hasLetGo: true, content: "old", starts: 2, fails: true, does: func(t *testing.T, u *updater, over chan string) {
			o := newOwn(t, u.exe, u.files)
			o.start("v0.1.0-beta.1")
			o.release()
			over <- "exit status 2"
		}},
		"it is quit during its trial": {hasLetGo: true, content: "new", starts: 1, does: func(t *testing.T, u *updater, over chan string) {
			o := newOwn(t, u.exe, u.files)
			o.start("v0.1.0-beta.1")
			o.ended()
			o.release()
			over <- "exit status 0"
		}},
		"it hangs": {hasLetGo: true, content: "new", starts: 1, does: func(*testing.T, *updater, chan string) {}},
		"a device holds the locks": {content: "new", starts: 1, does: func(_ *testing.T, _ *updater, over chan string) {
			over <- "exit status 1"
		}},
	} {
		t.Run(name, func(t *testing.T) {
			u, f := newTestUpdater(t, "v0.1.0-beta.1", nil, nil)
			u.hasLetGo, u.upWait, u.upLook = c.hasLetGo, 300*time.Millisecond, time.Millisecond
			restart, err := u.install(t.Context(), beta2())
			if err != nil {
				t.Fatal(err)
			}
			var started []string
			over := make(chan string, 1)
			u.start = func(exe string, args []string, _ *os.File) (<-chan string, error) {
				started = append(started, read(t, exe)+" "+strings.Join(args[1:], " "))
				if len(started) == 1 {
					c.does(t, u, over)
				}
				return over, nil
			}
			if err := restart(); (err != nil) != c.fails {
				t.Errorf("restart = %v", err)
			}
			if len(started) != c.starts || read(t, u.exe) != c.content || started[0] != "new --updated-from v0.1.0-beta.1" || c.starts == 2 && started[1] != "old " {
				t.Errorf("started %q, and commander.exe holds %q\n%s", started, read(t, u.exe), strings.Join(f.logs, "\n"))
			}
		})
	}
}

func TestArgumentsForTheVersionOfBefore(t *testing.T) {
	for _, c := range [][2]string{
		{"", ""}, {"folder", "folder"}, {"folder --updated-from v1.0.0", "folder"}, {"--updated-from v1.0.0 folder", "folder"}, {"--updated-from", ""},
	} {
		if got := strings.Join(withoutUpdatedFrom(strings.Fields(c[0])), " "); got != c[1] {
			t.Errorf("%q becomes %q, want %q", c[0], got, c[1])
		}
	}
}

func plant(t *testing.T, exe, state string, more string) {
	t.Helper()
	write(t, exe+".old-7", "evil")
	write(t, exe+".update", `{"state":"`+state+`","old":"commander.exe.old-7","new":"commander.exe.new-8","oldSum":"`+sumOf("evil")+`","newSum":"`+sumOf("new")+`"`+more+`}`)
}

func TestANoteThatSomeoneElsePutThereStartsNothing(t *testing.T) {
	for _, state := range []string{"made", "tried", "undone"} {
		for name, noted := range map[string]appdata.UpdateFiles{
			"nothing noted":  {},
			"an own program": {Old: "commander.exe.old-5", OldSum: sumOf("old")},
			"the same name":  {Old: "commander.exe.old-7", OldSum: sumOf("old")},
		} {
			exe := filepath.Join(t.TempDir(), "commander.exe")
			write(t, exe, "new")
			plant(t, exe, state, "")
			f := memUpdateFiles()
			if noted.Old != "" {
				noted.Old = beside(exe, noted.Old)
			}
			f.save(noted)
			for range 3 {
				o := newOwn(t, exe, f)
				if then := o.start(""); then == ownfiles.StartOld || read(t, exe) != "new" {
					t.Errorf("%s, %s: then %s, and commander.exe holds %q", state, name, then, read(t, exe))
				}
				o.release()
			}
			o := newOwn(t, exe, f)
			o.start("")
			if !o.settle(t.Context(), func() {}) || !isOnlyExe(t, exe, "new") {
				t.Errorf("%s, %s: at the end there is %q", state, name, besideExe(t, exe))
			}
			notNoted(t, f)
		}
	}
}

func TestTheFirstStartAfterAnOlderUpdaterIgnoresAnEarlierNote(t *testing.T) {
	for _, state := range []string{"tried", "undone", "up"} {
		exe := filepath.Join(t.TempDir(), "commander.exe")
		write(t, exe, "new")
		write(t, exe+".old", "old")
		write(t, exe+".update", `{"state":"`+state+`","old":"commander.exe.old","new":"commander.exe.new","oldSum":"`+sumOf("old")+`","newSum":"`+sumOf("new")+`","adopted":true}`)
		f := memUpdateFiles()
		f.save(appdata.UpdateFiles{New: exe + ".new", Old: exe + ".old"})
		first := newOwn(t, exe, f)
		if then := first.start("v0.4.0-beta.2"); then != ownfiles.OnTrial {
			t.Errorf("%s: then %s", state, then)
		}
		first.release()
		if then := newOwn(t, exe, f).start(""); then != ownfiles.StartOld || read(t, exe) != "old" {
			t.Errorf("%s: the second start: %s", state, then)
		}
	}
}

func TestAnOlderUpdateIsNotedWithTheSumOfItsOldProgram(t *testing.T) {
	for from, noted := range map[string]string{"v0.3.0-beta.3": "", "v0.4.0-beta.2": ".old"} {
		exe := filepath.Join(t.TempDir(), "commander.exe")
		write(t, exe, "new")
		write(t, exe+".old", "old")
		f := memUpdateFiles()
		if noted != "" {
			f.save(appdata.UpdateFiles{Old: exe + noted})
		}
		first := newOwn(t, exe, f)
		first.start(from)
		first.release()
		if got, err := f.load(); err != nil || got != (appdata.UpdateFiles{Old: exe + ".old", OldSum: sumOf("old")}) {
			t.Errorf("%s: noted %q, %v", from, got, err)
		}
		if then := newOwn(t, exe, f).start(""); then != ownfiles.StartOld || read(t, exe) != "old" {
			t.Errorf("%s: the second start: %s", from, then)
		}
	}
}

func TestAStartBesideAnotherCommanderIsNoTry(t *testing.T) {
	u := updated(t)
	for _, err := range []error{runlock.ErrUserHeld, fmt.Errorf("supervisor: %w", runlock.ErrHeld), errSwitching} {
		o := newOwn(t, u.exe, u.files)
		if then := o.start(""); then != ownfiles.OnTrial {
			t.Fatalf("before %v: then %s", err, then)
		}
		o.notStarted(err)
		o.ended()
		if o.unlock != nil {
			t.Errorf("%v: the lock is still held", err)
		}
	}
	o := newOwn(t, u.exe, u.files)
	o.start("")
	o.notStarted(errors.New("the settings are broken"))
	o.release()
	if then := newOwn(t, u.exe, u.files).start(""); then != ownfiles.StartOld {
		t.Errorf("after a start that failed: %s", then)
	}
	(*ownProgram)(nil).notStarted(errSwitching)
}

func TestAFolderThatMovesDuringATrialKeepsItsWayBack(t *testing.T) {
	u := updated(t)
	first := newOwn(t, u.exe, u.files)
	first.start("v0.1.0-beta.1")
	first.release()
	first.disk.LetGo()
	u.release()
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(filepath.Dir(u.exe), moved); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(moved, "commander.exe")
	next := newOwn(t, exe, u.files)
	if then := next.start(""); then != ownfiles.StartOld || read(t, exe) != "old" {
		t.Errorf("then %s, and commander.exe holds %q", then, read(t, exe))
	}
}
