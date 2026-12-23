// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

// legacyFolder has its layouts in the root: Desktop and Star Citizen with a
// layout each, Elite on Star Citizen's profile too, a game profile that is
// not on the KB7, and two layouts that no game profile uses.
func legacyFolder(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"desk.toml":             "profile = 0\nname = \"Desk\"\n[[button]]\npage = 1\nposition = 0\ntitle = \"Mail\"\naction = [\"A\"]\n",
		"sc.toml":               "# Written by hand.\nprofile = 1\nname = \"Star Citizen\"\n[[button]]\npage = 1\nposition = 0\ntitle = \"Gear\"\naction = [\"N\"]\n",
		"spare.toml":            "profile = 3\nname = \"Spare\"\n",
		"four.toml":             "profile = 4\n",
		"profiles/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n",
		"profiles/sc.toml":      "name = \"Star Citizen\"\nprogram = \"sc.exe\"\norder = 1\n[devices]\nkb7 = 1\n",
		"profiles/elite.toml":   "name = \"Elite\"\nprogram = \"elite.exe\"\norder = 2\n[devices]\nkb7 = 1\n",
		"profiles/off.toml":     "name = \"Off\"\nprogram = \"off.exe\"\norder = 3\n",
	}
	for k, v := range extra {
		if v == "" {
			delete(files, k)
			continue
		}
		files[k] = v
	}
	return folder(t, files)
}

// rewriteNow makes the first save from the window: the buttons of profile
// slot saved as they are.
func rewriteNow(t *testing.T, dir string, slot byte) SidesResult {
	t.Helper()
	_, data, err := LayoutFile(dir, slot)
	if err != nil {
		t.Fatal(err)
	}
	f, err := layout.DecodeFile(data)
	if err != nil {
		t.Fatal(err)
	}
	res, err := SaveButtons(dir, slot, ButtonsVersion(f), f.Buttons)
	if err != nil {
		t.Fatal(err)
	}
	return SidesResult{Result: res}
}

// gameNamed is the game profile called name in cfg, Desktop included.
func gameNamed(t *testing.T, cfg *layout.Config, name string) *layout.Game {
	t.Helper()
	if cfg.Desktop != nil && cfg.Desktop.Name == name {
		return cfg.Desktop
	}
	for i := range cfg.Games {
		if cfg.Games[i].Name == name {
			return &cfg.Games[i]
		}
	}
	t.Fatalf("no game profile %q", name)
	return nil
}

func slotOf(g *layout.Game) int {
	if g.KB7 == nil {
		return -1
	}
	return int(*g.KB7)
}

// withoutBackups is a snapshot without backup/changed/.
func withoutBackups(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		if !strings.HasPrefix(k, "backup/changed/") {
			out[k] = v
		}
	}
	return out
}

func TestRewriteCases(t *testing.T) {
	dir := legacyFolder(t, nil)
	before := snapshot(t, dir)
	if cfg := mustLoad(t, dir); !cfg.Legacy {
		t.Fatal("the folder does not load as one with its layouts in the root")
	}
	// Loading as the window shows it writes nothing.
	planned, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Fatal("Load wrote to the folder")
	}

	res := rewriteNow(t, dir, 0)
	if res.Change != Apply || res.Migrated {
		t.Errorf("result = %+v", res.Result)
	}
	cfg := mustLoad(t, dir)
	if cfg.Legacy {
		t.Fatal("still in the old form")
	}

	cases := []struct {
		name, short, kb7File string
		slot                 int
		program              string
	}{
		// The layout's name differs: it becomes the short name.
		{"Desktop", "Desk", "devices/kb7/profiles/desktop.toml", 0, ""},
		// The same name: no short name.
		{"Star Citizen", "", "devices/kb7/profiles/sc.toml", 1, "sc.exe"},
		// A later game profile on the same profile: off the KB7.
		{"Elite", "", "devices/kb7/profiles/elite.toml", -1, "elite.exe"},
		// Not on the KB7: stays so, without a KB7 file.
		{"Off", "", "", -1, "off.exe"},
		// Layouts that no game profile used: game profiles without a program.
		{"Spare", "", "devices/kb7/profiles/spare.toml", 3, ""},
		{"Profile 5", "", "devices/kb7/profiles/profile-5.toml", 4, ""},
	}
	for _, c := range cases {
		g := gameNamed(t, cfg, c.name)
		if g.ShortName != c.short || slotOf(g) != c.slot || g.Program != c.program {
			t.Errorf("%s = %+v, slot %d", c.name, g, slotOf(g))
		}
		if c.kb7File == "" {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(layout.KB7FileOf(g)))); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s has a KB7 file (%v)", c.name, err)
			}
			continue
		}
		if got := layout.KB7FileOf(g); got != c.kb7File {
			t.Errorf("%s: KB7 file %s, want %s", c.name, got, c.kb7File)
		}
		if c.slot < 0 {
			continue
		}
		p := profileOf(cfg, byte(c.slot))
		if p == nil || p.Name != layout.KeyboardName(g) {
			t.Errorf("%s: profile %+v", c.name, p)
		}
	}
	// The copy holds Star Citizen's buttons, and profile 2, which the folder
	// did not name, stays out of it.
	if f := fileOf(t, dir, "devices/kb7/profiles/elite.toml"); len(f.Buttons) != 1 || f.Buttons[0].Title != "Gear" {
		t.Errorf("copy = %+v", f)
	}
	if p := profileOf(cfg, 2); p != nil {
		t.Errorf("profile 2 = %+v", p)
	}
	// The order of the new game profiles follows the others.
	if g := gameNamed(t, cfg, "Spare"); g.Order != 4 {
		t.Errorf("Spare order = %d", g.Order)
	}
	// The window saw beforehand what the rewrite made.
	for n := byte(0); n <= 4; n++ {
		a, b := profileOf(planned, n), profileOf(cfg, n)
		if a == nil && b == nil && n == 2 {
			continue
		}
		if a == nil || b == nil || a.Name != b.Name || !reflect.DeepEqual(a.Buttons, b.Buttons) {
			t.Errorf("profile %d: planned %+v, made %+v", n, a, b)
		}
	}

	// Each layout of the root is in backup/changed/ with its bytes, and gone.
	got := map[string]string{}
	for _, b := range res.Backups {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(b)))
		if err != nil {
			t.Fatal(err)
		}
		got[string(data)] = b
	}
	for _, rel := range []string{"desk.toml", "sc.toml", "spare.toml", "four.toml"} {
		if _, ok := got[before[rel]]; !ok {
			t.Errorf("%s is not in backup/changed/ as it was: %v", rel, res.Backups)
		}
		if _, err := os.Stat(filepath.Join(dir, rel)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s still there", rel)
		}
	}
	for _, rel := range []string{"profiles/desktop.toml", "profiles/elite.toml"} {
		if _, ok := got[before[rel]]; !ok {
			t.Errorf("the game file %s changed and is not in backup/changed/ as it was", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(layout.RewriteFolder))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s left behind (%v)", layout.RewriteFolder, err)
	}
}

func TestRewriteNoFreeProfile(t *testing.T) {
	// Every profile has a game profile; Elite shares 1 and goes off the KB7
	// with its copy kept.
	dir := legacyFolder(t, map[string]string{
		"profiles/spare.toml": "name = \"Spare\"\nprogram = \"spare.exe\"\norder = 4\n[devices]\nkb7 = 3\n",
		"profiles/four.toml":  "name = \"Four\"\nprogram = \"four.exe\"\norder = 5\n[devices]\nkb7 = 4\n",
		"two.toml":            "profile = 2\n",
		"profiles/two.toml":   "name = \"Two\"\nprogram = \"two.exe\"\norder = 6\n[devices]\nkb7 = 2\n",
	})
	rewriteNow(t, dir, 0)
	cfg := mustLoad(t, dir)
	g := gameNamed(t, cfg, "Elite")
	if g.KB7 != nil {
		t.Errorf("Elite = %+v, want off the KB7", g)
	}
	data, err := os.ReadFile(filepath.Join(dir, "devices", "kb7", "profiles", "elite.toml"))
	if err != nil {
		t.Fatalf("the copy was not kept: %v", err)
	}
	if !strings.Contains(string(data), "Gear") {
		t.Errorf("copy:\n%s", data)
	}
	if len(cfg.Profiles) != 5 {
		t.Errorf("profiles = %d", len(cfg.Profiles))
	}
}

func TestRewriteNamesThatDifferByCase(t *testing.T) {
	dir := legacyFolder(t, map[string]string{
		// Differs by case only: the keyboard keeps showing it.
		"desk.toml": "profile = 0\nname = \"desktop\"\n",
		// An unused layout called like a game profile, in other letters.
		"spare.toml": "profile = 3\nname = \"ELITE\"\n",
	})
	rewriteNow(t, dir, 0)
	cfg := mustLoad(t, dir)
	if g := gameNamed(t, cfg, "Desktop"); g.ShortName != "desktop" {
		t.Errorf("Desktop = %+v", g)
	}
	g := gameNamed(t, cfg, "ELITE 2")
	if g.ShortName != "ELITE" || slotOf(g) != 3 || layout.KB7FileOf(g) != "devices/kb7/profiles/elite-2.toml" {
		t.Errorf("ELITE 2 = %+v", g)
	}
	if p := profileOf(cfg, 3); p == nil || p.Name != "ELITE" {
		t.Errorf("profile 3 = %+v", p)
	}
}

func TestRewriteTwice(t *testing.T) {
	dir := legacyFolder(t, nil)
	rewriteNow(t, dir, 0)
	once := withoutBackups(snapshot(t, dir))
	res := rewriteNow(t, dir, 0)
	if res.Migrated || len(res.Backups) != 0 || res.Change != NoChange {
		t.Errorf("second save = %+v", res.Result)
	}
	if twice := withoutBackups(snapshot(t, dir)); !reflect.DeepEqual(once, twice) {
		t.Errorf("the second save changed the folder:\n%v\n%v", keys(once), keys(twice))
	}
}

// A folder already in the new form is left alone: a save writes its own
// file only.
func TestRewriteLeavesTheNewFormAlone(t *testing.T) {
	dir := profileFolder(t, nil)
	v, err := openView(dir, viewOpts{rewrite: true, pin: true})
	if err != nil {
		t.Fatal(err)
	}
	if v.rw != nil {
		t.Fatalf("something comes first: %+v", v.rw)
	}
	before := snapshot(t, dir)
	rewriteNow(t, dir, 0)
	after := snapshot(t, dir)
	for k := range after {
		if after[k] != before[k] && k != "devices/kb7/profiles/desktop.toml" && !strings.HasPrefix(k, "backup/changed/devices-kb7-profiles-desktop-") {
			t.Errorf("%s changed", k)
		}
	}
}

func TestRewriteMigratesFirst(t *testing.T) {
	dir := migrationFolder(t, nil)
	res := rewriteNow(t, dir, 0)
	if !res.Migrated {
		t.Errorf("result = %+v", res.Result)
	}
	cfg := mustLoad(t, dir)
	if cfg.Legacy || cfg.Desktop == nil || slotOf(cfg.Desktop) != 0 {
		t.Fatalf("after: %+v", cfg)
	}
	if p, g := cfg.Choose([]string{"StarCitizen.exe"}); p != 1 || g == nil || layout.KB7FileOf(g) != "devices/kb7/profiles/starcitizen.toml" {
		t.Errorf("StarCitizen.exe chooses %d, %+v", p, g)
	}
	if len(cfg.Profiles) != 3 {
		t.Errorf("profiles = %+v", cfg.Profiles)
	}
}

// Nothing of the old form is lost: loaded before and after, the folder
// gives the same profiles and game profiles when no profile was shared and
// each layout has a name.
func TestRewriteKeepsWhatLoads(t *testing.T) {
	dir := legacyFolder(t, map[string]string{
		"profiles/elite.toml": "",
		"spare.toml":          "",
		"four.toml":           "",
	})
	before := mustLoad(t, dir)
	rewriteNow(t, dir, 1)
	after := mustLoad(t, dir)
	if len(before.Profiles) != len(after.Profiles) {
		t.Fatalf("profiles %d, then %d", len(before.Profiles), len(after.Profiles))
	}
	for i := range before.Profiles {
		a, b := before.Profiles[i], after.Profiles[i]
		a.File, b.File = "", ""
		if !reflect.DeepEqual(a, b) {
			t.Errorf("profile %d:\nbefore %+v\nafter  %+v", i, a, b)
		}
	}
	gamesOf := func(cfg *layout.Config) []string {
		var out []string
		for _, g := range append([]layout.Game{*cfg.Desktop}, cfg.Games...) {
			out = append(out, g.Name+"|"+g.Program+"|"+string(rune('0'+slotOf(&g))))
		}
		sort.Strings(out)
		return out
	}
	if a, b := gamesOf(before), gamesOf(after); !reflect.DeepEqual(a, b) {
		t.Errorf("games %v, then %v", a, b)
	}
}

func TestRewriteKeepsHandWrittenFiles(t *testing.T) {
	dir := legacyFolder(t, nil)
	hand := snapshot(t, dir)["sc.toml"]
	res := rewriteNow(t, dir, 0)
	found := false
	for _, b := range res.Backups {
		if data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(b))); string(data) == hand {
			found = true
		}
	}
	if !found {
		t.Errorf("the hand-written sc.toml is not in backup/changed/ as it was: %v", res.Backups)
	}
}

// A rewrite that stops at any write leaves a folder that loads, and the
// next save finishes it with the same result as one that did not stop.
func TestRewriteInterrupted(t *testing.T) {
	want := func() map[string]string {
		dir := legacyFolder(t, nil)
		rewriteNow(t, dir, 0)
		return withoutBackups(snapshot(t, dir))
	}()
	broken := errors.New("disk full")
	orig := newSaveWriter
	t.Cleanup(func() { newSaveWriter = orig })
	for stop := 1; ; stop++ {
		dir := legacyFolder(t, nil)
		calls, failed := 0, false
		newSaveWriter = func(d string) *writer {
			w := newWriter(d)
			write, rename := w.writeFile, w.rename
			w.writeFile = func(path string, data []byte) error {
				calls++
				if calls == stop {
					failed = true
					return broken
				}
				return write(path, data)
			}
			w.rename = func(from, to string) error {
				calls++
				if calls == stop {
					failed = true
					return broken
				}
				return rename(from, to)
			}
			return w
		}
		_, data, err := LayoutFile(dir, 0)
		if err != nil {
			t.Fatal(err)
		}
		f, _ := layout.DecodeFile(data)
		_, err = SaveButtons(dir, 0, ButtonsVersion(f), f.Buttons)
		newSaveWriter = orig
		if !failed {
			if err != nil {
				t.Fatal(err)
			}
			if stop < 5 {
				t.Fatalf("only %d writes", stop)
			}
			break
		}
		if !errors.Is(err, broken) {
			t.Fatalf("stop %d: err = %v", stop, err)
		}
		if _, err := layout.Load(dir); err != nil {
			t.Fatalf("stop %d: the folder does not load: %v", stop, err)
		}
		rewriteNow(t, dir, 0)
		if got := withoutBackups(snapshot(t, dir)); !reflect.DeepEqual(got, want) {
			t.Errorf("stop %d: after the next save\n%v\nwant\n%v", stop, keys(got), keys(want))
			for k := range want {
				if got[k] != want[k] {
					t.Errorf("stop %d: %s =\n%s\nwant\n%s", stop, k, got[k], want[k])
				}
			}
		}
	}
}

// The configuration folder of a real installation, copied: set
// COMMANDER_REAL_FOLDER to its path. The original is only read.
func TestRewriteRealFolderCopy(t *testing.T) {
	src := os.Getenv("COMMANDER_REAL_FOLDER")
	if src == "" {
		t.Skip("COMMANDER_REAL_FOLDER is not set")
	}
	dir := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dir, rel), 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			// Such as the lock of a Commander that runs on it.
			t.Logf("not copied: %v", err)
			return nil
		}
		return os.WriteFile(filepath.Join(dir, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	before := mustLoad(t, dir)
	rewriteNow(t, dir, 0)
	after := mustLoad(t, dir)
	var names []string
	for rel := range snapshot(t, dir) {
		if strings.HasSuffix(rel, ".toml") && !strings.HasPrefix(rel, ".git/") {
			names = append(names, rel)
		}
	}
	sort.Strings(names)
	t.Logf("files after: %s", strings.Join(names, ", "))
	for _, g := range append([]layout.Game{*after.Desktop}, after.Games...) {
		t.Logf("game profile %q short %q program %q slot %d file %s", g.Name, g.ShortName, g.Program, slotOf(&g), layout.KB7FileOf(&g))
	}
	if len(before.Profiles) != len(after.Profiles) {
		t.Fatalf("profiles %d, then %d", len(before.Profiles), len(after.Profiles))
	}
	for _, p := range before.Profiles {
		q := profileOf(after, p.Number)
		t.Logf("profile %d: name %q then %q, %d buttons then %d", p.Number, p.Name, q.Name, len(p.Buttons), len(q.Buttons))
		if !reflect.DeepEqual(p.Buttons, q.Buttons) || !reflect.DeepEqual(p.Light, q.Light) || !reflect.DeepEqual(p.StoredLight, q.StoredLight) {
			t.Errorf("profile %d changed", p.Number)
		}
	}
}
