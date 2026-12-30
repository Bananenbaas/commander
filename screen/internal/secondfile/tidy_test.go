// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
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
