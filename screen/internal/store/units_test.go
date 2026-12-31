// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

const (
	cometSettings = "devices/acme-comet/settings.toml"
	cometSC       = "devices/acme-comet/profiles/sc.toml"
	slabSettings  = "devices/zenith-slab/settings.toml"
	slabSC        = "devices/zenith-slab/profiles/sc.toml"
)

func dataDevice(id, kind string, zones ...string) layout.Unit {
	maker, name, _ := strings.Cut(id, "-")
	part := layout.UnitPart{Part: "lighting", V: 1, Scope: "profile", Effects: []layout.UnitEffect{{ID: "color", Colors: 1, Brightness: true}, {ID: "off"}}}
	for _, z := range zones {
		part.Zones = append(part.Zones, layout.UnitZone{ID: z, Label: "Part " + z})
	}
	return layout.Unit{ID: id, Maker: maker, Name: name, Kind: kind, Access: "write", Parts: []layout.UnitPart{part}}
}

func acmeComet() layout.Unit  { return dataDevice("acme-comet", "mouse", "logo", "wheel") }
func zenithSlab() layout.Unit { return dataDevice("zenith-slab", "keyboard", "keys") }

func described(t *testing.T, u layout.Unit) string {
	t.Helper()
	return byCommander(t, u.Encode)
}

func lit(id, color string) layout.UnitLight {
	return layout.UnitLight{ID: id, Effect: "color", Colors: []string{color}, Brightness: 80}
}

func dark(id string) layout.UnitLight {
	return layout.UnitLight{ID: id, Effect: "off", Brightness: 75}
}

func lighting(t *testing.T, zones ...layout.UnitLight) string {
	t.Helper()
	return byCommander(t, layout.UnitFile{Zones: zones}.Encode)
}

func unitsFolder(t *testing.T, extra map[string]string) string {
	t.Helper()
	files := map[string]string{
		cometSettings: described(t, acmeComet()),
		cometSC:       lighting(t, lit("logo", "#112233"), dark("wheel")),
		slabSettings:  described(t, zenithSlab()),
		slabSC:        lighting(t, lit("keys", "#445566")),
	}
	maps.Copy(files, extra)
	return scFolder(t, files)
}

func deleteSC(t *testing.T, dir string, o DeleteOpts) Result {
	t.Helper()
	res, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), o)
	if err != nil {
		t.Fatal(err)
	}
	loads(t, dir)
	return res
}

func TestSaveUnitLightingKeepsWhatItDoesNotKnow(t *testing.T) {
	strip := layout.UnitLight{ID: "strip", Effect: "color", Colors: []string{"#010203"}, Brightness: 20}
	wave := layout.UnitLight{ID: "wheel", Effect: "wave", Colors: []string{"#aabbcc", "#ddeeff"}, Brightness: 30}
	dir := unitsFolder(t, map[string]string{cometSC: lighting(t, strip, lit("logo", "#112233"), wave)})
	part, _ := acmeComet().Lighting()
	shown := part.Looks(layout.UnitFile{Zones: []layout.UnitLight{lit("logo", "#112233"), wave}})
	shown[0] = lit("logo", "#778899")
	if err := part.CheckLooks(shown); err != nil {
		t.Fatal(err)
	}
	res, err := SaveUnitLighting(dir, acmeComet(), "sc.toml", shown)
	if err != nil || !res.Written || len(res.Backups) != 0 {
		t.Fatalf("%+v, %v", res, err)
	}
	if got, want := textOf(t, dir, cometSC), lighting(t, lit("logo", "#778899"), wave, strip); got != want {
		t.Errorf("the file has\n%s\nwant\n%s", got, want)
	}
	shown[1] = lit("wheel", "#0A0B0C")
	if _, err := SaveUnitLighting(dir, acmeComet(), "SC.toml", shown); err != nil {
		t.Fatal(err)
	}
	if got, want := textOf(t, dir, cometSC), lighting(t, lit("logo", "#778899"), lit("wheel", "#0A0B0C"), strip); got != want {
		t.Errorf("the file has\n%s\nwant\n%s", got, want)
	}
}

func TestSaveUnitLightingOfAController(t *testing.T) {
	const file = "devices/acme-hub/profiles/sc.toml"
	hub := dataDevice("acme-hub", "lighting_controller", "one", "two", "three", "four")
	hub.Parts[0].Zones[1].Empty, hub.Parts[0].Zones[3].Untried = true, true
	wave := layout.UnitLight{ID: "two", Effect: "wave", Colors: []string{"#aabbcc", "#ddeeff"}, Brightness: 30}
	four := lit("four", "#010203")
	dir := unitsFolder(t, map[string]string{file: lighting(t, wave, four)})
	saves := func(what string, looks, want []layout.UnitLight) {
		t.Helper()
		if _, err := SaveUnitLighting(dir, hub, "sc.toml", looks); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got, want := textOf(t, dir, file), lighting(t, want...); got != want {
			t.Errorf("%s: the file has\n%s\nwant\n%s", what, got, want)
		}
	}
	part, _ := hub.Lighting()
	two := part.Looks(layout.UnitFile{Zones: []layout.UnitLight{wave}})[0]
	one := lit("one", "#112233")
	saves("a channel that wasn't there yet", []layout.UnitLight{one, two}, []layout.UnitLight{one, wave, four})
	three := dark("three")
	saves("another one", []layout.UnitLight{one, two, three}, []layout.UnitLight{one, wave, three, four})
	saves("one that isn't set anymore", []layout.UnitLight{one, three}, []layout.UnitLight{one, three, four})
	before := snapshot(t, dir)
	for name, looks := range map[string][]layout.UnitLight{"nothing": {}, "one that can't be set": {one, dark("four")}} {
		if res, err := SaveUnitLighting(dir, hub, "sc.toml", looks); err == nil || res.Written {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("the folder changed: %v", keys(got))
	}
}

func TestSaveUnitLightingRefuses(t *testing.T) {
	dir := unitsFolder(t, nil)
	before := snapshot(t, dir)
	both := []layout.UnitLight{dark("logo"), dark("wheel")}
	for name, c := range map[string]struct {
		u     layout.Unit
		file  string
		looks []layout.UnitLight
	}{
		"a missing part":  {acmeComet(), "sc.toml", both[:1]},
		"a path":          {acmeComet(), "../sc.toml", both},
		"a bad id":        {dataDevice("../a-b", "mouse", "logo", "wheel"), "sc.toml", both},
		"no lighting":     {layout.Unit{ID: "acme-comet"}, "sc.toml", both},
		"nothing at once": {acmeComet(), "sc.toml", []layout.UnitLight{}},
	} {
		if res, err := SaveUnitLighting(dir, c.u, c.file, c.looks); err == nil || res.Written {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("the folder changed: %v", keys(got))
	}
}

func TestSaveUnitLightingLeavesADamagedFile(t *testing.T) {
	dir := unitsFolder(t, map[string]string{cometSC: "[[zone]]\nid = \"logo\"\nefect = \"off\"\n"})
	before := snapshot(t, dir)
	for name, looks := range map[string][]layout.UnitLight{"a save": {dark("logo"), dark("wheel")}, "Remove lighting": nil} {
		_, err := SaveUnitLighting(dir, acmeComet(), "sc.toml", looks)
		var damaged *DamagedError
		if !errors.As(err, &damaged) || !strings.Contains(err.Error(), cometSC+": line 3") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("the folder changed: %v", keys(got))
	}
}

func TestSaveUnitLightingDescribesTheDevice(t *testing.T) {
	const desktop = "devices/acme-comet/profiles/desktop.toml"
	dir := gameFolder(t, nil)
	looks := []layout.UnitLight{lit("logo", "#112233"), dark("wheel")}
	if _, err := SaveUnitLighting(dir, acmeComet(), "desktop.toml", looks); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	if after[cometSettings] != described(t, acmeComet()) || after[desktop] != lighting(t, looks...) {
		t.Fatalf("%v", after)
	}
	mustPut(t, dir, cometSettings, "# mine\n"+after[cometSettings])
	if _, err := SaveUnitLighting(dir, acmeComet(), "desktop.toml", looks); err != nil {
		t.Fatal(err)
	}
	if got := textOf(t, dir, cometSettings); !strings.HasPrefix(got, "# mine\n") {
		t.Errorf("the description was written again:\n%s", got)
	}
}

func TestUnitLightingOfTwoDevicesAndProfiles(t *testing.T) {
	dir := unitsFolder(t, map[string]string{"devices/acme-comet/profiles/desktop.toml": lighting(t, dark("logo"), dark("wheel"))})
	before := snapshot(t, dir)
	if _, err := SaveUnitLighting(dir, acmeComet(), "sc.toml", []layout.UnitLight{lit("logo", "#ABCDEF"), dark("wheel")}); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	if after[cometSC] == before[cometSC] {
		t.Error("nothing was saved")
	}
	after[cometSC] = before[cometSC]
	if !reflect.DeepEqual(after, before) {
		t.Errorf("another file changed: %v", keys(after))
	}
}

func TestRemoveUnitLighting(t *testing.T) {
	dir := unitsFolder(t, nil)
	was := textOf(t, dir, cometSC)
	res, err := SaveUnitLighting(dir, acmeComet(), "sc.toml", nil)
	if err != nil || len(res.Backups) != 1 || !strings.HasPrefix(res.Backups[0], "backup/changed/") {
		t.Fatalf("%+v, %v", res, err)
	}
	after := snapshot(t, dir)
	if _, there := after[cometSC]; there || after[res.Backups[0]] != was {
		t.Errorf("after the removal: %v", keys(after))
	}
	if res, err = SaveUnitLighting(dir, dataDevice("acme-other", "mouse", "a", "b"), "sc.toml", nil); err != nil || res.Written {
		t.Errorf("without a file: %+v, %v", res, err)
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, after) {
		t.Errorf("a removal of nothing wrote: %v", keys(got))
	}
}

func TestRememberUnit(t *testing.T) {
	dir := gameFolder(t, nil)
	u := acmeComet()
	if res, err := RememberUnit(dir, u); err != nil || !res.Written {
		t.Fatalf("%+v, %v", res, err)
	}
	if got := textOf(t, dir, cometSettings); got != described(t, u) {
		t.Fatalf("the file has\n%s", got)
	}
	path := filepath.Join(dir, filepath.FromSlash(cometSettings))
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if res, err := RememberUnit(dir, u); err != nil || res.Written {
		t.Errorf("the same again: %+v, %v", res, err)
	}
	if fi, err := os.Stat(path); err != nil || !fi.ModTime().Equal(old) {
		t.Errorf("written again: %v", err)
	}
	u.Parts[0].Zones[0].Label = "Badge"
	if res, err := RememberUnit(dir, u); err != nil || !res.Written || len(res.Backups) != 0 || textOf(t, dir, cometSettings) != described(t, u) {
		t.Errorf("another label: %+v, %v", res, err)
	}
	u.Access = "read"
	if res, err := RememberUnit(dir, u); err != nil || !res.Written || textOf(t, dir, cometSettings) != described(t, u) {
		t.Errorf("a device that only reads now: %+v, %v", res, err)
	}
	slab := zenithSlab()
	slab.ID, slab.Access, slab.Parts = "zenith-reader", "read", nil
	if res, err := RememberUnit(dir, slab); err != nil || !res.Written || textOf(t, dir, "devices/zenith-reader/settings.toml") != described(t, slab) {
		t.Errorf("a new device that only reads: %+v, %v", res, err)
	}
	slab = zenithSlab()
	slab.Kind = "keypad"
	if res, err := RememberUnit(dir, slab); err != nil || res.Written {
		t.Errorf("a new device without a page: %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "devices", "zenith-slab")); !os.IsNotExist(err) {
		t.Errorf("it got a folder: %v", err)
	}
	mustPut(t, dir, cometSettings, "[device")
	var damaged *DamagedError
	if _, err := RememberUnit(dir, acmeComet()); !errors.As(err, &damaged) || textOf(t, dir, cometSettings) != "[device" {
		t.Errorf("a damaged file: %v", err)
	}
	slab = zenithSlab()
	slab.ID = "../zenith-slab"
	if _, err := RememberUnit(dir, slab); err == nil {
		t.Error("a path as the id passed")
	}
}

func TestUnitsFollowAGameProfile(t *testing.T) {
	const cometDesktop, slabDesktop = "devices/acme-comet/profiles/desktop.toml", "devices/zenith-slab/profiles/desktop.toml"
	dir := unitsFolder(t, map[string]string{
		cometDesktop: lighting(t, dark("logo"), dark("wheel")),
		slabDesktop:  lighting(t, dark("keys")),
	})
	before := snapshot(t, dir)

	made, _, err := DuplicateGame(dir, "profiles/sc.toml", CopyOpts{Off: []string{"zenith-slab"}})
	if err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	if after["devices/acme-comet/"+made] != before[cometSC] {
		t.Errorf("the copy's lighting: %q", after["devices/acme-comet/"+made])
	}
	if _, there := after["devices/zenith-slab/"+made]; there {
		t.Error("the lighting of a device that is off was copied")
	}
	if _, err := DeleteGame(dir, made, fileVersion(t, dir, made), DeleteOpts{Files: true}); err != nil {
		t.Fatal(err)
	}
	if _, there := snapshot(t, dir)["devices/acme-comet/"+made]; there {
		t.Error("the copy's lighting stayed")
	}

	deleteSC(t, dir, DeleteOpts{})
	after = snapshot(t, dir)
	for _, rel := range []string{cometSC, slabSC} {
		if after["backup/deleted/sc/"+rel] != before[rel] || after[rel] != "" {
			t.Errorf("%s was not kept: %v", rel, keys(after))
		}
	}
	file, _, err := LoadKept(dir, "sc", false)
	if err != nil || file != "profiles/sc.toml" {
		t.Fatalf("%q, %v", file, err)
	}
	if after = snapshot(t, dir); after[cometSC] != before[cometSC] || after[slabSC] != before[slabSC] {
		t.Errorf("after the load: %v", keys(after))
	}

	res := deleteSC(t, dir, DeleteOpts{Files: true})
	after = snapshot(t, dir)
	moved := 0
	for _, rel := range res.Moved {
		if strings.Contains(rel, "acme-comet") && after[rel] == before[cometSC] || strings.Contains(rel, "zenith-slab") && after[rel] == before[slabSC] {
			moved++
		}
	}
	if moved != 2 || after[cometSC] != "" || after[slabSC] != "" {
		t.Errorf("with its files: moved %v", res.Moved)
	}
	if after[cometDesktop] != before[cometDesktop] || after[slabDesktop] != before[slabDesktop] {
		t.Error("the default profile's lighting moved")
	}
}

func TestUnitLightingOfAnotherDefaultProfile(t *testing.T) {
	const desktop, light = "profiles/desktop.toml", "devices/acme-comet/profiles/desktop.toml"
	dir := defaultFolder(t, map[string]string{
		cometSettings: described(t, acmeComet()),
		cometSC:       lighting(t, lit("logo", "#112233"), dark("wheel")),
		light:         lighting(t, dark("logo"), dark("wheel")),
	})
	before := snapshot(t, dir)
	if _, err := SetDefault(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), false); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteGame(dir, desktop, fileVersion(t, dir, desktop), DeleteOpts{}); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	if after[cometSC] != before[cometSC] {
		t.Error("the default profile's lighting moved")
	}
	if after["backup/deleted/desktop/"+light] != before[light] || after[light] != "" {
		t.Errorf("the lighting did not go along: %v", keys(after))
	}
	file, _, err := LoadKept(dir, "desktop", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, dir)["devices/acme-comet/"+file]; got != before[light] {
		t.Errorf("%s has the lighting %q", file, got)
	}
}

func TestLoadBringsBackEveryUnit(t *testing.T) {
	dir := unitsFolder(t, nil)
	before := snapshot(t, dir)
	deleteSC(t, dir, DeleteOpts{})
	if err := os.RemoveAll(filepath.Join(dir, "devices", "zenith-slab")); err != nil {
		t.Fatal(err)
	}
	const kept = "backup/deleted/sc/" + slabSC
	mustPut(t, dir, kept, "[[zone]]\nid = 1\n")
	broken := snapshot(t, dir)
	if _, _, err := LoadKept(dir, "sc", false); err == nil || !strings.Contains(err.Error(), slabSC) {
		t.Errorf("damaged lighting: %v", err)
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, broken) {
		t.Errorf("a refused load changed the folder: %v", keys(got))
	}
	mustPut(t, dir, kept, before[slabSC])
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	if after[cometSC] != before[cometSC] || after[slabSC] != before[slabSC] {
		t.Errorf("after the load: %v", keys(after))
	}
	if got := listKept(t, dir); len(got) != 0 {
		t.Errorf("still kept: %v", got)
	}
}

func TestALoadedDeviceFolderCountsAtOnce(t *testing.T) {
	const kept = "backup/deleted/sc/"
	mine := "# mine\n" + described(t, zenithSlab())
	dir := unitsFolder(t, map[string]string{slabSettings: mine})
	before := snapshot(t, dir)
	deleteSC(t, dir, DeleteOpts{})
	after := snapshot(t, dir)
	if after[slabSettings] != mine || after[kept+slabSettings] != mine {
		t.Errorf("the description after a delete: %q, kept %q", after[slabSettings], after[kept+slabSettings])
	}
	if err := os.RemoveAll(filepath.Join(dir, "devices", "zenith-slab")); err != nil {
		t.Fatal(err)
	}
	renamed := strings.Replace(before[cometSettings], "comet", "Star", 1)
	mustPut(t, dir, cometSettings, renamed)
	if _, _, err := LoadKept(dir, "sc", false); err != nil {
		t.Fatal(err)
	}
	after = snapshot(t, dir)
	if after[slabSettings] != mine || after[slabSC] != before[slabSC] {
		t.Errorf("a folder that was gone: %q", after[slabSettings])
	}
	if after[cometSettings] != renamed {
		t.Errorf("a description that was there changed: %q", after[cometSettings])
	}
	deleteSC(t, dir, DeleteOpts{})
	after = snapshot(t, dir)
	if after[slabSC] != "" || after[kept+slabSC] != before[slabSC] {
		t.Errorf("the next delete left the lighting: %v", keys(after))
	}
	file, _, err := SaveGame(dir, "", "", GameEdit{Name: "SC", Program: "Other.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if got, there := snapshot(t, dir)["devices/zenith-slab/"+file]; there {
		t.Errorf("the new game profile has the lighting %q", got)
	}
}

func TestDamagedUnitLightingInACopyAndADelete(t *testing.T) {
	const broken = "[[zone]]\r\nid = 'logo'\r\nefect = 'off'\r\n"
	dir := unitsFolder(t, map[string]string{cometSC: broken})
	before := snapshot(t, dir)
	if _, res, err := DuplicateGame(dir, "profiles/sc.toml", CopyOpts{}); err == nil || res.Written || !strings.Contains(err.Error(), cometSC+": line 3") {
		t.Errorf("a duplicate: %+v, %v", res, err)
	}
	if got := snapshot(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("a refused duplicate changed the folder: %v", keys(got))
	}
	deleteSC(t, dir, DeleteOpts{})
	if got := snapshot(t, dir)["backup/deleted/sc/"+cometSC]; got != broken {
		t.Errorf("kept %q", got)
	}
}

func TestDeleteThatStopsHalfway(t *testing.T) {
	dir := unitsFolder(t, nil)
	before := snapshot(t, dir)
	newSaveWriter = func(dir string) *writer {
		w := newWriter(dir)
		rename := w.rename
		w.rename = func(from, to string) error {
			if from == w.abs("profiles/sc.toml") {
				return errStopped
			}
			return rename(from, to)
		}
		return w
	}
	t.Cleanup(func() { newSaveWriter = newWriter })
	if _, err := DeleteGame(dir, "profiles/sc.toml", fileVersion(t, dir, "profiles/sc.toml"), DeleteOpts{}); !errors.Is(err, errStopped) {
		t.Fatal(err)
	}
	if cfg := loads(t, dir); len(cfg.Games) != 1 {
		t.Errorf("games %+v", cfg.Games)
	}
	after := snapshot(t, dir)
	for rel, was := range before {
		if after[rel] != was {
			t.Errorf("%s is gone or changed", rel)
		}
	}
}

func TestANewGameProfileTakesNoOldUnitLighting(t *testing.T) {
	old := lighting(t, lit("logo", "#112233"), dark("wheel"))
	with := func(name string) map[string]string {
		return map[string]string{cometSettings: described(t, acmeComet()), "devices/acme-comet/profiles/" + name + ".toml": old}
	}
	dir := gameFolder(t, with("new"))
	if file, _, err := SaveGame(dir, "", "", GameEdit{Name: "New", Program: "New.exe"}); err != nil || file != "profiles/new-2.toml" {
		t.Errorf("a new one: %q, %v", file, err)
	}

	dir = scFolder(t, with("sc-copy"))
	if file, _, err := DuplicateGame(dir, "profiles/sc.toml", CopyOpts{}); err != nil || file != "profiles/sc-copy-2.toml" {
		t.Errorf("a duplicate: %q, %v", file, err)
	}

	dir = migrationFolder(t, with("starcitizen"))
	rewriteNow(t, dir, 0)
	if g := gameNamed(t, mustLoad(t, dir), "StarCitizen"); filepath.Base(g.File) != "starcitizen-2.toml" {
		t.Errorf("a migrated one: %s", g.File)
	}

	for name, c := range map[string]struct {
		gone string
		want string
	}{"with lighting of its own": {slabSC, "profiles/sc-2.toml"}, "without": {cometSC, "profiles/sc.toml"}} {
		dir = unitsFolder(t, nil)
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(c.gone))); err != nil {
			t.Fatal(err)
		}
		deleteSC(t, dir, DeleteOpts{})
		mustPut(t, dir, cometSC, old)
		if file, _, err := LoadKept(dir, "sc", false); err != nil || file != c.want {
			t.Errorf("a loaded one %s: %q, %v", name, file, err)
		}
		if got := textOf(t, dir, cometSC); got != old {
			t.Errorf("a loaded one %s changed the lighting that was there", name)
		}
	}

	dir = unitsFolder(t, nil)
	deleteSC(t, dir, DeleteOpts{})
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(cometSettings))); err != nil {
		t.Fatal(err)
	}
	mustPut(t, dir, cometSC, old)
	if file, _, err := LoadKept(dir, "sc", false); err != nil || file != "profiles/sc-2.toml" {
		t.Errorf("in a folder without a description: %q, %v", file, err)
	}
}

func TestUnitLightingBeforeAndAfterMigration(t *testing.T) {
	light := lighting(t, lit("logo", "#112233"), dark("wheel"))
	dir := migrationFolder(t, map[string]string{cometSettings: described(t, acmeComet()), "devices/acme-comet/profiles/kb7-1.toml": light})
	rewriteNow(t, dir, 0)
	file := layout.PadFileOf(gameNamed(t, mustLoad(t, dir), "StarCitizen"))
	if got := snapshot(t, dir)["devices/acme-comet/profiles/"+file]; got != light {
		t.Errorf("%s has the lighting %q", file, got)
	}
}

func TestUnitFilesMakeNoNeedlessBackup(t *testing.T) {
	const desktop = "devices/acme-comet/profiles/desktop.toml"
	dir := gameFolder(t, nil)
	for _, color := range []string{"#112233", "#445566"} {
		res, err := SaveUnitLighting(dir, acmeComet(), "desktop.toml", []layout.UnitLight{lit("logo", color), dark("wheel")})
		if err != nil || len(res.Backups) != 0 {
			t.Errorf("%s: %v, %v", color, res.Backups, err)
		}
	}
	byHand := "# mine\n" + textOf(t, dir, desktop)
	mustPut(t, dir, desktop, byHand)
	res, err := SaveUnitLighting(dir, acmeComet(), "desktop.toml", []layout.UnitLight{dark("logo"), dark("wheel")})
	if err != nil || len(res.Backups) != 1 || textOf(t, dir, res.Backups[0]) != byHand {
		t.Errorf("a file written by hand: %v, %v", res.Backups, err)
	}
}

func TestStoreWithoutUnits(t *testing.T) {
	notes := map[string]string{"devices/my-notes/profiles/a.toml": "mine", "devices/my-notes/profiles/desktop.toml": "mine too"}
	copies := map[string]string{
		"devices/kb7-backup/settings.toml": "[screen]\noff_after = 12\n", "devices/kb7-backup/profiles/a.toml": keptKB7File,
		"devices/everest-old/settings.toml": "[dock]\nclock = 3\n", "devices/everest-old/profiles/a.toml": "effect = \"off\"\n",
	}
	for name, extra := range map[string]map[string]string{"no folder": nil, "a folder of someone else": notes, "copies made by hand": copies} {
		files := map[string]string{"profiles/desktop.toml": "[devices]\nkb7 = 0\n", "profiles/a.toml": "name = \"A\"\nprogram = \"a.exe\"\n"}
		maps.Copy(files, extra)
		dir := folder(t, files)
		check := func(what string, want ...string) {
			t.Helper()
			want = slices.Sorted(slices.Values(append(slices.Collect(maps.Keys(extra)), want...)))
			got := snapshot(t, dir)
			if there := slices.Sorted(maps.Keys(got)); !slices.Equal(there, want) {
				t.Errorf("%s, %s: %v, want %v", name, what, there, want)
			}
			for rel, was := range extra {
				if got[rel] != was {
					t.Errorf("%s, %s: %s has %q", name, what, rel, got[rel])
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "devices")); (err == nil) != (extra != nil) {
				t.Errorf("%s, %s: devices: %v", name, what, err)
			}
		}
		made, _, err := DuplicateGame(dir, "profiles/a.toml", CopyOpts{NoLayout: true})
		if err != nil {
			t.Fatal(err)
		}
		check("a duplicate", "profiles/desktop.toml", "profiles/a.toml", made)
		if _, err := DeleteGame(dir, "profiles/a.toml", fileVersion(t, dir, "profiles/a.toml"), DeleteOpts{NoLayout: true}); err != nil {
			t.Fatal(err)
		}
		check("a delete", "profiles/desktop.toml", "backup/deleted/a/profiles/a.toml", made)
		if _, _, err := LoadKept(dir, "a", true); err != nil {
			t.Fatal(err)
		}
		check("a load", "profiles/desktop.toml", "profiles/a.toml", made)
		res, err := DeleteGame(dir, "profiles/a.toml", fileVersion(t, dir, "profiles/a.toml"), DeleteOpts{NoLayout: true, Files: true})
		if err != nil || len(res.Moved) != 1 {
			t.Fatalf("%s, a delete with its files: %v, %v", name, res.Moved, err)
		}
		check("a delete with its files", "profiles/desktop.toml", res.Moved[0], made)
	}
}
