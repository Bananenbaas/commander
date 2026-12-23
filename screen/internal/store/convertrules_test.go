// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/mouse"
)

func keyboardSet(dir, data string) map[string]string {
	out := map[string]string{dir + "defaults.toml": data, dir + "names.bin": data}
	for p := range defaults.Profiles {
		for _, what := range []string{"buttons", "types", "lights"} {
			out[fmt.Sprintf("%sp%d-%s.bin", dir, p, what)] = data
		}
	}
	return out
}

func mouseSet(dir, name string) map[string]string {
	data := "# " + name + "\nsectors = [1]\n"
	return map[string]string{dir + "defaults.toml": data, dir + "directory.bin": data, dir + "sector-0001.bin": data}
}

func unfinishedMouseSet() map[string]string {
	return map[string]string{
		"devices/g703/defaults/directory.bin": "new", "devices/g703/defaults/sector-0001.bin": "new", "devices/g703/defaults/sector-0002.bin": "new",
	}
}

func afterAStop(files, with map[string]string) map[string]string {
	out := changed(files, with)
	for rel, data := range files {
		if with[rel] == removed && !layout.IsRootLayout(rel) {
			out[rel] = data
		}
	}
	return out
}

func together(sets ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, s := range sets {
		maps.Copy(out, s)
	}
	return out
}

func arrive(t *testing.T, dir string, rels []string, after map[string]string) {
	t.Helper()
	with := map[string]string{}
	for _, rel := range rels {
		if data, ok := after[rel]; ok {
			with[rel] = data
		} else if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			with[rel] = removed
		}
	}
	change(t, dir, with)
}

func TestAnotherComputerFinishesTheConversion(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	want := convertedFrom(t, files)
	calls, _ := reference(t, files)
	last := lastPut(t, files)
	for i, c := range calls {
		_, isOld := files[c.path]
		stop := &faulty{at: i + 1, kind: "after", crash: true}
		if c.op == "remove" && isOld && i%2 == 0 {
			stop = &faulty{stuck: c.path}
		}
		t.Run(fmt.Sprintf("%d %s", i+1, c.path), func(t *testing.T) {
			t.Parallel()
			first := folder(t, files)
			if stop.stuck != "" {
				stop.stuck = filepath.Join(first, filepath.FromSlash(stop.stuck))
			}
			stop.convert(first)
			before, _ := treeOf(t, first)
			if before[conversionStarted] == "" {
				return
			}
			second := folder(t, before)
			if _, _, err := (&faulty{}).convert(second); err != nil {
				t.Fatal(err)
			}
			after, _ := treeOf(t, second)
			var news []string
			for _, rel := range slices.Sorted(maps.Keys(together(before, after))) {
				if before[rel] != after[rel] && rel != conversionStarted {
					news = append(news, rel)
				}
			}
			again := sameAgain(t, first)
			step := 1
			if i+1 < last {
				step = 5
			}
			for n := i % step; n < len(news); n += step {
				for _, count := range []int{1, 1 + (n+i)%len(news)} {
					what := fmt.Sprintf("%d files from %s", count, news[n])
					dir := again()
					order := append(slices.Clone(news[n:]), news[:n]...)
					arrive(t, dir, order[:count], after)
					if _, _, err := (&faulty{}).convert(dir); err != nil {
						t.Fatal(err)
					}
					sameTree(t, what, asConverted(t, dir), want)
					arrive(t, dir, append(order[count:], conversionStarted), after)
					if _, _, err := (&faulty{}).convert(dir); err != nil {
						t.Fatal(err)
					}
					sameTree(t, what+", then the rest", asConverted(t, dir), want)
				}
			}
		})
	}
}

func TestDeletionsArriveOneByOne(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	want := convertedFrom(t, files)
	for _, stuck := range []string{"pictures/a.png", "games/sc.toml"} {
		first := folder(t, files)
		if _, _, err := (&faulty{stuck: filepath.Join(first, filepath.FromSlash(stuck))}).convert(first); err == nil {
			t.Fatal("no error")
		}
		before, _ := treeOf(t, first)
		old := slices.DeleteFunc(keys(files), func(rel string) bool { return before[rel] == "" })
		slices.Sort(old)
		for n := range old {
			dir := folder(t, before)
			for i, rel := range append(slices.Clone(old[n:]), old[:n]...) {
				arrive(t, dir, []string{rel}, nil)
				last := old[(n+len(old)-1)%len(old)]
				if _, _, err := (&faulty{stuck: filepath.Join(dir, filepath.FromSlash(last))}).convert(dir); err == nil && i < len(old)-1 {
					t.Errorf("no error with %s in use", last)
				}
				now, _ := treeOf(t, dir)
				for to, data := range want {
					if now[to] != data {
						t.Errorf("stopped by %s, then without %s: %s = %q", stuck, rel, to, now[to])
					}
				}
			}
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, "at the end", asConverted(t, dir), want)
		}
	}
}

func TestARemovedOldFileIsPutBackByHand(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	want := convertedFrom(t, files)
	calls, _ := reference(t, files)
	for i, c := range calls {
		if _, isOld := files[c.path]; c.op != "remove" || !isOld {
			continue
		}
		for _, back := range calls[:i+1] {
			if _, isOld := files[back.path]; back.op != "remove" || !isOld {
				continue
			}
			dir := folder(t, files)
			(&faulty{at: i + 1, kind: "after", crash: true}).convert(dir)
			change(t, dir, map[string]string{back.path: files[back.path]})
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, fmt.Sprintf("a crash after %s, %s put back", c.path, back.path), asConverted(t, dir), want)
		}
	}
}

func TestADeletedOldFileComesBack(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	want := convertedFrom(t, files)
	last := lastPut(t, files)
	for i, rel := range slices.Sorted(maps.Keys(files)) {
		for n := last - i%3; n > last-len(files); n -= 3 {
			dir := stoppedAt(t, files, n)
			change(t, dir, map[string]string{rel: removed})
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, fmt.Sprintf("stopped at %d, without %s", n, rel), asConverted(t, dir), want)
		}
	}
}

func TestPuttingFailsAfterAnOldFileIsGone(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	want := convertedFrom(t, files)
	last := lastPut(t, files)
	for i, rel := range slices.Sorted(maps.Keys(files)) {
		for _, n := range []int{last - 1, last - 7} {
			dir := stoppedAt(t, files, n)
			change(t, dir, map[string]string{rel: removed})
			before, _ := treeOf(t, dir)
			what := fmt.Sprintf("stopped at %d, without %s", n, rel)
			if _, _, err := (&faulty{at: 1 + i%2, kind: "before"}).convert(dir); err == nil {
				t.Errorf("%s: no error", what)
			}
			nothingLost(t, what, dir, files)
			now, _ := treeOf(t, dir)
			for to, data := range before {
				if want[to] == data && now[to] != data {
					t.Errorf("%s: %s is gone", what, to)
				}
			}
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, what+", the next run", asConverted(t, dir), want)
		}
	}
}

func TestPuttingFailsWhileOldFilesAreRemoved(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	want := convertedFrom(t, files)
	for i, rel := range slices.Sorted(maps.Keys(want)) {
		for _, stuck := range []string{"pictures/a.png", "g703/defaults/sector-0001.bin", "games/sc.toml"} {
			dir := folder(t, files)
			if _, _, err := (&faulty{stuck: filepath.Join(dir, filepath.FromSlash(stuck))}).convert(dir); err == nil {
				t.Fatal("no error")
			}
			change(t, dir, map[string]string{rel: removed})
			before, _ := treeOf(t, dir)
			what := fmt.Sprintf("stopped by %s, without %s", stuck, rel)
			if _, crashed, err := (&faulty{at: 1 + i%2, kind: "before", crash: i%3 == 0}).convert(dir); !crashed && err == nil {
				t.Errorf("%s: no error", what)
			}
			nothingLost(t, what, dir, files)
			now, _ := treeOf(t, dir)
			for to, data := range before {
				if want[to] == data && now[to] != data {
					t.Errorf("%s: %s is gone", what, to)
				}
			}
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, what, asConverted(t, dir), want)
		}
	}
}

func TestAPartOfTheDefaultSettingsArrivesLater(t *testing.T) {
	withoutWaiting(t)
	files := changed(oldDefaults(t), map[string]string{"games/desktop.toml": gameDesktop, "defaults/screen.bin": "screen", "defaults/rest": "asis\n"})
	want := convertedFrom(t, files)
	for late := range files {
		dir := filepath.ToSlash(filepath.Dir(late))
		if !strings.HasPrefix(late, "defaults/") && !strings.HasPrefix(late, "g703/") || late == "defaults/rest" || late == "defaults/screen.bin" {
			continue
		}
		t.Run(late, func(t *testing.T) {
			t.Parallel()
			config := folder(t, changed(files, map[string]string{late: removed}))
			for range 2 {
				log, _, err := (&faulty{}).convert(config)
				if err != nil {
					t.Fatal(err)
				}
				now := asConverted(t, config)
				for rel, data := range files {
					if name, ok := strings.CutPrefix(rel, dir+"/"); ok && !strings.Contains(name, "/") && name != "rest" {
						to, _ := newPlace(rel, nil)
						if rel != late && now[rel] != data || now[to] != "" {
							t.Errorf("%s: %q in the old place, %q in the new one", rel, now[rel], now[to])
						}
					}
				}
				line := "configuration folder: the default settings in " + dir + " stay where they are, because they are not complete"
				if old, err := IsOldFolder(config, nil); err != nil || old && !slices.Contains(log, line) {
					t.Errorf("IsOldFolder = %v, %v, log %q", old, err, log)
				}
				if now["devices/kb7/defaults/rest"] != "asis\n" || now["defaults/rest"] != "" {
					t.Error("the rest marker did not move")
				}
			}
			change(t, config, map[string]string{late: files[late]})
			if _, _, err := (&faulty{}).convert(config); err != nil {
				t.Fatal(err)
			}
			tree := finishedTree(t, config)
			for rel := range tree {
				if strings.HasPrefix(rel, firstCopy) {
					delete(tree, rel)
				}
			}
			sameTree(t, "when it came", tree, want)
			if err := os.Remove(filepath.Join(config, "devices", "kb7", "defaults", "screen.bin")); err != nil {
				t.Fatal(err)
			}
			if _, _, err := defaults.Load(config); err != nil {
				t.Error(err)
			}
			if _, _, err := mouse.LoadDefaults(config); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestTheNewPlaceHasAFileTheOldSetLacks(t *testing.T) {
	files := together(keyboardSet("defaults/", "old"), map[string]string{"games/sc.toml": gameSC, "devices/kb7/defaults/screen.bin": "old"})
	dir := folder(t, files)
	log, _, err := (&faulty{}).convert(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", asConverted(t, dir), changed(files, map[string]string{"games/sc.toml": removed, "profiles/sc.toml": gameSC}))
	line := "configuration folder: the default settings in defaults stay where they are, because devices/kb7/defaults has another part of them"
	if !slices.Contains(log, line) {
		t.Errorf("log %q", log)
	}
	change(t, dir, map[string]string{"defaults/screen.bin": "old"})
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "when it came", asConverted(t, dir), together(keyboardSet("devices/kb7/defaults/", "old"), map[string]string{"profiles/sc.toml": gameSC, "devices/kb7/defaults/screen.bin": "old"}))
}

func TestDefaultSettingsReplacedAfterAStopAreNotMixed(t *testing.T) {
	withoutWaiting(t)
	files := together(syncedFolder(), keyboardSet("defaults/", "old"), map[string]string{"defaults/screen.bin": "old"})
	whole := convertedFrom(t, files)
	for name, set := range map[string]map[string]string{
		"without the screen": keyboardSet("defaults/", "later"),
		"in part":            changed(keyboardSet("defaults/", "later"), map[string]string{"defaults/names.bin": removed}),
	} {
		dir := folder(t, files)
		if _, _, err := (&faulty{stuck: filepath.Join(dir, "games", "sc.toml")}).convert(dir); err == nil {
			t.Fatal("no error")
		}
		change(t, dir, set)
		for range 2 {
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			now, _ := treeOf(t, dir)
			for rel, data := range whole {
				if now[rel] != data {
					t.Errorf("%s: %s = %q", name, rel, now[rel])
				}
			}
			for rel, data := range set {
				if now[rel] != data && now[firstCopy+"/"+rel] != data && now[firstCopy+"-2/"+rel] != data && now[firstCopy+"-3/"+rel] != data {
					t.Errorf("%s: %s is lost", name, rel)
				}
			}
		}
	}
}

func TestADamagedCopyIsNotPutBack(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	for _, rel := range []string{"games/desktop.toml", "g703/defaults/directory.bin", "displaypad/a.png"} {
		dir := folder(t, files)
		if _, _, err := (&faulty{stuck: filepath.Join(dir, "games", "sc.toml")}).convert(dir); err == nil {
			t.Fatal("no error")
		}
		with := map[string]string{firstCopy + "/" + rel: "damaged", "games/sc.toml": gameSC + "# later\n"}
		if now, _ := treeOf(t, dir); now[rel] != "" {
			with[rel] = removed
		}
		change(t, dir, with)
		if _, _, err := (&faulty{}).convert(dir); err != nil {
			t.Fatal(err)
		}
		sameTree(t, rel, asConverted(t, dir), convertedFrom(t, changed(files, map[string]string{"games/sc.toml": with["games/sc.toml"]})))
	}
}

func TestANewOldFileWhenAllOthersAreGone(t *testing.T) {
	withoutWaiting(t)
	files := syncedFolder()
	with := map[string]string{"games/elite.toml": gameElite}
	want := convertedFrom(t, changed(files, with))
	calls, _ := reference(t, files)
	last := lastPut(t, files)
	for i, c := range calls {
		if i < last || files[c.path] != "" && files[calls[i+1].path] != "" {
			continue
		}
		dir := folder(t, files)
		(&faulty{at: i + 1, kind: "after", crash: true}).convert(dir)
		change(t, dir, with)
		if _, _, err := (&faulty{}).convert(dir); err != nil {
			t.Fatal(err)
		}
		sameTree(t, fmt.Sprintf("stopped at %d %s", i+1, c.path), asConverted(t, dir), want)
	}
}

func TestADefaultChosenAfterAStopBesideAGameCalledSettings(t *testing.T) {
	withoutWaiting(t)
	files := changed(settingsFolder(), map[string]string{"profiles/settings.toml": removed})
	with := map[string]string{"profiles/settings.toml": "default = \"games/desktop.toml\"\n"}
	want := convertedFrom(t, changed(files, with))
	calls, _ := reference(t, files)
	for i, c := range calls {
		dir := folder(t, files)
		(&faulty{at: i + 1, kind: "after", crash: true}).convert(dir)
		if old, err := IsOldFolder(dir, nil); err != nil || !old {
			break
		}
		change(t, dir, with)
		if _, _, err := (&faulty{}).convert(dir); err != nil {
			t.Fatal(err)
		}
		sameTree(t, fmt.Sprintf("stopped at %d %s", i+1, c.path), asConverted(t, dir), want)
	}
}

func TestADeletedRootLayoutStaysAway(t *testing.T) {
	files := settingsFolder()
	with := map[string]string{"sc.toml": removed, "games/desktop.toml": gameDesktop + "# later\n"}
	want := convertedFrom(t, changed(files, with))
	dir := stoppedAt(t, files, lastPut(t, files))
	change(t, dir, with)
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", asConverted(t, dir), want)
}

func TestDefaultSettingsThatStayedAreNotNew(t *testing.T) {
	files := changed(syncedFolder(), map[string]string{"g703/defaults/defaults.toml": removed})
	want := convertedFrom(t, files)
	dir := stoppedAt(t, files, lastPut(t, files))
	log, _, err := (&faulty{}).convert(dir)
	if err != nil || strings.Contains(strings.Join(log, "\n"), "starts over") {
		t.Errorf("error %v, log %q", err, log)
	}
	sameTree(t, "tree", asConverted(t, dir), want)
}

func TestAPutDefaultSettingChangedSinceStays(t *testing.T) {
	files := syncedFolder()
	calls, _ := reference(t, files)
	const rel = "devices/g703/defaults/sector-0001.bin"
	at := slices.IndexFunc(calls, func(c call) bool { return c.path == rel })
	dir := stoppedAt(t, files, at+2)
	later := gameSC + "# later\n"
	change(t, dir, map[string]string{rel: "mine", "games/sc.toml": later})
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	now := asConverted(t, dir)
	if now[rel] != "mine" || now["devices/g703/defaults/defaults.toml"] != "" || now["profiles/sc.toml"] != later {
		t.Errorf("%v, %s = %q", keys(now), rel, now[rel])
	}
	for name, data := range mouseSet("g703/defaults/", "old") {
		if now[name] != data {
			t.Errorf("%s = %q", name, now[name])
		}
	}
}
