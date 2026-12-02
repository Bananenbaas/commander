// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// TestSaveButtonsSwapsWithinAPage: two buttons that changed places are a
// plain save of the profile, and the KB7 gets them again.
func TestSaveButtonsSwapsWithinAPage(t *testing.T) {
	dir := handFolder(t)
	buttons, base := buttonsOf(t, dir, "kb7-sc.toml")
	buttons[0].Position, buttons[1].Position = 1, 0
	res, err := SaveButtons(dir, 1, base, buttons)
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply {
		t.Errorf("Change = %v, want apply", res.Change)
	}
	after, _ := buttonsOf(t, dir, "kb7-sc.toml")
	at := map[int]string{}
	for _, b := range after {
		if b.Page == 1 {
			at[b.Position] = b.Title
		}
	}
	if at[0] != "Boost" || at[1] != "Gear" {
		t.Errorf("page 1 after the swap: %v", at)
	}
}

// without returns buttons without the one at page and position.
func without(buttons []layout.FileButton, page, position int) []layout.FileButton {
	var out []layout.FileButton
	for _, b := range buttons {
		if b.Page != page || b.Position != position {
			out = append(out, b)
		}
	}
	return out
}

// TestSaveSidesMovesBetweenProfiles: a button moved from one KB7 profile to
// another leaves the one and is in the other after one save.
func TestSaveSidesMovesBetweenProfiles(t *testing.T) {
	dir := handFolder(t)
	sc, scBase := buttonsOf(t, dir, "kb7-sc.toml")
	desk, deskBase := buttonsOf(t, dir, "kb7-desk.toml")
	boost := sc[1]
	boost.Page, boost.Position = 1, 1
	res, err := SaveSides(dir, []Side{
		{Slot: 1, Base: scBase, Buttons: without(sc, 1, 1)},
		{Slot: 0, Base: deskBase, Buttons: append(desk, boost)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply || res.Pad || !res.Written {
		t.Errorf("result %+v", res)
	}
	scAfter, scVersion := buttonsOf(t, dir, "kb7-sc.toml")
	deskAfter, deskVersion := buttonsOf(t, dir, "kb7-desk.toml")
	if !reflect.DeepEqual(res.Versions, []string{scVersion, deskVersion}) {
		t.Errorf("Versions = %v, want %v", res.Versions, []string{scVersion, deskVersion})
	}
	for _, b := range scAfter {
		if b.Title == "Boost" {
			t.Errorf("Boost is still in its old profile: %+v", b)
		}
	}
	if len(deskAfter) != 2 || deskAfter[1].Title != "Boost" || deskAfter[1].Mode != "hold" {
		t.Errorf("the profile it went to: %+v", deskAfter)
	}
	mustLoad(t, dir)
}

// TestSaveSidesCopiesToTheDisplayPad: a KB7 button saved as a DisplayPad
// button of a game profile that had no file of its own gives it one, and
// the KB7's layout is not touched.
func TestSaveSidesCopiesToTheDisplayPad(t *testing.T) {
	dir := handFolder(t)
	empty, _ := PadFile(dir, "sc.toml")
	res, err := SaveSides(dir, []Side{
		{Pad: "sc.toml", Base: PadButtonsVersion(empty), PadButtons: []layout.PadButton{{Position: 0, Title: "Boost", Mode: "hold", Action: []string{"LShift"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Pad || res.Change != NoChange {
		t.Errorf("result %+v", res)
	}
	saved, err := PadFile(dir, "sc.toml")
	if err != nil || len(saved.Buttons) != 1 || res.Versions[0] != PadButtonsVersion(saved) {
		t.Fatalf("saved %+v, %v; versions %v", saved, err, res.Versions)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "kb7-sc.toml")); string(data) != handSC {
		t.Error("the KB7's layout was written")
	}
}

// TestSaveSidesRefusesBeforeWriting: a side that changed on disk or has a
// wrong button stops the save before any file is written, and the error
// names the side.
func TestSaveSidesRefusesBeforeWriting(t *testing.T) {
	dir := handFolder(t)
	sc, scBase := buttonsOf(t, dir, "kb7-sc.toml")
	desk, deskBase := buttonsOf(t, dir, "kb7-desk.toml")
	before := snapshot(t, dir)

	_, err := SaveSides(dir, []Side{
		{Slot: 1, Base: scBase, Buttons: without(sc, 1, 1)},
		{Slot: 0, Base: "0000000000000000", Buttons: desk},
	})
	if !errors.Is(err, ErrChanged) {
		t.Fatalf("a side changed on disk: %v, want ErrChanged", err)
	}
	bad := append([]layout.FileButton{}, desk...)
	bad[0].Color = "red"
	_, err = SaveSides(dir, []Side{
		{Slot: 1, Base: scBase, Buttons: without(sc, 1, 1)},
		{Slot: 0, Base: deskBase, Buttons: bad},
	})
	var se *SideError
	var be *ButtonError
	if !errors.As(err, &se) || se.Side != 1 || !errors.As(err, &be) || be.Err.Field != "color" {
		t.Fatalf("a wrong colour on the second side: %v", err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatalf("the folder changed:\nbefore %v\nafter  %v", keys(before), keys(after))
	}
}

// TestSaveSidesPutsTheFirstFileBack: when the second file cannot be
// written, the first gets its old bytes back (or goes again when it was not
// there), so the button is neither lost nor doubled.
func TestSaveSidesPutsTheFirstFileBack(t *testing.T) {
	broken := errors.New("disk full")
	failSecond := func(t *testing.T) {
		orig := newSaveWriter
		t.Cleanup(func() { newSaveWriter = orig })
		newSaveWriter = func(dir string) *writer {
			w := newWriter(dir)
			calls := 0
			next := w.writeFile
			w.writeFile = func(path string, data []byte) error {
				calls++
				if calls == 2 {
					return broken
				}
				return next(path, data)
			}
			return w
		}
	}

	t.Run("two KB7 profiles", func(t *testing.T) {
		dir := handFolder(t)
		sc, scBase := buttonsOf(t, dir, "kb7-sc.toml")
		desk, deskBase := buttonsOf(t, dir, "kb7-desk.toml")
		boost := sc[1]
		boost.Page, boost.Position = 1, 1
		failSecond(t)
		res, err := SaveSides(dir, []Side{
			{Slot: 1, Base: scBase, Buttons: without(sc, 1, 1)},
			{Slot: 0, Base: deskBase, Buttons: append(desk, boost)},
		})
		if !errors.Is(err, broken) {
			t.Fatalf("err = %v, want the write error", err)
		}
		if res.Written {
			t.Error("Written = true, but the first file was put back")
		}
		for rel, want := range map[string]string{"kb7-sc.toml": handSC, "kb7-desk.toml": handDesk} {
			if data, _ := os.ReadFile(filepath.Join(dir, rel)); string(data) != want {
				t.Errorf("%s after the failed save:\n%s", rel, data)
			}
		}
		for rel := range snapshot(t, dir) {
			if strings.Contains(rel, ".tmp-") {
				t.Errorf("temporary file %s left behind", rel)
			}
		}
	})

	t.Run("a KB7 profile and the DisplayPad", func(t *testing.T) {
		dir := handFolder(t)
		desk, deskBase := buttonsOf(t, dir, "kb7-desk.toml")
		empty, _ := PadFile(dir, "desktop.toml")
		failSecond(t)
		// The KB7's layout is written first, the DisplayPad's file second.
		_, err := SaveSides(dir, []Side{
			{Pad: "desktop.toml", Base: PadButtonsVersion(empty), PadButtons: []layout.PadButton{{Position: 0, Title: "Mail", Action: []string{"A"}}}},
			{Slot: 0, Base: deskBase, Buttons: without(desk, 1, 0)},
		})
		if !errors.Is(err, broken) {
			t.Fatalf("err = %v, want the write error", err)
		}
		if data, _ := os.ReadFile(filepath.Join(dir, "kb7-desk.toml")); string(data) != handDesk {
			t.Errorf("kb7-desk.toml after the failed save:\n%s", data)
		}
		if _, err := os.Stat(filepath.Join(dir, "displaypad", "desktop.toml")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("displaypad/desktop.toml: %v, want it not there", err)
		}
	})

	t.Run("a DisplayPad file that was not there", func(t *testing.T) {
		dir := handFolder(t)
		empty, _ := PadFile(dir, "desktop.toml")
		failSecond(t)
		_, err := SaveSides(dir, []Side{
			{Pad: "desktop.toml", Base: PadButtonsVersion(empty)},
			{Pad: "sc.toml", Base: PadButtonsVersion(empty), PadButtons: []layout.PadButton{{Position: 0, Title: "Mail", Action: []string{"A"}}}},
		})
		if !errors.Is(err, broken) {
			t.Fatalf("err = %v, want the write error", err)
		}
		for _, name := range []string{"desktop.toml", "sc.toml"} {
			if _, err := os.Stat(filepath.Join(dir, "displaypad", name)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("displaypad/%s: %v, want it not there", name, err)
			}
		}
	})
}
