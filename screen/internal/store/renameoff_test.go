// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	kb7Names = "[[button]]\npage = 1\nposition = 3\naction = [\"game star citizen\", \"A\"]\n[[button]]\npage = 1\nposition = 4\naction = [\"game Elite\"]\n"
	padNames = "[[button]]\nposition = 3\naction = [\"game Star Citizen\"]\n"
	brokenIn = "[[button]]\nposition = \"three\"\naction = [\"game Star Citizen\"]\n"
)

func namingFolder(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"devices/kb7/profiles/desktop.toml":        kb7Names,
		"devices/kb7/profiles/elite.toml":          kb7Names,
		"devices/displaypad/profiles/desktop.toml": padNames,
		"devices/displaypad/profiles/elite.toml":   padNames,
	}
	for k, v := range extra {
		files[k] = v
	}
	return wholeFolder(t, files)
}

func renamedWith(t *testing.T, dir string, off GameEdit) (Result, error) {
	t.Helper()
	off.Name, off.ShortName, off.Program, off.KB7 = "Squadron", "SC", "sc.exe", kb7(1)
	_, res, err := SaveGame(dir, starCitizen, fileVersion(t, dir, starCitizen), off)
	return res, err
}

func namesOld(files map[string]string) []string {
	var out []string
	for rel, data := range withoutBackups(files) {
		if strings.Contains(strings.ToLower(data), "game star citizen") {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out
}

func TestARenameReachesTheButtonsOfADeviceThatIsOff(t *testing.T) {
	for name, off := range map[string]GameEdit{
		"the KB7": {NoLayout: true}, "the DisplayPad": {NoPad: true}, "both": {NoLayout: true, NoPad: true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := namingFolder(t, nil)
			res, err := renamedWith(t, dir, off)
			if err != nil || res.Change != Reload || len(res.LeftAlone) > 0 {
				t.Fatalf("%+v, %v", res, err)
			}
			got := snapshot(t, dir)
			if left := namesOld(got); len(left) > 0 {
				t.Errorf("these files still have the old name: %v", left)
			}
			if data := got["devices/kb7/profiles/desktop.toml"]; !strings.Contains(data, `"game Squadron", "A"`) || !strings.Contains(data, `"game Elite"`) {
				t.Errorf("the KB7's file:\n%s", data)
			}
			loads(t, dir)
		})
	}
}

func TestARenameLeavesABrokenFileOfADeviceThatIsOffAlone(t *testing.T) {
	const broken = "devices/displaypad/profiles/elite.toml"
	dir := namingFolder(t, map[string]string{broken: brokenIn})
	res, err := renamedWith(t, dir, GameEdit{NoPad: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.LeftAlone) != 1 || !strings.HasPrefix(res.LeftAlone[0].Error(), broken+": ") || strings.Contains(res.LeftAlone[0].Error(), "\n") {
		t.Errorf("left alone = %v", res.LeftAlone)
	}
	got := snapshot(t, dir)
	if got[broken] != brokenIn {
		t.Errorf("the broken file changed:\n%s", got[broken])
	}
	if left := namesOld(got); !reflect.DeepEqual(left, []string{broken}) {
		t.Errorf("these files still have the old name: %v", left)
	}
}

func TestARenameIsRefusedForABrokenFileOfADeviceThatIsOn(t *testing.T) {
	dir := namingFolder(t, map[string]string{"devices/displaypad/profiles/elite.toml": brokenIn})
	before := snapshot(t, dir)
	res, err := renamedWith(t, dir, GameEdit{NoLayout: true})
	if err == nil || !strings.HasPrefix(err.Error(), "devices/displaypad/profiles/elite.toml has an error, fix it first: ") || res.Written {
		t.Errorf("%+v, %v", res, err)
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("the folder has %v, had %v", got, before)
	}
}

func TestARenameThatStopsRenamesNothingOfADeviceThatIsOff(t *testing.T) {
	stops := 0
	for stop := 1; ; stop++ {
		dir := namingFolder(t, nil)
		before := snapshot(t, dir)
		failed := failWrites(t, stop)
		res, err := renamedWith(t, dir, GameEdit{NoLayout: true, NoPad: true})
		if !failed() {
			if err != nil {
				t.Fatal(err)
			}
			break
		}
		stops++
		if !errors.Is(err, errStopped) || res.Written {
			t.Errorf("stop %d: %+v, %v", stop, res, err)
		}
		if got := withoutBackups(snapshot(t, dir)); !reflect.DeepEqual(got, before) {
			t.Errorf("stop %d: the folder has %v, had %v", stop, got, before)
		}
	}
	if stops != 10 {
		t.Errorf("stopped at %d places, want 10: two for each of five files", stops)
	}
}

func TestARenameWritesOverNoNewerFileOfADeviceThatIsOff(t *testing.T) {
	const pad = "devices/displaypad/profiles/elite.toml"
	dir := namingFolder(t, nil)
	var after map[string]string
	meanwhile(t, 1, func() {
		mustPut(t, dir, pad, padNames+"# Another program was here.\n")
		after = snapshot(t, dir)
	})
	if res, err := renamedWith(t, dir, GameEdit{NoLayout: true, NoPad: true}); !errors.Is(err, ErrChanged) || res.Written {
		t.Errorf("%+v, %v", res, err)
	}
	got := withoutBackups(snapshot(t, dir))
	if want := withoutBackups(after); !reflect.DeepEqual(namesOld(got), namesOld(want)) || got[pad] != want[pad] {
		t.Errorf("the folder has %v, want %v", got, want)
	}
}

func TestARenameLeavesOldLayoutsAloneWhileTheKB7IsOff(t *testing.T) {
	const old = "profile = 0\nname = \"Home\"\n[[button]]\npage = 1\nposition = 3\naction = [\"game Star Citizen\"]\n"
	dir := folder(t, map[string]string{
		"kb7-1.toml":            old,
		"profiles/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
		"devices/displaypad/profiles/desktop.toml": padNames,
		starCitizen: "name = \"Star Citizen\"\nprogram = \"sc.exe\"\n",
	})
	_, _, err := SaveGame(dir, starCitizen, fileVersion(t, dir, starCitizen), GameEdit{Name: "Squadron", Program: "sc.exe", NoLayout: true, NoPad: true})
	if err != nil {
		t.Fatal(err)
	}
	got := snapshot(t, dir)
	if got["kb7-1.toml"] != old {
		t.Errorf("the old layout changed:\n%s", got["kb7-1.toml"])
	}
	if left := namesOld(got); !reflect.DeepEqual(left, []string{"kb7-1.toml"}) {
		t.Errorf("these files still have the old name: %v", left)
	}
}
