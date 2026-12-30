// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/update"
)

func TestLook(t *testing.T) {
	for name, c := range map[string]struct {
		put  func(t *testing.T, b *bench)
		want State
	}{
		"nothing there": {func(*testing.T, *bench) {}, Missing},
		"the file":      {func(t *testing.T, b *bench) { b.write(t, ownName, ownData) }, Ready},
		"another file":  {func(t *testing.T, b *bench) { b.write(t, ownName, ownData+" ") }, Other},
		"an empty file": {func(t *testing.T, b *bench) { b.write(t, ownName, "") }, Other},
		"a folder": {func(t *testing.T, b *bench) {
			if err := os.Mkdir(b.at(ownName), 0o755); err != nil {
				t.Fatal(err)
			}
		}, Other},
		"a file that is too large": {func(t *testing.T, b *bench) {
			b.write(t, ownName, ownData)
			if err := os.Truncate(b.at(ownName), update.MaxSecondSize+1); err != nil {
				t.Fatal(err)
			}
		}, Other},
		"the file of another version": {func(t *testing.T, b *bench) { b.write(t, newName, newData) }, Missing},
		"no folder": {func(t *testing.T, b *bench) {
			b.dir = filepath.Join(b.dir, "gone")
			b.File = b.startOwn()
		}, Missing},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			c.put(t, b)
			if got := b.Look(); got != c.want {
				t.Errorf("Look = %v, want %v", got, c.want)
			}
			if asked := b.github.requests(); len(asked) != 0 {
				t.Errorf("asked for %q", asked)
			}
		})
	}
}

func TestACommanderWithoutASecondFile(t *testing.T) {
	good := built("0.5.0", ownData)
	for name, c := range map[string]struct {
		version, text string
		says          string
	}{
		"a development build":             {"dev", "", ""},
		"a development build with a text": {"dev", good, ""},
		"a release without a text":        {ownTag, "", "no second file"},
		"a text of another form":          {ownTag, "0.5.0", "no second file"},
		"a file newer than the release":   {ownTag, built("0.6.0", ownData), "no second file"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.write(t, ownName, ownData)
			stays := b.write(t, oldName, "old")
			note(t, stays)
			f := b.start(c.version, c.text)
			f.Keep()
			f.Tidy()
			if got := f.Look(); got != None {
				t.Errorf("Look = %v", got)
			}
			if got := b.log.String(); c.says == "" && got != "" || !strings.Contains(got, c.says) {
				t.Errorf("the log says %q, want %q", got, c.says)
			}
			if _, _, ok := f.Program(); ok {
				t.Error("there is a program to start")
			}
			if got := f.Fetch(t.Context()); got != Failed {
				t.Errorf("Fetch = %q", got)
			}
			if got, asked := f.ByItself(t.Context(), true, true); asked {
				t.Errorf("fetched by itself: %q", got)
			}
			b.holds(t, map[string]string{ownName: ownData, oldName: "old"})
			noted(t, stays)
			if asked := b.github.requests(); len(asked) != 0 {
				t.Errorf("asked for %q", asked)
			}
		})
	}
}

func TestACommanderThatDoesNotKnowItsOwnPath(t *testing.T) {
	b := newBench(t)
	f := New(Options{Version: ownTag, Built: built("0.5.0", ownData), Logf: b.log.add})
	f.Keep()
	f.Tidy()
	if got := f.Look(); got != Unreadable {
		t.Errorf("Look = %v", got)
	}
	if got := f.Fetch(t.Context()); got != Failed {
		t.Errorf("Fetch = %q", got)
	}
}

func TestProgram(t *testing.T) {
	b := newBench(t)
	path, sum, ok := b.Program()
	if _, want, _ := strings.Cut(built("0.5.0", ownData), ":"); !ok || path != b.at(ownName) || sum != want {
		t.Errorf("Program = %q, %q, %v", path, sum, ok)
	}
}

func TestKeepNotesTheRightFile(t *testing.T) {
	b := newBench(t)
	b.Keep()
	noted(t)
	b.write(t, ownName, "another")
	b.Keep()
	noted(t)
	b.write(t, ownName, ownData)
	b.Keep()
	noted(t, b.at(ownName))
}

func TestKeepWritesTheSettingsOnce(t *testing.T) {
	b := newBench(t)
	b.write(t, ownName, ownData)
	settings := filepath.Join(os.Getenv("APPDATA"), "Commander", "settings.toml")
	b.Keep()
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(settings, past, past); err != nil {
		t.Fatal(err)
	}
	next := b.startOwn()
	next.Keep()
	next.Tidy()
	if fi, err := os.Stat(settings); err != nil || !fi.ModTime().Equal(past) {
		t.Errorf("a normal start wrote the settings: %v, %v", fi.ModTime(), err)
	}
	note(t)
	next.Keep()
	noted(t, b.at(ownName))
}

func TestKeepWithSettingsThatCannotBeRead(t *testing.T) {
	b := newBench(t)
	b.write(t, ownName, ownData)
	breakSettings(t)
	b.Keep()
	if got := b.log.String(); !strings.Contains(got, "not noted") {
		t.Errorf("the log says %q", got)
	}
}

func TestKeepSaysWhatItFound(t *testing.T) {
	b := newBench(t)
	b.Keep()
	if got := b.log.String(); !strings.Contains(got, ownName+": missing") {
		t.Errorf("the log says %q", got)
	}
}
