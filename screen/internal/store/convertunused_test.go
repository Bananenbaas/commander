// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"path/filepath"
	"strings"
	"testing"
)

const earlier = "# earlier\n"

func asConverted(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := finishedTree(t, dir)
	for rel := range tree {
		if strings.HasPrefix(rel, firstCopy) {
			delete(tree, rel)
		}
	}
	return tree
}

func convertedFrom(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	dir := folder(t, files)
	if _, _, err := (&faulty{}).convert(dir); err != nil {
		t.Fatal(err)
	}
	return asConverted(t, dir)
}

func clashFolder() map[string]string {
	return map[string]string{
		"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": gameSC,
		"games/desktop.toml": earlier + gameDesktop, "games/sc.toml": earlier + gameSC,
		"kb7/profiles/desktop.toml": kb7Button, "kb7/profiles/sc.toml": kb7Button,
		"profiles/settings.toml": "default = \"games/sc.toml\"\n",
	}
}

func TestWhatIsNotUsedStaysUnusedAfterAStop(t *testing.T) {
	withoutWaiting(t)
	own := map[string]string{"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": gameSC}
	for name, files := range map[string]map[string]string{
		"clash": clashFolder(),
		"broken game file": {
			"profiles/desktop.toml": gameDesktop, "profiles/sc.toml": gameSC, "games/sc.toml": "name =", "kb7/profiles/sc.toml": kb7Button,
		},
	} {
		t.Run(name, func(t *testing.T) {
			sameTree(t, "not stopped", convertedFrom(t, files), own)
			crashEverywhere(t, files, 3)
		})
	}
}

func TestWhatIsNotUsedIsEditedAfterAStop(t *testing.T) {
	withoutWaiting(t)
	files := clashFolder()
	want := convertedFrom(t, files)
	for _, rel := range []string{"kb7/profiles/desktop.toml", "kb7/profiles/sc.toml", "profiles/settings.toml"} {
		dir := folder(t, files)
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if _, _, err := (&faulty{stuck: p}).convert(dir); err == nil {
			t.Errorf("%s: no error", rel)
		}
		mustWrite(t, p, []byte("# later\n"+files[rel]))
		if _, _, err := (&faulty{}).convert(dir); err != nil {
			t.Error(err)
		}
		sameTree(t, rel, asConverted(t, dir), want)
	}
}
