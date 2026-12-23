// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	keptGameFile = "# mine\nname = \"SC\"\nprogram = \"StarCitizen.exe\"\norder = 1\n[devices]\nkb7 = 1\n"
	keptKB7File  = "[[button]]\npage = 1\nposition = 0\ntitle = \"Gear\"\naction = [\"N\"]\n"
	keptPadFile  = "[[button]]\nposition = 0\ntitle = \"Pad\"\naction = [\"M\"]\n"
)

// scFolder has Desktop on profile 0 and SC on profile 1, with SC's KB7 file
// and DisplayPad file.
func scFolder(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"profiles/sc.toml":                         keptGameFile,
		"devices/kb7/profiles/sc.toml":             keptKB7File,
		"devices/displaypad/profiles/desktop.toml": "",
		"devices/displaypad/profiles/sc.toml":      keptPadFile,
	}
	for k, v := range extra {
		files[k] = v
	}
	return gameFolder(t, files)
}

// loads checks that dir loads, the DisplayPad's files too.
func loads(t *testing.T, dir string) *layout.Config {
	t.Helper()
	cfg := mustLoad(t, dir)
	if _, err := layout.LoadPad(dir, nil); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func listKept(t *testing.T, dir string) []Kept {
	t.Helper()
	list, err := ListKept(dir)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// TestDeleteKeepsFiles: without the box the game profile leaves the folder
// and every device, its files go to backup/deleted/ unchanged, and loading it
// puts the folder back as it was.
func TestDeleteKeepsFiles(t *testing.T) {
	dir := scFolder(t, nil)
	before := snapshot(t, dir)
	res, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Written || len(res.Backups) != 0 || res.Change != Apply {
		t.Errorf("result = %+v", res)
	}
	after := snapshot(t, dir)
	for rel, want := range map[string]string{
		"backup/deleted/sc/profiles/sc.toml":                    keptGameFile,
		"backup/deleted/sc/devices/kb7/profiles/sc.toml":        keptKB7File,
		"backup/deleted/sc/devices/displaypad/profiles/sc.toml": keptPadFile,
	} {
		if after[rel] != want {
			t.Errorf("%s = %q, want %q", rel, after[rel], want)
		}
	}
	for _, rel := range []string{"profiles/sc.toml", "devices/kb7/profiles/sc.toml", "devices/displaypad/profiles/sc.toml"} {
		if _, ok := after[rel]; ok {
			t.Errorf("%s is still there", rel)
		}
	}
	cfg := loads(t, dir)
	if len(cfg.Games) != 0 {
		t.Errorf("games = %+v", cfg.Games)
	}
	if p, g := cfg.Choose([]string{"StarCitizen.exe"}); p != 0 || g != nil {
		t.Errorf("StarCitizen.exe still switches to %d", p)
	}
	if got := listKept(t, dir); !reflect.DeepEqual(got, []Kept{{ID: "sc", Name: "SC"}}) {
		t.Errorf("kept = %+v", got)
	}

	// Loading it puts every file back as it was.
	file, res, err := LoadKept(dir, "sc", false)
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/sc.toml" || !res.Written || res.Change != Apply || res.Version != Version([]byte(keptGameFile)) {
		t.Errorf("file %q, result %+v", file, res)
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("after the load: %v\nbefore the delete: %v", keys(got), keys(before))
	}
	if got := listKept(t, dir); len(got) != 0 {
		t.Errorf("kept after the load = %+v", got)
	}
	cfg = loads(t, dir)
	if p, g := cfg.Choose([]string{"StarCitizen.exe"}); p != 1 || g == nil || g.Name != "SC" {
		t.Errorf("Choose = %d, %+v", p, g)
	}
}

// TestDeleteWithFiles: with the box the files go, to backup/changed/ as a
// delete always did, the DisplayPad's too, and nothing is kept.
func TestDeleteWithFiles(t *testing.T) {
	dir := scFolder(t, nil)
	res, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{Files: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Backups) != 3 {
		t.Fatalf("Backups = %v, want the game file (hand-written), the KB7 file and the DisplayPad file", res.Backups)
	}
	after := snapshot(t, dir)
	for rel := range after {
		if strings.HasPrefix(rel, "backup/deleted/") {
			t.Errorf("%s was kept", rel)
		}
	}
	for _, b := range res.Backups {
		if !strings.HasPrefix(b, "backup/changed/") || after[b] == "" && !strings.Contains(b, "displaypad") {
			t.Errorf("backup %s", b)
		}
	}
	for _, rel := range []string{"profiles/sc.toml", "devices/kb7/profiles/sc.toml", "devices/displaypad/profiles/sc.toml"} {
		if _, ok := after[rel]; ok {
			t.Errorf("%s is still there", rel)
		}
	}
	loads(t, dir)
	if got := listKept(t, dir); len(got) != 0 {
		t.Errorf("kept = %+v", got)
	}
}

// TestDeleteKeepsWhatIsOff: a device that is switched off keeps its file
// where it is, as a file that no game profile uses; loading the game
// profile again finds it there.
func TestDeleteKeepsWhatIsOff(t *testing.T) {
	dir := scFolder(t, nil)
	before := snapshot(t, dir)
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{NoLayout: true, NoPad: true}); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	if after["devices/kb7/profiles/sc.toml"] != keptKB7File || after["devices/displaypad/profiles/sc.toml"] != keptPadFile {
		t.Error("a file of a device that is off moved")
	}
	for rel := range after {
		if strings.HasPrefix(rel, "backup/deleted/") && rel != "backup/deleted/sc/profiles/sc.toml" {
			t.Errorf("%s was kept", rel)
		}
	}
	loads(t, dir)
	if _, _, err := LoadKept(dir, "sc", true); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("after the load: %v", keys(got))
	}
}

// TestKeptOfOneName: two game profiles kept under one file name do not
// overwrite each other: the second folder is numbered. A name that another
// game profile has now is refused as a save refuses it, and nothing
// changes.
func TestKeptOfOneName(t *testing.T) {
	dir := scFolder(t, nil)
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	file, _, err := SaveGame(dir, "", "", GameEdit{Name: "SC", Program: "Other.exe", KB7: kb7(1)})
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/sc.toml" {
		t.Fatalf("new file = %q", file)
	}
	if _, err := DeleteGame(dir, file, fileVersion(t, dir, file), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	got := listKept(t, dir)
	if !reflect.DeepEqual(got, []Kept{{ID: "sc", Name: "SC"}, {ID: "sc-2", Name: "SC"}}) {
		t.Fatalf("kept = %+v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "backup", "deleted", "sc", "profiles", "sc.toml")); string(b) != keptGameFile {
		t.Errorf("the first kept game file was overwritten: %q", b)
	}
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	_, _, err = LoadKept(dir, "sc-2", false)
	if fe, ok := err.(*GameFieldError); !ok || fe.Field != "name" || fe.Msg != "Another game profile is called SC." {
		t.Errorf("err = %v", err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Error("a refused load changed the folder")
	}
}

// TestLoadKeptProgramTaken: a program that another game profile switches
// on now is refused as a save refuses it.
func TestLoadKeptProgramTaken(t *testing.T) {
	dir := scFolder(t, nil)
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveGame(dir, "", "", GameEdit{Name: "Star Citizen", Program: "StarCitizen.exe"}); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	_, _, err := LoadKept(dir, "sc", false)
	if fe, ok := err.(*GameFieldError); !ok || fe.Field != "program" || fe.Msg != "Star Citizen already switches on StarCitizen.exe." {
		t.Errorf("err = %v", err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Error("a refused load changed the folder")
	}
}

// TestLoadKeptFileTaken: a file name taken since gives the files a new
// name, as a new game profile gets; the game profile keeps its own name.
func TestLoadKeptFileTaken(t *testing.T) {
	dir := scFolder(t, nil)
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "profiles", "sc.toml"), []byte("name = \"Other\"\nprogram = \"o.exe\"\n"))
	file, _, err := LoadKept(dir, "sc", false)
	if err != nil {
		t.Fatal(err)
	}
	if file != "profiles/sc-2.toml" {
		t.Fatalf("file = %q", file)
	}
	after := snapshot(t, dir)
	if after["profiles/sc-2.toml"] != keptGameFile || after["devices/kb7/profiles/sc-2.toml"] != keptKB7File || after["devices/displaypad/profiles/sc-2.toml"] != keptPadFile {
		t.Errorf("files = %v", keys(after))
	}
	cfg := loads(t, dir)
	if p, g := cfg.Choose([]string{"StarCitizen.exe"}); p != 1 || g == nil || g.Name != "SC" {
		t.Errorf("Choose = %d, %+v", p, g)
	}
}

// TestLoadKeptSlot: a kept game profile gets the KB7 profile it had when
// that is free, else the lowest free one, else it is not on the KB7.
func TestLoadKeptSlot(t *testing.T) {
	dir := scFolder(t, nil)
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveGame(dir, "", "", GameEdit{Name: "Elite", Program: "elite.exe", KB7: kb7(1)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	if g := gameOf(t, dir, "profiles/sc.toml"); g.Devices["kb7"] != int64(2) {
		t.Errorf("kb7 = %v, want 2", g.Devices["kb7"])
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "devices", "kb7", "profiles", "sc.toml")); string(b) != keptKB7File {
		t.Errorf("KB7 file = %q", b)
	}
	loads(t, dir)

	// With every profile in use it comes back off the KB7, its KB7 file kept.
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	for i, n := range []byte{2, 3, 4} {
		name := string(rune('A' + i))
		if _, _, err := SaveGame(dir, "", "", GameEdit{Name: name, Program: name + ".exe", KB7: kb7(n)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	if g := gameOf(t, dir, "profiles/sc.toml"); g.Devices["kb7"] != nil {
		t.Errorf("kb7 = %v, want none", g.Devices["kb7"])
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "devices", "kb7", "profiles", "sc.toml")); string(b) != keptKB7File {
		t.Errorf("KB7 file = %q", b)
	}
	if p, _ := loads(t, dir).Choose([]string{"StarCitizen.exe"}); p != 0 {
		t.Errorf("Choose = %d, want the default profile's", p)
	}
}

// TestDeleteProfileKeepsFiles: Delete on the KB7's page is the same
// delete: without the box the game profile without a program is kept.
func TestDeleteProfileKeepsFiles(t *testing.T) {
	dir := profileFolder(t, map[string]string{
		"profiles/spare.toml":             "name = \"Spare\"\norder = 2\n[devices]\nkb7 = 2\n",
		"devices/kb7/profiles/spare.toml": keptKB7File,
	})
	before := snapshot(t, dir)
	_, data, err := LayoutFile(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	res, err := DeleteProfile(dir, 2, Version(data), DeleteOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Change != Apply || len(res.Backups) != 0 {
		t.Errorf("result = %+v", res)
	}
	if got := listKept(t, dir); !reflect.DeepEqual(got, []Kept{{ID: "spare", Name: "Spare"}}) {
		t.Errorf("kept = %+v", got)
	}
	if len(loads(t, dir).Games) != 1 {
		t.Error("Spare still loads")
	}
	if _, _, err := LoadKept(dir, "spare", false); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("after the load: %v", keys(got))
	}
}

// TestKeptNeverLoads: a folder with kept game profiles loads as one
// without them, and loading, the window's Load and the list write nothing.
func TestKeptNeverLoads(t *testing.T) {
	dir := scFolder(t, map[string]string{
		"backup/deleted/elite/profiles/elite.toml":             "name = \"Elite\"\nprogram = \"elite.exe\"\n[devices]\nkb7 = 1\n",
		"backup/deleted/elite/devices/kb7/profiles/elite.toml": "not toml at all",
		"backup/deleted/broken/profiles/broken.toml":           "name = ",
		"backup/deleted/empty/devices/kb7/profiles/empty.toml": "",
	})
	before := snapshot(t, dir)
	cfg := loads(t, dir)
	if len(cfg.Games) != 1 || cfg.Games[0].Name != "SC" {
		t.Errorf("games = %+v", cfg.Games)
	}
	if _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
	if got := listKept(t, dir); !reflect.DeepEqual(got, []Kept{{ID: "elite", Name: "Elite"}}) {
		t.Errorf("kept = %+v", got)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Error("loading wrote")
	}
	// A kept id is a folder's name, never a path.
	for _, id := range []string{"", "..", "../games", "backup/deleted/elite", "Elite", "empty"} {
		if _, _, err := LoadKept(dir, id, false); err == nil {
			t.Errorf("LoadKept(%q) went through", id)
		}
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Error("a refused load wrote")
	}
}

// TestDeleteDefaultKeepsNothing: the default profile cannot be deleted,
// with or without its files.
func TestDeleteDefaultKeepsNothing(t *testing.T) {
	dir := scFolder(t, nil)
	before := snapshot(t, dir)
	for _, o := range []DeleteOpts{{}, {Files: true}} {
		if _, err := DeleteGame(dir, "desktop", "", o); err == nil || err.Error() != "Desktop can't be deleted." {
			t.Errorf("DeleteGame(desktop, %+v) = %v", o, err)
		}
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Error("a refused delete changed the folder")
	}
}

func TestChangedAndDeletedStayApart(t *testing.T) {
	dir := scFolder(t, nil)
	changed, err := fixedWriter(dir).backup("profiles/sc.toml", func([]byte) bool { return false })
	if err != nil || changed != "backup/changed/profiles-sc-20261122-221530.toml" {
		t.Fatalf("backup = %q, %v", changed, err)
	}
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	for rel := range snapshot(t, dir) {
		if strings.HasPrefix(rel, "backup/") && rel != changed && !strings.HasPrefix(rel, "backup/deleted/sc/") {
			t.Errorf("%s is not in the folder of the deleted game profile", rel)
		}
	}
	if got := listKept(t, dir); !reflect.DeepEqual(got, []Kept{{ID: "sc", Name: "SC"}}) {
		t.Errorf("kept = %+v", got)
	}
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	if after[changed] != keptGameFile {
		t.Errorf("%s = %q after the load, want it as it was", changed, after[changed])
	}
	for rel := range after {
		if strings.HasPrefix(rel, "backup/deleted/") {
			t.Errorf("%s is still there after the load", rel)
		}
	}
}
