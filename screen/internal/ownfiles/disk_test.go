// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
)

func newDisk(t *testing.T) *world {
	t.Helper()
	w := newWorld(t, t.TempDir())
	w.begins()
	return w
}

var wayBack = Left{Old: exeName + ".old-5", OldSum: oldSum, New: exeName + ".new-6"}

func (w *world) journal(state State) {
	w.t.Helper()
	text, err := json.Marshal(Journal{State: state, Old: exeName + ".old-5", New: exeName + ".new-6", OldSum: oldSum, NewSum: newSum})
	if err != nil {
		w.t.Fatal(err)
	}
	w.put(exeName+".update", string(text))
}

func TestOnlyTheFileThatWasCheckedIsHeld(t *testing.T) {
	w := newDisk(t)
	if h, err := Hold(w.at(exeName), newSum); h != nil || !errors.Is(err, ErrOtherFile) {
		t.Errorf("Hold = %v, %v", h, err)
	}
	if h, err := Hold(w.dir, oldSum); h != nil || !IsOther(err) {
		t.Errorf("Hold of a folder = %v, %v", h, err)
	}
	h, err := Hold(w.at(exeName), oldSum)
	if err != nil {
		t.Fatal(err)
	}
	h.Close()
}

func TestAHeldFileTakesOnlyAFreeName(t *testing.T) {
	w := newDisk(t)
	w.put("a", "new")
	h, err := Hold(w.at("a"), newSum)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.MoveToFree(w.at(exeName)); !errors.Is(err, fs.ErrExist) || w.text(exeName) != "old" || h.Path() != w.at("a") {
		t.Errorf("onto a taken name: %v, and it holds %q", err, w.text(exeName))
	}
	if err := h.MoveToFree(w.at("b")); err != nil || w.exists("a") || !w.exists("b") {
		t.Errorf("onto a free name: %v", err)
	}
	if err := h.Delete(); err != nil {
		t.Fatal(err)
	}
	h.Close()
	if w.exists("b") {
		t.Error("the file stays")
	}
}

func (w *world) exists(name string) bool {
	_, err := os.Lstat(w.at(name))
	return err == nil
}

func TestASwapThatFailsLeavesTheOldProgram(t *testing.T) {
	for _, noLinks := range []bool{false, true} {
		w := newWorld(t, t.TempDir())
		w.noLinks = noLinks
		w.begins()
		w.put(exeName+".new-6", "new")
		in, err := Hold(w.at(exeName+".new-6"), newSum)
		if err != nil {
			t.Fatal(err)
		}
		broken := errors.New("the drive is gone")
		w.disk.replace = func(*Held, string) error { return broken }
		if err := w.disk.Swap(Journal{Old: exeName + ".old-5", New: exeName + ".new-6", NewSum: newSum}, in); !errors.Is(err, broken) {
			t.Errorf("Swap = %v", err)
		}
		w.check(false)
		if w.text(exeName) != "old" {
			t.Errorf("no links %v: commander.exe holds %q", noLinks, w.text(exeName))
		}
	}
}

func TestAWrongFileIsNeverPutBack(t *testing.T) {
	w := newDisk(t)
	w.put(exeName, "new")
	w.put(exeName+".old-5", "evil")
	w.journal(Tried)
	if _, then, err := w.disk.Run(Start, Left{}); then != GoOn || err != nil {
		t.Errorf("then %s, %v", then, err)
	}
	if w.text(exeName) != "new" || w.text(exeName+".old-5") != "evil" || !w.disk.IsClean() {
		t.Errorf("commander.exe holds %q, and there is %s", w.text(exeName), w.names())
	}
}

func TestCleaningKeepsAFileWithAnotherContent(t *testing.T) {
	w := newDisk(t)
	w.put(exeName+".old-5", "someone's")
	w.put(exeName+".new-6", "someone's too")
	w.journal(Undone)
	if _, _, err := w.disk.Run(Start, Left{}); err != nil {
		t.Fatal(err)
	}
	if w.text(exeName+".old-5") != "someone's" || w.text(exeName+".new-6") != "someone's too" || !w.disk.IsClean() {
		t.Errorf("there is %s", w.names())
	}
}

func TestANoteThatIsNotOurs(t *testing.T) {
	for _, name := range []string{exeName + ".update", exeName + ".update.tmp"} {
		w := newDisk(t)
		w.put(name, "someone's list")
		w.put(exeName+".new-6", "new")
		if err := w.disk.CheckRoom(); !errors.Is(err, ErrInTheWay) || !strings.Contains(err.Error(), name) {
			t.Errorf("CheckRoom with %s = %v", name, err)
		}
		in, err := Hold(w.at(exeName+".new-6"), newSum)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.disk.Swap(Journal{Old: exeName + ".old-5", New: exeName + ".new-6", NewSum: newSum}, in); !errors.Is(err, ErrInTheWay) {
			t.Errorf("Swap with %s = %v", name, err)
		}
		if w.text(name) != "someone's list" || w.text(exeName) != "old" {
			t.Errorf("%s holds %q, and commander.exe %q", name, w.text(name), w.text(exeName))
		}
	}
}

func TestRestsOfANote(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "zeros": strings.Repeat("\x00", 200), "half": `{"state":"ma`} {
		for _, file := range []string{exeName + ".update", exeName + ".update.tmp"} {
			w := newDisk(t)
			w.put(file, content)
			if err := w.disk.CheckRoom(); err != nil {
				t.Errorf("%s in %s: %v", name, file, err)
			}
			if err := w.disk.write(Journal{State: Made, Old: exeName + ".old-5", New: exeName + ".new-6", OldSum: oldSum, NewSum: newSum}); err != nil {
				t.Errorf("%s in %s: %v", name, file, err)
			}
			if j, err := w.disk.read(); err != nil || j == nil || j.State != Made || w.exists(exeName+".update.tmp") {
				t.Errorf("%s in %s: read %v, %v", name, file, j, err)
			}
		}
	}
}

func TestANoteThatThisVersionDoesNotKnow(t *testing.T) {
	good := Journal{State: Tried, Old: exeName + ".old-5", New: exeName + ".new-6", OldSum: oldSum, NewSum: newSum}
	for name, change := range map[string]func(j *Journal){
		"a state":       func(j *Journal) { j.State = "later" },
		"a path":        func(j *Journal) { j.Old = `..\` + j.Old },
		"another name":  func(j *Journal) { j.New = "photo.jpg" },
		"another place": func(j *Journal) { j.Old = "other.exe.old-5" },
		"no sum":        func(j *Journal) { j.OldSum = "" },
	} {
		w := newDisk(t)
		j := good
		change(&j)
		text, err := json.Marshal(j)
		if err != nil {
			t.Fatal(err)
		}
		w.put(exeName+".update", string(text))
		w.put(exeName+".old-5", "old")
		w.put(exeName, "new")
		if _, then, err := w.disk.Run(Start, Left{}); then != GoOn || err != nil || w.text(exeName) != "new" {
			t.Errorf("%s: then %s, %v", name, then, err)
		}
		if err := w.disk.CheckRoom(); err != nil {
			t.Errorf("%s stands in the way of the next update: %v", name, err)
		}
		if w.disk.IsPending() {
			t.Errorf("%s: an update is going on", name)
		}
		if _, _, err := w.disk.Run(Clean, Left{}); err != nil || !w.disk.IsClean() || w.text(exeName+".old-5") != "old" {
			t.Errorf("%s: cleaning: %v, %s", name, err, w.names())
		}
	}
}

func TestTheProgramOfBeforeAnOlderUpdateIsTheWayBack(t *testing.T) {
	for name, c := range map[string]struct {
		left     Left
		taken    string
		wantName string
	}{
		"noted":                     {left: Left{Old: exeName + ".old-2", New: exeName + ".new-4"}, wantName: exeName + ".new-4"},
		"noted, and the name taken": {left: Left{Old: exeName + ".old-2", New: exeName + ".new-4"}, taken: exeName + ".new-4"},
		"not noted":                 {left: Left{Old: exeName + ".old-2"}, wantName: exeName + ".new"},
	} {
		w := newDisk(t)
		w.put(exeName, "new")
		w.put(exeName+".old-2", "old")
		if c.taken != "" {
			w.put(c.taken, "mine")
		}
		if _, then, err := w.disk.Run(Start, c.left); then != OnTrial || err != nil {
			t.Fatalf("%s: then %s, %v", name, then, err)
		}
		_, then, err := w.disk.Run(Start, c.left)
		w.disk.LetGo()
		if then != StartOld || err != nil || w.text(exeName) != "old" {
			t.Errorf("%s: the second start: then %s, %v, %q", name, then, err, w.text(exeName))
		}
		if c.wantName != "" && w.text(c.wantName) != "new" || c.taken != "" && w.text(c.taken) != "mine" || !w.disk.IsClean() {
			t.Errorf("%s: %s", name, w.names())
		}
	}
}

func TestTheSameProgramUnderTheOldNameIsALeftover(t *testing.T) {
	w := newDisk(t)
	w.put(exeName+".old", "old")
	if _, then, err := w.disk.Run(Start, Left{Old: exeName + ".old"}); then != GoOn || err != nil || w.exists(exeName+".old") {
		t.Errorf("then %s, %v, %s", then, err, w.names())
	}
}

func TestIsPending(t *testing.T) {
	w := newDisk(t)
	for state, want := range map[State]bool{Made: true, Tried: true, Undone: true, Up: false} {
		w.journal(state)
		if got := w.disk.IsPending(); got != want {
			t.Errorf("%s: %v", state, got)
		}
	}
	if w.disk.IsClean() {
		t.Error("clean with a note")
	}
	if err := os.Remove(w.at(exeName + ".update")); err != nil || w.disk.IsPending() || !w.disk.IsClean() {
		t.Errorf("without a note: %v, %v", err, w.disk.IsPending())
	}
	w.put(exeName+".update", "someone's list")
	if !w.disk.IsClean() {
		t.Error("a file of someone else counts as a note")
	}
}

func TestAFullDriveKeepsNobodyWithAProgramThatDies(t *testing.T) {
	full := func(path string) (*os.File, error) { return nil, errors.New("the drive is full") }
	for _, state := range []State{Made, Tried} {
		w := newDisk(t)
		w.put(exeName, "new")
		w.put(exeName+".old-5", "old")
		w.journal(state)
		w.disk.create = full
		starts, then := 0, OnTrial
		for ; then == OnTrial && starts < 3; starts++ {
			_, then, _ = w.disk.Run(Start, wayBack)
			w.disk.LetGo()
		}
		if want := map[State]int{Made: 2, Tried: 1}[state]; starts != want || w.text(exeName) != "old" {
			t.Errorf("%s: after %d starts commander.exe holds %q", state, starts, w.text(exeName))
		}
	}
}

func TestAWayBackNeedsNoNote(t *testing.T) {
	w := newDisk(t)
	w.put(exeName, "new")
	w.put(exeName+".old-5", "old")
	w.journal(Tried)
	w.disk.create = func(string) (*os.File, error) {
		os.Remove(w.at(exeName + ".update"))
		return nil, errors.New("the drive is gone for notes")
	}
	_, then, err := w.disk.Run(Died, wayBack)
	w.disk.LetGo()
	if then != StartOld || err != nil || w.text(exeName) != "old" {
		t.Errorf("then %s, %v, and commander.exe holds %q", then, err, w.text(exeName))
	}
}

func TestOnlyTheNotedOldProgramIsPutBack(t *testing.T) {
	for name, left := range map[string]Left{
		"nothing noted": {},
		"another name":  {Old: exeName + ".old-6", OldSum: oldSum},
		"another sum":   {Old: exeName + ".old-5", OldSum: newSum},
	} {
		for _, m := range []Moment{Start, Died} {
			for _, state := range []State{Tried, Undone} {
				w := newDisk(t)
				w.put(exeName, "new")
				w.put(exeName+".old-5", "old")
				w.journal(state)
				if _, then, err := w.disk.Run(m, left); then == StartOld || err != nil || w.text(exeName) != "new" {
					t.Errorf("%s, %s, %s: then %s, %v, and commander.exe holds %q", name, m, state, then, err, w.text(exeName))
				}
			}
		}
	}
}

func TestAnUpdateWhoseNoteIsGoneTakesOnlyTheNotedProgram(t *testing.T) {
	for content, want := range map[string]Then{"old": OnTrial, "evil": GoOn} {
		w := newDisk(t)
		w.put(exeName, "new")
		w.put(exeName+".old-5", content)
		if _, then, err := w.disk.Run(Start, wayBack); then != want || err != nil || w.text(exeName+".old-5") != content {
			t.Errorf("%s: then %s, %v, %s", content, then, err, w.names())
		}
	}
}
