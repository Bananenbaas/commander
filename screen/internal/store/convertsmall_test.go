// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTwoSetsOfDefaultSettings(t *testing.T) {
	withoutWaiting(t)
	one := together(keyboardSet("defaults/", "one"), map[string]string{"defaults/screen.bin": "one", "defaults/rest": "asis\n"})
	two := together(keyboardSet("kb7/defaults/", "two"), map[string]string{"kb7/defaults/extra.bin": "two"})
	part := changed(one, map[string]string{"defaults/defaults.toml": removed})
	both := changed(one, two)
	moved := func(files map[string]string) map[string]string {
		out := map[string]string{"devices/kb7/defaults/rest": "asis\n"}
		for rel, data := range files {
			out["devices/kb7/defaults/"+filepath.Base(rel)] = data
		}
		return out
	}
	notUsed := func(from, used string) string {
		return "configuration folder: the default settings in " + from + " are not used, the ones in " + used + " are; they are in " + firstCopy
	}
	for name, v := range map[string]struct {
		files, want map[string]string
		log         string
	}{
		"both whole": {both, moved(one), notUsed("kb7/defaults", "defaults")},
		"only the second whole": {together(part, two), together(moved(two), changed(part, map[string]string{"defaults/rest": removed})),
			"configuration folder: the default settings in defaults stay where they are, because they are not complete"},
		"the second is in place": {changed(both, map[string]string{"devices/kb7/defaults/defaults.toml": "two", "devices/kb7/defaults/names.bin": "two"}), moved(two), notUsed("defaults", "kb7/defaults")},
	} {
		t.Run(name, func(t *testing.T) {
			o := convertAll(t, v.files)
			sameTree(t, "tree", o.tree, v.want)
			if o.log != v.log {
				t.Errorf("log:\n%s\nwant:\n%s", o.log, v.log)
			}
		})
	}
	calls, want := reference(t, both)
	for i, c := range calls {
		t.Run(fmt.Sprintf("stopped at %d %s", i+1, c.path), func(t *testing.T) {
			t.Parallel()
			dir := folder(t, both)
			(&faulty{at: i + 1, kind: kindsOf(c.op)[i%2], crash: true}).convert(dir)
			nothingLost(t, "stopped", dir, both)
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, "the next run", finishedTree(t, dir), want)
		})
	}
}

func TestAFileThatStillNamesARenamedPicture(t *testing.T) {
	files := map[string]string{"games/desktop.toml": gameDesktop, "displaypad/a.png": "red", "pictures/a.png": "blue", "symbols/s.png": "s"}
	button := "[[button]]\nposition = 0\naction = [\"A\"]\nsymbol = \"symbols/s.png\"\n"
	for name, text := range map[string]string{
		"a title that looks like a path": button + "picture = \"displaypad/a.png\"\ntitle = \"my picture = 'displaypad/a.png'\"\n",
		"a quoted key":                   button + "\"picture\" = \"displaypad/a.png\"\n",
		"three quotes":                   button + "picture = \"\"\"displaypad/a.png\"\"\"\n",
		"it does not load":               button + "picture = \"displaypad/a.png\"\nx =\n",
	} {
		o := convertAll(t, changed(files, map[string]string{"displaypad/desktop.toml": text}))
		if got := o.tree["devices/displaypad/profiles/desktop.toml"]; got != text {
			t.Errorf("%s: %q", name, got)
		}
		if want := "configuration folder: displaypad/desktop.toml is not rewritten and still names displaypad/a.png, which is media/pictures/a-2.png now"; o.log != want {
			t.Errorf("%s: log %q", name, o.log)
		}
	}
	text := "\"lock_picture\" = \"displaypad/a.png\"\n" + padButton
	o := convertAll(t, changed(files, map[string]string{"displaypad/settings.toml": text}))
	if got := o.tree["devices/displaypad/settings.toml"]; !strings.Contains(got, "lock_picture = \"media/pictures/a-2.png\"") || o.log != "" {
		t.Errorf("settings with buttons: %q, log %q", got, o.log)
	}
}

func TestTheNewPlaceIsALinkToTheOldOne(t *testing.T) {
	withoutWaiting(t)
	files := map[string]string{
		"games/desktop.toml": gameDesktop, "games/sc.toml": gameSC, "kb7/profiles/sc.toml": kb7Button,
		"defaults/defaults.toml": "old", "defaults/names.bin": "old", "defaults/rest": "asis\n",
		"displaypad/desktop.toml": "[[button]]\nposition = 0\npicture = \"displaypad/a.png\"\naction = [\"A\"]\n",
		"displaypad/a.png":        "1", "pictures/a.png": "2",
	}
	setup := func() string {
		dir := folder(t, files)
		for at, to := range map[string]string{"profiles": "games", "devices/kb7/defaults": "defaults", "devices/displaypad/profiles": "displaypad"} {
			p := filepath.Join(dir, filepath.FromSlash(at))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			linkFolder(t, filepath.Join(dir, to), p)
		}
		return dir
	}
	want := map[string]string{"devices/kb7/profiles/sc.toml": kb7Button, "media/pictures/a.png": "2", "media/pictures/a-2.png": "1"}
	for rel, data := range files {
		if !strings.HasSuffix(rel, ".png") && !strings.HasPrefix(rel, "kb7/") {
			want[rel] = data
		}
	}
	lines := []string{
		"configuration folder: defaults stays where it is, because devices/kb7/defaults is a link to it",
		"configuration folder: displaypad stays where it is, because devices/displaypad/profiles is a link to it",
		"configuration folder: games stays where it is, because profiles is a link to it",
		"configuration folder: displaypad/desktop.toml is not rewritten and still names displaypad/a.png, which is media/pictures/a-2.png now",
	}
	dir := setup()
	f := &faulty{}
	log, _, err := f.convert(dir)
	if err != nil {
		t.Fatal(err)
	}
	sameTree(t, "converted", asConverted(t, dir), want)
	if len(log) != len(lines)+1 || !slices.Equal(log[:len(lines)], lines) {
		t.Errorf("log:\n%s", strings.Join(log, "\n"))
	}
	again := &faulty{}
	if _, _, err := again.convert(dir); err != nil || len(again.calls) != 0 {
		t.Errorf("the next run: %v, calls %v", err, again.calls)
	}
	for n := range f.calls {
		t.Run(fmt.Sprintf("stopped at %d", n+1), func(t *testing.T) {
			t.Parallel()
			dir := setup()
			(&faulty{at: n + 1, kind: "after", crash: true}).convert(dir)
			if _, _, err := (&faulty{}).convert(dir); err != nil {
				t.Fatal(err)
			}
			sameTree(t, "tree", asConverted(t, dir), want)
		})
	}
}
