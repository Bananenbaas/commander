// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const kb7Broken = "[[button]]\npage = 1\nposition = 0\npicture = \"pictures/none.png\"\naction = [\"A\"]\n"

func refusedFolders() map[string]map[string]string {
	own := map[string]string{"profiles/desktop.toml": gameDesktop, "profiles/more.toml": strings.Replace(gameElite, "Elite", "More", 1)}
	choice := "default = \"games/sc.toml\"\n"
	return map[string]map[string]string{
		"its KB7 file names no picture": changed(own, map[string]string{
			"games/sc.toml": gameSC, "kb7/profiles/sc.toml": kb7Broken, "displaypad/sc.toml": padButton, "profiles/settings.toml": choice,
		}),
		"its KB7 file has a wrong position": changed(own, map[string]string{
			"games/sc.toml": gameSC, "kb7/profiles/sc.toml": strings.Replace(kb7Button, "position = 0", "position = 90", 1),
		}),
		"its DisplayPad file is broken": changed(own, map[string]string{
			"games/sc.toml": gameSC, "kb7/profiles/sc.toml": kb7Button, "displaypad/sc.toml": "x =", "profiles/settings.toml": choice,
		}),
		"its slot is taken": changed(own, map[string]string{
			"games/elite.toml": gameElite, "kb7/profiles/elite.toml": kb7Button, "profiles/settings.toml": "default = \"games/elite.toml\"\n",
		}),
		"its slot is taken beside a root layout": changed(own, map[string]string{
			"games/elite.toml": gameElite, "settings.toml": "profile = 4\n", "kb7/settings.toml": "[screen]\noff_after = 5\n",
		}),
	}
}

func TestARefusedGameProfileStaysRefusedAfterAStop(t *testing.T) {
	withoutWaiting(t)
	for name, files := range refusedFolders() {
		t.Run(name, func(t *testing.T) {
			for rel := range convertedFrom(t, files) {
				if base := path.Base(rel); base == "sc.toml" || base == "elite.toml" || rel == "settings.toml" {
					t.Errorf("not stopped: %s is there", rel)
				}
			}
			crashEverywhere(t, files, 13)
		})
	}
}

func TestARefusedGameFileInUse(t *testing.T) {
	withoutWaiting(t)
	for name, files := range refusedFolders() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := convertedFrom(t, files)
			for rel := range files {
				if strings.HasPrefix(rel, "profiles/") && rel != oldChoice {
					continue
				}
				dir := folder(t, files)
				if _, _, err := (&faulty{stuck: filepath.Join(dir, filepath.FromSlash(rel))}).convert(dir); err == nil {
					t.Errorf("%s: no error", rel)
				}
				if _, _, err := (&faulty{}).convert(dir); err != nil {
					t.Error(err)
				}
				sameTree(t, rel, asConverted(t, dir), want)
			}
		})
	}
}

func TestUnfinishedDefaultSettingsAreUndone(t *testing.T) {
	withoutWaiting(t)
	files := together(mouseSet("g703/defaults/", "old"), unfinishedMouseSet())
	calls, want := reference(t, files)
	for i, c := range calls {
		for _, kind := range kindsOf(c.op) {
			t.Run(fmt.Sprintf("%d %s", i+1, kind), func(t *testing.T) {
				t.Parallel()
				dir := folder(t, files)
				_, _, err := (&faulty{at: i + 1, kind: kind}).convert(dir)
				nothingLost(t, "failed", dir, files)
				if c.op != "remove" {
					if err == nil {
						t.Error("no error")
					}
					sameTree(t, "undone", asConverted(t, dir), files)
				}
				if _, _, err := (&faulty{}).convert(dir); err != nil {
					t.Error(err)
				}
				sameTree(t, "the next run", finishedTree(t, dir), want)
			})
		}
	}
}

func TestAFolderChangedWhileOldFilesAreRemoved(t *testing.T) {
	withoutWaiting(t)
	files := changed(mouseSet("g703/defaults/", "old"), map[string]string{
		"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC, "games/elite.toml": gameElite,
		"kb7/profiles/sc.toml": kb7Button, "displaypad/sc.toml": padButton, "profiles/settings.toml": "default = \"games/sc.toml\"\n",
		"displaypad/settings.toml": "lock_picture = \"displaypad/a.png\"\n", "displaypad/a.png": "3", "pictures/a.png": "2",
		"defaults/rest": "asis\n",
	})
	for name, with := range map[string]map[string]string{
		"all at once":             {"games/sc.toml": gameSC + "# later\n", "games/elite.toml": removed, "defaults/rest": removed},
		"an edited picture":       {"displaypad/a.png": "4"},
		"an edited game profile":  {"games/sc.toml": gameSC + "# later\n"},
		"a new game profile":      {"games/new.toml": "name = \"New\"\nprogram = \"new.exe\"\n"},
		"a deleted game profile":  {"games/elite.toml": removed},
		"other default settings":  mouseSet("g703/defaults/", "later"),
		"a deleted choice":        {"profiles/settings.toml": removed},
		"the choice of another":   {"profiles/settings.toml": "default = \"games/elite.toml\"\n"},
		"a game profile now lost": {"games/sc.toml": "name =", "kb7/profiles/sc.toml": "x ="},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := convertedFrom(t, afterAStop(files, with))
			calls, _ := reference(t, files)
			for i, c := range calls {
				if _, isFile := files[c.path]; c.op != "remove" || !isFile || (i+len(name))%2 == 0 {
					continue
				}
				dir := folder(t, files)
				if _, _, err := (&faulty{stuck: filepath.Join(dir, filepath.FromSlash(c.path))}).convert(dir); err == nil {
					t.Fatalf("%s: no error", c.path)
				}
				now, _ := treeOf(t, dir)
				if slices.ContainsFunc(keys(with), func(rel string) bool { return with[rel] == removed && now[rel] == "" }) {
					continue
				}
				change(t, dir, with)

				if _, _, err := (&faulty{}).convert(dir); err != nil {
					t.Fatal(err)
				}
				sameTree(t, fmt.Sprintf("stopped at %d %s", i+1, c.path), asConverted(t, dir), want)
			}
		})
	}
}

func changeRecord(t *testing.T, dir string, to func(string) string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(conversionStarted))
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if text := to(string(data)); text == removed {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	} else {
		mustWrite(t, p, []byte(text))
	}
}

func syncedFolder() map[string]string {
	return changed(mouseSet("g703/defaults/", "old"), map[string]string{
		"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC, "kb7/profiles/sc.toml": kb7Button,
		"displaypad/settings.toml": "lock_picture = \"displaypad/a.png\"\n", "displaypad/a.png": "3", "pictures/a.png": "2",
	})
}

func afterPutting(t *testing.T, files map[string]string) (dir string, old []string) {
	t.Helper()
	return stoppedAt(t, files, lastPut(t, files)+1), slices.Sorted(maps.Keys(files))
}

func TestASecondComputerSeesFilesGoInAnyOrder(t *testing.T) {
	files := syncedFolder()
	want := convertedFrom(t, files)
	_, old := afterPutting(t, files)
	for first := range old {
		t.Run(old[first], func(t *testing.T) {
			t.Parallel()
			for count := 1; count <= len(old); count += 3 {
				dir, _ := afterPutting(t, files)
				gone := map[string]string{}
				for i := range count {
					gone[old[(first+i)%len(old)]] = removed
				}
				change(t, dir, gone)
				if _, _, err := (&faulty{}).convert(dir); err != nil {
					t.Fatal(err)
				}
				sameTree(t, fmt.Sprintf("without %v", keys(gone)), asConverted(t, dir), want)
			}
		})
	}
}

func TestASecondComputerHasNoCopyYet(t *testing.T) {
	files := syncedFolder()
	want := convertedFrom(t, files)
	_, old := afterPutting(t, files)
	for _, gone := range old {
		t.Run(gone, func(t *testing.T) {
			t.Parallel()
			dir, _ := afterPutting(t, files)
			if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(firstCopy))); err != nil {
				t.Fatal(err)
			}
			change(t, dir, map[string]string{gone: removed, "games/new.toml": gameElite})
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, "without it", asConverted(t, dir), changed(want, map[string]string{"profiles/new.toml": gameElite}))
		})
	}
}

func TestASecondComputerWithHalfOfTheDefaultSettings(t *testing.T) {
	withoutWaiting(t)
	files := together(syncedFolder(), keyboardSet("defaults/", "old"), map[string]string{"defaults/rest": "asis\n"})
	for name, record := range map[string]func(string) string{
		"with the record": func(s string) string { return s }, "without it": func(string) string { return removed }, "damaged": func(s string) string { return s[:len(s)/2] },
	} {
		dir, _ := afterPutting(t, files)
		changeRecord(t, dir, record)
		change(t, dir, map[string]string{
			"defaults/names.bin": removed, "devices/kb7/defaults/p0-types.bin": removed, "devices/kb7/defaults/defaults.toml": removed,
			"defaults/p0-types.bin": removed, firstCopy + "/defaults/names.bin": removed, firstCopy + "/defaults/p0-types.bin": removed,
		})
		log, _, err := (&faulty{}).convert(dir)
		if err != nil {
			t.Fatal(err)
		}
		now := asConverted(t, dir)
		if now["defaults/defaults.toml"] != "old" || now["devices/kb7/defaults/names.bin"] != "old" || now["devices/kb7/defaults/defaults.toml"] != "" {
			t.Errorf("%s: %v", name, keys(now))
		}
		if now["defaults/rest"] != "" || now["devices/kb7/defaults/rest"] != "asis\n" {
			t.Errorf("%s: the rest marker did not move", name)
		}
		if !slices.ContainsFunc(log, func(line string) bool { return strings.Contains(line, "default settings in defaults stay") }) {
			t.Errorf("%s: log %q", name, log)
		}
		change(t, dir, map[string]string{"devices/kb7/defaults/p0-types.bin": "old", "devices/kb7/defaults/defaults.toml": "old"})
		if _, _, err := (&faulty{}).convert(dir); err != nil {
			t.Fatal(err)
		}
		sameTree(t, name+", when the rest came", asConverted(t, dir), convertedFrom(t, files))
	}
}

func TestWithoutARecordNothingGoesWrong(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	want := convertedFrom(t, files)
	calls, _ := reference(t, files)
	for name, record := range map[string]func(string) string{
		"missing":   func(string) string { return removed },
		"cut short": func(s string) string { return s[:strings.LastIndex(s, "[[file]]")] },
		"changed":   func(s string) string { return strings.Replace(s, "a-2.png", "a.png", 1) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for i := len(calls) - len(name)%2; i > 0; i -= 2 {
				at := fmt.Sprintf("stopped at %d %s", i, calls[i-1].path)
				dir := folder(t, files)
				if _, stop, _ := (&faulty{at: i, kind: "before", crash: true}).convert(dir); !stop {
					t.Fatal("it did not stop")
				}
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(conversionStarted))); err != nil {
					continue
				}
				changeRecord(t, dir, record)
				if _, _, err := (&faulty{}).convert(dir); err != nil {
					t.Fatal(err)
				}
				now, _ := treeOf(t, dir)
				if _, ok := now[conversionStarted]; ok {
					t.Errorf("%s: the record is still there", at)
				}
				sameTree(t, at, asConverted(t, dir), want)
			}
		})
	}
}

func TestARecordOfAnotherFolder(t *testing.T) {
	withoutWaiting(t)
	from, _ := afterPutting(t, syncedFolder())
	record, err := os.ReadFile(filepath.Join(from, filepath.FromSlash(conversionStarted)))
	if err != nil {
		t.Fatal(err)
	}
	files := mixedFolder(nil)
	dir := folder(t, changed(files, map[string]string{conversionStarted: string(record)}))
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", asConverted(t, dir), convertedFrom(t, files))
}

func TestAPutFileChangedSinceStays(t *testing.T) {
	withoutWaiting(t)
	files := changed(syncedFolder(), map[string]string{"games/settings.toml": "name = \"Settings\"\n", "profiles/settings.toml": "default = \"games/sc.toml\"\n"})
	calls, _ := reference(t, files)
	for k, rel := range []string{"profiles/sc.toml", "profiles/settings.toml", "media/pictures/a-2.png", "devices/g703/defaults/sector-0001.bin"} {
		t.Run(rel, func(t *testing.T) {
			t.Parallel()
			some := 0
			for i := len(calls) - k; i > 0; i -= 3 {
				dir := folder(t, files)
				if _, stop, _ := (&faulty{at: i, kind: "after", crash: true}).convert(dir); !stop {
					t.Fatal("it did not stop")
				}
				now, _ := treeOf(t, dir)
				if _, ok := now[conversionStarted]; !ok || now[rel] == "" || now[rel] == files[rel] {
					continue
				}
				some++
				mine := now[rel] + "# mine\n"
				change(t, dir, map[string]string{rel: mine})
				if i%2 == 0 {
					change(t, dir, map[string]string{"games/sc.toml": gameSC + "# later\n"})
				}
				if _, _, err := (&faulty{}).convert(dir); err != nil {
					t.Fatal(err)
				}
				if now, _ := treeOf(t, dir); now[rel] != mine {
					t.Errorf("stopped at %d: %s = %q", i, rel, now[rel])
				}
			}
			if some < 4 {
				t.Errorf("only %d stops", some)
			}
		})
	}
}

func TestStartingOverLeavesNoFolderBehind(t *testing.T) {
	files := map[string]string{
		"profiles/desktop.toml": gameDesktop, "profiles/more.toml": strings.Replace(gameElite, "Elite", "More", 1),
		"settings.toml": "profile = 4\n" + kb7Button, "kb7/profiles/sc.toml": kb7Button,
	}
	with := map[string]string{"kb7/profiles/sc.toml": "x ="}
	want := convertedFrom(t, changed(files, with))
	if want[movedLayout] == "" {
		t.Fatalf("no %s: %v", movedLayout, keys(want))
	}
	calls, _ := reference(t, files)
	for i, c := range calls {
		if c.path == conversionStarted && i > 6 {
			break
		}
		for _, kind := range kindsOf(c.op) {
			dir := folder(t, files)
			(&faulty{at: i + 1, kind: kind, crash: true}).convert(dir)
			change(t, dir, with)
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, fmt.Sprintf("stopped at %d %s", i+1, kind), asConverted(t, dir), want)
			now, _ := treeOf(t, dir)
			for rel := range now {
				if tempName.MatchString(path.Base(rel)) && !strings.HasPrefix(rel, "backup/") {
					t.Errorf("stopped at %d %s: %s is there", i+1, kind, rel)
				}
			}
		}
	}
}

func TestAnotherSetOfDefaultSettingsAfterAStop(t *testing.T) {
	withoutWaiting(t)
	files := together(keyboardSet("defaults/", "one"), keyboardSet("kb7/defaults/", "two"), map[string]string{
		"devices/kb7/defaults/names.bin": "new", "devices/kb7/defaults/extra.bin": "new",
	})
	with := map[string]string{"defaults/names.bin": "later"}
	for name, files := range map[string]map[string]string{"nothing else": files, "a game profile": changed(files, map[string]string{"games/sc.toml": gameSC})} {
		want := convertedFrom(t, changed(files, with))
		last := lastPut(t, files)
		for n := len(name) % 3; n < last; n += 3 {
			t.Run(fmt.Sprintf("%s, stopped at %d", name, n+1), func(t *testing.T) {
				t.Parallel()
				dir := stoppedAt(t, files, n+1)
				change(t, dir, with)
				if _, _, err := (&faulty{}).convert(dir); err != nil {
					t.Fatal(err)
				}
				sameTree(t, "the next run", asConverted(t, dir), want)
			})
		}
	}
}

func finishedFolder() map[string]string {
	return map[string]string{
		"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC, "games/elite.toml": gameElite,
		"kb7/profiles/sc.toml": kb7Button, "pictures/a.png": "2", "displaypad/b.png": "3",
	}
}

func TestARecordThatStayedBringsNothingBack(t *testing.T) {
	withoutWaiting(t)
	other := strings.NewReplacer("SC", "New", "sc.exe", "new.exe").Replace(gameSC)
	for name, with := range map[string]map[string]string{
		"a deleted game profile": {"profiles/sc.toml": removed, "devices/kb7/profiles/sc.toml": removed},
		"its KB7 profile used by a new one": {
			"profiles/sc.toml": removed, "devices/kb7/profiles/sc.toml": removed, "profiles/new.toml": other,
		},
		"a deleted picture": {"media/pictures/a.png": removed},
		"an edited file":    {"profiles/sc.toml": gameSC + "# later\n"},
		"all of it": {
			"profiles/sc.toml": removed, "devices/kb7/profiles/sc.toml": removed, "profiles/new.toml": other,
			"media/pictures/a.png": removed, "profiles/elite.toml": gameElite + "# later\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, finishedFolder())
			record := filepath.Join(dir, filepath.FromSlash(conversionStarted))
			for range 2 {
				if _, _, err := (&faulty{stuck: record}).convert(dir); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(record); err != nil {
					t.Fatal(err)
				}
			}
			change(t, dir, with)
			want, _ := treeOf(t, dir)
			for _, stuck := range []string{record, ""} {
				if _, _, err := (&faulty{stuck: stuck}).convert(dir); err != nil {
					t.Fatal(err)
				}
				if stuck == "" {
					delete(want, conversionStarted)
				}
				now, _ := treeOf(t, dir)
				sameTree(t, fmt.Sprintf("the next start, %q in use", stuck), now, want)
				loads(t, dir)
			}
		})
	}
}

func TestAnOldFileAddedBesideARecordThatStayed(t *testing.T) {
	withoutWaiting(t)
	dir := folder(t, finishedFolder())
	record := filepath.Join(dir, filepath.FromSlash(conversionStarted))
	if _, _, err := (&faulty{stuck: record}).convert(dir); err != nil {
		t.Fatal(err)
	}
	change(t, dir, map[string]string{"profiles/sc.toml": removed, "devices/kb7/profiles/sc.toml": removed})
	want := changed(asConverted(t, dir), map[string]string{"profiles/new.toml": gameSC, conversionStarted: removed})
	change(t, dir, map[string]string{"games/new.toml": gameSC})
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", asConverted(t, dir), want)
}

func TestDeletionsArriveBeforeTheNewFiles(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	want := convertedFrom(t, files)
	calls, _ := reference(t, files)
	first := slices.IndexFunc(calls, func(c call) bool { _, isOld := files[c.path]; return c.op == "remove" && isOld })
	before, _ := treeOf(t, stoppedAt(t, files, first+1))
	gone := map[string]string{}
	for rel := range files {
		gone[rel] = removed
	}
	news := slices.Sorted(maps.Keys(want))
	for n, rel := range news {
		for _, count := range []int{1, 1 + n, len(news)} {
			late := append(slices.Clone(news[n:]), news[:n]...)[:count]
			missing := map[string]string{}
			for _, rel := range late {
				missing[rel] = removed
			}
			dir := folder(t, changed(before, together(gone, missing)))
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			what := fmt.Sprintf("%d files from %s are late", count, rel)
			now, _ := treeOf(t, dir)
			sameTree(t, what, now, changed(before, together(gone, missing, map[string]string{conversionStarted: removed})))
			arrive(t, dir, late, want)
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, what+", when they came", asConverted(t, dir), want)
		}
	}
}
