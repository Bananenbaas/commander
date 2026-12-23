// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const conversionStarted = "backup/changed/conversion-started.toml"

func lastPut(t *testing.T, files map[string]string) int {
	t.Helper()
	calls, _ := reference(t, files)
	last := 0
	for i, c := range calls {
		if c.op == "rename" {
			last = i + 1
		}
	}
	return last
}

func stoppedAt(t *testing.T, files map[string]string, n int) string {
	t.Helper()
	dir := folder(t, files)
	if _, stop, err := (&faulty{at: n, kind: "before", crash: true}).convert(dir); !stop {
		t.Fatalf("it did not stop at %d: %v", n, err)
	}
	return dir
}

func change(t *testing.T, dir string, with map[string]string) {
	t.Helper()
	for rel, data := range with {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if data == removed {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, p, []byte(data))
	}
}

type changedFolder struct {
	files   map[string]string
	changes map[string]map[string]string
}

func changedFolders(t *testing.T) map[string]changedFolder {
	t.Helper()
	files := fewerFiles(realOldFiles(t, map[string]string{"defaults/rest": "asis\n"}))
	noMouse := map[string]string{}
	for rel := range files {
		if strings.HasPrefix(rel, "g703/") {
			noMouse[rel] = removed
		}
	}
	whole := changedFolder{files, map[string]map[string]string{
		"an edited game profile": {"games/sc.toml": files["games/sc.toml"] + "# later\r\n"},
		"a deleted game profile": {"games/starcitizen.toml": removed, "displaypad/starcitizen.toml": removed},
		"a new game profile":     {"games/new.toml": "name = \"New\"\nprogram = \"new.exe\"\norder = 4\n[devices]\nkb7 = 3\n"},
		"other default settings": {"defaults/defaults.toml": files["defaults/defaults.toml"] + "# later\n", "defaults/names.bin": "later"},
		"no rest marker":         {"defaults/rest": removed},
		"another picture":        {"displaypad/icons/x.png": files["pictures/jy12.png"]},
		"no mouse":               noMouse,
	}}
	settings := changedFolder{settingsFolder(), map[string]map[string]string{}}
	for rel, data := range settings.files {
		settings.changes["edited "+rel] = map[string]string{rel: data + "# later\n"}
		settings.changes["deleted "+rel] = map[string]string{rel: removed}
	}
	return map[string]changedFolder{"real": whole, "settings": settings}
}

func TestAnOldFolderChangedAfterAStop(t *testing.T) {
	withoutWaiting(t)
	for name, v := range changedFolders(t) {
		last := lastPut(t, v.files)
		for what, with := range v.changes {
			t.Run(name+", "+what, func(t *testing.T) {
				t.Parallel()
				want := convertedFrom(t, changed(v.files, with))
				for n := last - len(what)%3; n > 0 && !t.Failed(); n -= 3 {
					dir := stoppedAt(t, v.files, n)
					change(t, dir, with)
					if _, _, err := (&faulty{}).convert(dir); err != nil {
						t.Fatal(err)
					}
					sameTree(t, fmt.Sprintf("stopped at %d", n), asConverted(t, dir), want)
				}
			})
		}
	}
}

func TestStartingOverIsStopped(t *testing.T) {
	withoutWaiting(t)
	for name, v := range changedFolders(t) {
		last := lastPut(t, v.files)
		for what, with := range v.changes {
			t.Run(name+", "+what, func(t *testing.T) {
				t.Parallel()
				files := changed(v.files, with)
				want := convertedFrom(t, files)
				dir := stoppedAt(t, v.files, last)
				change(t, dir, with)
				second := &faulty{}
				if _, _, err := second.convert(dir); err != nil {
					t.Fatal(err)
				}
				for m := 1 + len(what)%7; m <= len(second.calls) && !t.Failed(); m += 7 {
					f := &faulty{at: m, kind: []string{"before", "after"}[m%2], crash: m%3 != 0}
					at := fmt.Sprintf("stopped again at %d %s, crash %v", m, f.kind, f.crash)
					dir := stoppedAt(t, v.files, last)
					change(t, dir, with)
					f.convert(dir)
					now, _ := treeOf(t, dir)
					for rel, data := range files {
						if now[rel] != data && now[firstCopy+"/"+rel] != data && now[firstCopy+"-2/"+rel] != data {
							t.Errorf("%s: %s is neither in its old place nor in a copy", at, rel)
						}
					}
					if _, _, err := (&faulty{}).convert(dir); err != nil {
						t.Fatalf("%s: %v", at, err)
					}
					sameTree(t, at, asConverted(t, dir), want)
				}
			})
		}
	}
}

func TestAStopOnAnotherComputer(t *testing.T) {
	files := map[string]string{"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC, "games/elite.toml": gameElite}
	dir := stoppedAt(t, files, lastPut(t, files))
	p := filepath.Join(dir, filepath.FromSlash(conversionStarted))
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`(?m)^computer = ".*"`)
	if !name.Match(data) {
		t.Fatalf("no computer in %s", data)
	}
	mustWrite(t, p, name.ReplaceAll(data, []byte(`computer = "another one"`)))
	change(t, dir, map[string]string{"games/elite.toml": removed, "games/sc.toml": gameSC + "# later\n"})
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", asConverted(t, dir), map[string]string{
		"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": gameSC + "# later\n", "profiles/elite.toml": gameElite,
	})
}

func TestNoOldFilesLeftAfterAStop(t *testing.T) {
	files := map[string]string{"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC}
	dir := stoppedAt(t, files, lastPut(t, files))
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(conversionStarted))); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "games")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "tree", asConverted(t, dir), map[string]string{"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": gameSC})
	again := &faulty{}
	if _, _, err := again.convert(dir); err != nil || len(again.calls) != 0 {
		t.Errorf("the next run: %v, calls %v", err, again.calls)
	}
}

func TestARecordOfAStopThatIsNotUsable(t *testing.T) {
	files := map[string]string{"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC}
	for _, text := range []string{
		"copy =",
		"copy = \"" + firstCopy + "\"\n[[file]]\nfrom = \"games/sc.toml\"\nto = \"/sc.toml\"\n",
		"copy = \"plugins\"\n",
	} {
		dir := folder(t, changed(files, map[string]string{conversionStarted: text}))
		log, _, err := (&faulty{}).convert(dir)
		if err != nil || !slices.ContainsFunc(log, func(line string) bool {
			return strings.HasPrefix(line, "configuration folder: "+conversionStarted+" is not used: ")
		}) {
			t.Errorf("error %v, log %q", err, log)
		}
		sameTree(t, "tree", asConverted(t, dir), map[string]string{"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": gameSC})
	}
}
