// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func stoppedAtReady(t *testing.T, extra map[string]string) string {
	t.Helper()
	for stop := 1; stop < 40; stop++ {
		dir := legacyFolder(t, extra)
		failed := failWrites(t, stop)
		_, _, err := DuplicateGame(dir, starCitizen, CopyOpts{})
		failed()
		if err != nil && fileThere(dir, stagedReady) && mustLoad(t, dir).Legacy {
			return dir
		}
	}
	t.Fatal("no rewrite stopped with its files ready")
	return ""
}

func TestARewriteTakesNothingOutsideTheFolder(t *testing.T) {
	dir := stoppedAtReady(t, nil)
	victims := map[string]string{"../victim.toml": filepath.Join(filepath.Dir(dir), "victim.toml"), "media/mine.toml": filepath.Join(dir, "media", "mine.toml")}
	list := textOf(t, dir, layout.LeftoversFile)
	for name, at := range victims {
		mustPut(t, filepath.Dir(at), filepath.Base(at), "mine")
		list += name + "\n"
	}
	mustPut(t, dir, layout.LeftoversFile, list)
	rewriteNow(t, dir, 0)
	for name, at := range victims {
		if data, err := os.ReadFile(at); err != nil || string(data) != "mine" {
			t.Errorf("%s: %q, %v", name, data, err)
		}
	}
	if cfg := mustLoad(t, dir); cfg.Legacy || fileThere(dir, "sc.toml") {
		t.Errorf("the rewrite is not finished: %v", keys(snapshot(t, dir)))
	}
}

func TestACopyMadeBeforeAStoppedRewriteGoesOn(t *testing.T) {
	dir := stoppedAtReady(t, nil)
	file, res := duplicated(t, dir, "profiles/sc.toml", true)
	kept := layout.CopiesFolder + "/" + filepath.Base(file)
	if !strings.Contains(textOf(t, dir, kept), "Gear") {
		t.Fatalf("the copy has nothing for the KB7: %v", keys(snapshot(t, dir)))
	}
	for stop := 1; ; stop++ {
		failed := failWrites(t, stop)
		_, _, err := SaveGame(dir, file, res.Version, GameEdit{Name: "Star Citizen copy", KB7: kb7(2)})
		if !failed() {
			if err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	p := profileOf(mustLoad(t, dir), 2)
	if p == nil || len(p.Buttons) != 1 || p.Buttons[0].Title != "Gear" {
		t.Errorf("put on the KB7 the copy has %+v", p)
	}
	if fileThere(dir, layout.CopiesFolder) || fileThere(dir, layout.RewriteFolder) {
		t.Errorf("the folder has %v", keys(snapshot(t, dir)))
	}
}

func TestMigrationKeepsTheChosenDefault(t *testing.T) {
	const own = "name = \"Mine\"\n[devices]\nkb7 = 0\n"
	dir := folder(t, map[string]string{
		"settings.toml": "default = \"profiles/sc.toml\"\n", "profiles/sc.toml": own,
		"desk.toml": "profile = 0\n", "flight.toml": "profile = 1\nswitch_when_running = \"sc.exe\"\n",
	})
	duplicated(t, dir, desktopID, false)
	cfg := mustLoad(t, dir)
	if cfg.Desktop.Name != "Mine" || slotOf(cfg.Desktop) != 0 {
		t.Errorf("the default profile is %+v", cfg.Desktop)
	}
	if g := gameNamed(t, cfg, "sc"); g.Program != "sc.exe" || slotOf(g) != 1 || filepath.Base(g.File) == "sc.toml" {
		t.Errorf("the game profile of the program is %+v", g)
	}
}

func TestMigrationKeepsTheButtonsOnTheDisplayPad(t *testing.T) {
	pad := "[[button]]\nposition = 2\ntitle = \"Mine\"\naction = [\"A\"]\n"
	for name, noLayout := range map[string]bool{"with the KB7": false, "with the KB7 off": true} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, map[string]string{
				"desk.toml": "profile = 0\n", "Flight.toml": "profile = 1\nswitch_when_running = \"sim.exe\"\n",
				layout.PadProfilesFolder + "/flight.toml": pad,
			})
			before, err := layout.LoadPad(dir, nil)
			if err != nil || before.ShownFile(gameNamed(t, mustLoad(t, dir), "sim.exe"), nil) != "flight.toml" {
				t.Fatalf("before: %+v, %v", before, err)
			}
			file, _ := duplicated(t, dir, layoutPrefix+"sim.exe", noLayout)
			after, err := layout.LoadPad(dir, nil)
			if err != nil {
				t.Fatal(err)
			}
			g := gameNamed(t, mustLoad(t, dir), "sim")
			for what, shown := range map[string]string{"the game profile": layout.PadFileOf(g), "its copy": filepath.Base(file)} {
				if b := after.Buttons[shown]; len(b) != 1 || b[0].Title != "Mine" {
					t.Errorf("%s shows %+v of %s", what, b, shown)
				}
			}
		})
	}
}

func TestDuplicateKeepsAFileThatCameMeanwhile(t *testing.T) {
	for _, rel := range []string{theCopy, "devices/kb7/profiles/star-citizen-copy.toml", "devices/displaypad/profiles/star-citizen-copy.toml"} {
		dir := wholeFolder(t, nil)
		meanwhile(t, 0, func() { mustPut(t, dir, rel, "# mine\n") })
		if _, res, err := DuplicateGame(dir, starCitizen, CopyOpts{}); !errors.Is(err, ErrChanged) || res.Written {
			t.Errorf("%s: %+v, %v, want ErrChanged", rel, res, err)
		}
		if got := textOf(t, dir, rel); got != "# mine\n" {
			t.Errorf("%s is now\n%s", rel, got)
		}
	}
}

func TestANewFileKeepsOneThatCameMeanwhile(t *testing.T) {
	kept := func(t *testing.T) string {
		dir := scFolder(t, nil)
		if _, err := DeleteGame(dir, starCitizen, fileVersion(t, dir, starCitizen), DeleteOpts{}); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	load := func(dir string) error {
		_, _, err := LoadKept(dir, "sc", false)
		return err
	}
	create := func(dir string) error {
		_, _, err := NewProfile(dir)
		return err
	}
	without := func(t *testing.T) string {
		return profileFolder(t, map[string]string{"profiles/three.toml": "name = \"Three\"\n[devices]\nkb7 = 2\n"})
	}
	for _, c := range []struct {
		rel string
		dir func(t *testing.T) string
		do  func(dir string) error
	}{
		{"profiles/profile-3.toml", func(t *testing.T) string { return profileFolder(t, nil) }, create},
		{"devices/kb7/profiles/profile-3.toml", func(t *testing.T) string { return profileFolder(t, nil) }, create},
		{"devices/kb7/profiles/three.toml", without, create},
		{starCitizen, kept, load},
		{"devices/kb7/profiles/sc.toml", kept, load},
		{"devices/displaypad/profiles/sc.toml", kept, load},
	} {
		dir := c.dir(t)
		before := snapshot(t, dir)
		before[c.rel] = "# mine\n"
		meanwhile(t, 0, func() { mustPut(t, dir, c.rel, "# mine\n") })
		if err := c.do(dir); !errors.Is(err, ErrChanged) {
			t.Errorf("%s: %v, want ErrChanged", c.rel, err)
		}
		if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: the folder has %v, had %v", c.rel, got, before)
		}
	}
}

func TestANewGameProfileIsNotTheDefaultByItself(t *testing.T) {
	stale := map[string]string{"settings.toml": "default = \"" + theCopy + "\"\n"}
	for name, make := range map[string]func(dir string) (string, Result, error){
		"a copy": func(dir string) (string, Result, error) { return DuplicateGame(dir, starCitizen, CopyOpts{}) },
		"a new one": func(dir string) (string, Result, error) {
			return SaveGame(dir, "", "", GameEdit{Name: "Star Citizen copy", Program: "copy.exe", KB7: kb7(2)})
		},
	} {
		dir := wholeFolder(t, stale)
		was := mustLoad(t, dir).Desktop.Name
		file, _, err := make(dir)
		if err != nil {
			t.Fatal(err)
		}
		if now := mustLoad(t, dir).Desktop.Name; now != was {
			t.Errorf("%s, %s: the default profile is %s, was %s", name, file, now, was)
		}
	}
}

func TestTheLastOrderIsNoEnd(t *testing.T) {
	last := fmt.Sprintf("name = \"Star Citizen\"\nprogram = \"sc.exe\"\norder = %d\n", layout.MaxGameOrder)
	dir := wholeFolder(t, map[string]string{starCitizen: last})
	duplicated(t, dir, starCitizen, false)
	if _, _, err := SaveGame(dir, "", "", GameEdit{Name: "New", Program: "new.exe"}); err != nil {
		t.Error(err)
	}
	loads(t, dir)
}
