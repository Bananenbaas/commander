// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/guestdevices"
	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
)

type startBench struct {
	exe    string
	github *pretendGithub
	dies   bool
	isBack bool
	told   []string
}

func newStartBench(t *testing.T) *startBench {
	t.Helper()
	useSettings(t)
	useTestUninstallKey(t)
	b := &startBench{exe: filepath.Join(t.TempDir(), "commander.exe")}
	g, end := newPretendGithub(t.Logf)
	t.Cleanup(end)
	b.github = g
	write(t, b.exe, "new")
	return b
}

func noGuests() *guestdevices.Devices {
	return guestdevices.New(guestdevices.Options{Program: func() (string, string, bool) { return "", "", false }})
}

func (b *startBench) start(t *testing.T, ctx context.Context, parsed startArgs) *commanderRun {
	t.Helper()
	c := &commanderRun{out: realOutside(), exe: b.exe, parsed: parsed, logf: t.Logf, updCtx: ctx, upd: &updater{logf: t.Logf, notify: b.notify}, guests: noGuests()}
	c.second = newSecondFile(b.exe, b.github.client, c.upd, t.Logf)
	_, b.isBack = c.lookAtUpdate()
	defer c.own.release()
	if b.isBack {
		return c
	}
	c.own.trial, c.own.pause = time.Millisecond, time.Millisecond
	if b.dies && version == newTag {
		return c
	}
	c.settleFiles()
	return c
}

func (b *startBench) notify(title, text string, _ func()) { b.told = append(b.told, title+": "+text) }

func (b *startBench) at(name string) string { return beside(b.exe, name) }

func noteSecond(t *testing.T, paths ...string) {
	t.Helper()
	var notes []appdata.DevicesFile
	for _, path := range paths {
		sum, err := ownfiles.SumOf(path)
		if err != nil {
			t.Fatal(err)
		}
		notes = append(notes, appdata.DevicesFile{Path: path, Sum: sum})
	}
	if err := appdata.ChangeDevicesFiles(func([]appdata.DevicesFile) []appdata.DevicesFile { return notes }); err != nil {
		t.Fatal(err)
	}
}

func notedSeconds() (paths []string, err error) {
	notes, err := appdata.LoadDevicesFiles()
	for _, n := range notes {
		paths = append(paths, n.Path)
	}
	return paths, err
}

func TestWhenAnOldSecondFileGoes(t *testing.T) {
	for name, c := range map[string]struct {
		parsed      startArgs
		isInstalled bool
		noteOld     bool
		goes        bool
	}{
		"installed":                       {isInstalled: true, goes: true},
		"portable":                        {parsed: startArgs{portable: true}, goes: true},
		"a bare program":                  {},
		"a bare program after an update":  {parsed: startArgs{updatedFrom: oldTag}, goes: true},
		"a bare program with rests of it": {noteOld: true, goes: true},
	} {
		t.Run(name, func(t *testing.T) {
			b := newStartBench(t)
			beCommander(t, newTag, "0.6.0:"+sumOf(newProgram))
			if c.isInstalled {
				putInstallLocation(t, uninstallKey, filepath.Dir(b.exe))
			}
			if c.noteOld {
				write(t, b.exe+".old", "old")
				if err := appdata.SaveUpdateFiles(appdata.UpdateFiles{Old: b.exe + ".old"}); err != nil {
					t.Fatal(err)
				}
			}
			write(t, b.at(oldSecond), oldProgram)
			write(t, b.at(newSecond), newProgram)
			noteSecond(t, b.at(oldSecond))
			b.start(t, t.Context(), c.parsed)
			if exists(b.at(oldSecond)) == c.goes {
				t.Errorf("the old file is there: %v", !c.goes)
			}
			if !exists(b.at(newSecond)) {
				t.Error("the own file is gone")
			}
			want := []string{b.at(oldSecond), b.at(newSecond)}
			if c.goes {
				want = want[1:]
			}
			if got, err := notedSeconds(); err != nil || !slices.Equal(got, want) {
				t.Errorf("noted %q, %v, want %q", got, err, want)
			}
		})
	}
}

func TestAnOldSecondFileStaysWhileTheOldCommanderIsThere(t *testing.T) {
	b := newStartBench(t)
	beCommander(t, newTag, "0.6.0:"+sumOf(newProgram))
	putInstallLocation(t, uninstallKey, filepath.Dir(b.exe))
	old := b.exe + ".old"
	write(t, old, "old")
	write(t, b.at(oldSecond), oldProgram)
	noteSecond(t, b.at(oldSecond))
	if err := appdata.SaveUpdateFiles(appdata.UpdateFiles{Old: old}); err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(old)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	over, cancel := context.WithCancel(t.Context())
	cancel()
	b.start(t, over, startArgs{updatedFrom: oldTag})
	b.start(t, t.Context(), startArgs{})
	if !exists(old) || !exists(b.at(oldSecond)) {
		t.Errorf("the old Commander is there: %v, its second file: %v", exists(old), exists(b.at(oldSecond)))
	}
	windows.CloseHandle(h)
	b.start(t, t.Context(), startArgs{})
	if exists(old) || exists(b.at(oldSecond)) {
		t.Errorf("later the old Commander is there: %v, its second file: %v", exists(old), exists(b.at(oldSecond)))
	}
}

func TestTheOldProgramOfAnotherFolderHoldsNothingUp(t *testing.T) {
	b := newStartBench(t)
	beCommander(t, newTag, "0.6.0:"+sumOf(newProgram))
	putInstallLocation(t, uninstallKey, filepath.Dir(b.exe))
	other := filepath.Join(t.TempDir(), "commander.exe.old")
	write(t, other, "other")
	write(t, b.at(oldSecond), oldProgram)
	noteSecond(t, b.at(oldSecond))
	if err := appdata.SaveUpdateFiles(appdata.UpdateFiles{Old: other}); err != nil {
		t.Fatal(err)
	}
	b.start(t, t.Context(), startArgs{})
	if exists(b.at(oldSecond)) || !exists(other) {
		t.Errorf("the old second file is there: %v, the other program: %v", exists(b.at(oldSecond)), exists(other))
	}
}

func TestAnOlderCommanderPutBackByHand(t *testing.T) {
	b := newStartBench(t)
	beCommander(t, oldTag, "0.5.0:"+sumOf(oldProgram))
	putInstallLocation(t, uninstallKey, filepath.Dir(b.exe))
	write(t, b.at(newSecond), newProgram)
	noteSecond(t, b.at(newSecond))
	c := b.start(t, t.Context(), startArgs{})
	if got := c.second.Look(); got != secondfile.Missing || exists(b.at(newSecond)) {
		t.Errorf("its own file: %s; the newer one is there: %v", got, exists(b.at(newSecond)))
	}
}

func TestNothingIsAskedOfGitHubToday(t *testing.T) {
	for name, parsed := range map[string]startArgs{
		"a start": {}, "a start after an update": {updatedFrom: "v0.4.0-beta.2"}, "a portable start": {portable: true},
	} {
		b := newStartBench(t)
		beCommander(t, newTag, "0.6.0:"+sumOf(newProgram))
		b.start(t, t.Context(), parsed)
		if asked := b.github.requests(); len(asked) != 0 {
			t.Errorf("%s: asked for %q", name, asked)
		}
	}
}

func TestSetupNotesTheSecondFile(t *testing.T) {
	for name, c := range map[string]struct {
		content string
		notes   int
	}{
		"the right file": {newProgram, 1},
		"another file":   {"x", 0},
	} {
		t.Run(name, func(t *testing.T) {
			b := newStartBench(t)
			beCommander(t, newTag, "0.6.0:"+sumOf(newProgram))
			write(t, b.at(newSecond), c.content)
			dir := filepath.Join(t.TempDir(), "config")
			if code := setupMain(realOutside(), []string{setupFlag, dir}, b.exe, "", nil, &setupArgs{dir: dir}); code != 0 {
				t.Errorf("setup ended with %d", code)
			}
			if got, err := notedSeconds(); err != nil || len(got) != c.notes || c.notes == 1 && got[0] != b.at(newSecond) {
				t.Errorf("noted %q, %v", got, err)
			}
			if got := read(t, b.at(newSecond)); got != c.content {
				t.Errorf("the file holds %q", got)
			}
		})
	}
}

func TestAStartLooksAtTheSecondFileOnlyWithATag(t *testing.T) {
	b := newStartBench(t)
	beCommander(t, "dev", "")
	write(t, b.at(oldSecond), oldProgram)
	noteSecond(t, b.at(oldSecond))
	var said strings.Builder
	c := &commanderRun{out: realOutside(), exe: b.exe, logf: func(format string, _ ...any) { said.WriteString(format) }, updCtx: t.Context(), upd: &updater{}}
	c.second = newSecondFile(b.exe, b.github.client, c.upd, c.logf)
	c.lookAtUpdate()
	c.settleFiles()
	if !exists(b.at(oldSecond)) || said.String() != "" {
		t.Errorf("a development build did something: %q", said.String())
	}
}
