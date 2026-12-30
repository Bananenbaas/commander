// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

func TestTidyRemovesOnlyWhatIsNotedHere(t *testing.T) {
	b := newBench(t)
	other := filepath.Join(t.TempDir(), oldName)
	if err := os.WriteFile(other, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	strange := []string{
		"photo.exe", "commander.exe", "commander-devicetest.exe", "commander-devices-0.4.exe", oldName + ".old", oldName + ".newer", oldName + ".new-x",
	}
	left := map[string]string{ownName: ownData, newName: "not noted"}
	notes := []string{other}
	for _, name := range strange {
		notes, left[name] = append(notes, b.write(t, name, "x")), "x"
	}
	notes = append(notes, b.write(t, ownName, ownData))
	for _, name := range []string{oldName, oldName + ".new", oldName + ".new-2", ownName + ".new"} {
		notes = append(notes, b.write(t, name, "gone"))
	}
	notes = append(notes, b.at("commander-devices-0.3.0.exe"))
	b.write(t, newName, "not noted")
	note(t, notes...)
	b.Tidy()
	b.holds(t, left)
	noted(t, notes[:len(strange)+2]...)
	if data, err := os.ReadFile(other); err != nil || string(data) != "other" {
		t.Errorf("the file of another folder: %q, %v", data, err)
	}
	if !b.locked.TryLock() {
		t.Error("the lock stays")
	}
}

func TestTidyThroughALink(t *testing.T) {
	b := newBench(t)
	old := b.write(t, oldName, "old")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(b.dir, link); err != nil {
		t.Skip("no link here: ", err)
	}
	note(t, filepath.Join(link, oldName))
	b.Tidy()
	if isThere(old) {
		t.Error("the old file stays")
	}
	noted(t)
}

func TestTidyWaitsForAnUpdate(t *testing.T) {
	b := newBench(t)
	old := b.write(t, oldName, "old")
	note(t, old)
	b.locked.Lock()
	b.Tidy()
	b.holds(t, map[string]string{oldName: "old"})
	noted(t, old)
	b.locked.Unlock()
	b.Tidy()
	b.holds(t, map[string]string{})
}

func TestTidyKeepsTheOwnFileAlsoWhenItIsWrong(t *testing.T) {
	b := newBench(t)
	own := b.write(t, ownName, "half")
	note(t, own)
	b.Tidy()
	b.holds(t, map[string]string{ownName: "half"})
	noted(t, own)
}

func TestTidyWithSettingsThatCannotBeRead(t *testing.T) {
	b := newBench(t)
	b.write(t, oldName, "old")
	breakSettings(t)
	b.Tidy()
	b.holds(t, map[string]string{oldName: "old"})
}

func TestNotesHaveALimit(t *testing.T) {
	b := newBench(t)
	here, elsewhere := b.at(oldName), t.TempDir()
	notes := []string{here}
	for i := range maxNotes - 1 {
		notes = append(notes, filepath.Join(elsewhere, fmt.Sprintf("commander-devices-0.0.%d.exe", i)))
	}
	note(t, notes...)
	b.write(t, ownName, ownData)
	b.Keep()
	noted(t, append(append([]string{here}, notes[2:]...), b.at(ownName))...)

	notes = nil
	for i := range maxNotes {
		notes = append(notes, b.at(fmt.Sprintf("commander-devices-0.0.%d.exe", i)))
	}
	note(t, notes...)
	b.Keep()
	noted(t, append(notes[1:], b.at(ownName))...)
}

func TestANoteInAnotherSpellingOfTheFolder(t *testing.T) {
	for name, spell := range map[string]func(t *testing.T, dir string) string{
		"capitals": func(t *testing.T, dir string) string {
			spelled := strings.ToUpper(dir)
			if _, err := os.Stat(spelled); err != nil {
				t.Skip("capitals make another folder here")
			}
			return spelled
		},
		"a link": func(t *testing.T, dir string) string {
			link := filepath.Join(t.TempDir(), "link")
			err := os.Symlink(dir, link)
			if err != nil && runtime.GOOS == "windows" {
				err = exec.Command("cmd", "/c", "mklink", "/J", link, dir).Run()
			}
			if err != nil {
				t.Fatal(err)
			}
			return link
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.write(t, ownName, "half")
			there := spell(t, b.dir)
			note(t, filepath.Join(there, ownName), filepath.Join(there, ownName+".new"))
			if got := b.Fetch(t.Context()); got != Fetched {
				t.Errorf("Fetch = %q\n%s", got, b.log)
			}
			b.holds(t, map[string]string{ownName: ownData})
			if got, err := appdata.LoadDevicesFiles(); err != nil || slices.ContainsFunc(got, func(p string) bool { return filepath.Base(p) != ownName }) {
				t.Errorf("noted %q, %v: the download is gone", got, err)
			}
		})
	}
}

func TestOneFileIsNotedOnceInCapitalsToo(t *testing.T) {
	b := newBench(t)
	spelled := filepath.Join(strings.ToUpper(b.dir), ownName)
	b.write(t, ownName, ownData)
	note(t, spelled)
	b.Keep()
	noted(t, spelled)
}

func TestANoteOfAnotherFolderSaysNothingHere(t *testing.T) {
	b := newBench(t)
	b.write(t, ownName, "mine")
	other := filepath.Join(t.TempDir(), ownName)
	note(t, other)
	if got := b.Fetch(t.Context()); got != Fetched {
		t.Errorf("Fetch = %q", got)
	}
	b.holds(t, map[string]string{ownName: ownData, ownName + ".old": "mine"})
	noted(t, other, b.at(ownName))
}
