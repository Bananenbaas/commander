// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
)

func (b *startBench) updateByBeta2(t *testing.T, steps int) (isOver bool) {
	t.Helper()
	newFile, oldFile := b.exe+".new", b.exe+".old"
	for i, step := range []func() error{
		func() error { return appdata.SaveUpdateFiles(appdata.UpdateFiles{New: newFile, Old: oldFile}) },
		func() error { return os.WriteFile(newFile, []byte("ne"), 0o755) },
		func() error { return os.WriteFile(newFile, []byte("new"), 0o755) },
		func() error { return os.Rename(b.exe, oldFile) },
		func() error { return os.Rename(newFile, b.exe) },
	} {
		if i == steps {
			return false
		}
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	return true
}

func shownVersion(t *testing.T) string {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	v, _, err := k.GetStringValue("DisplayVersion")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTheFirstUpdateFromBeta2(t *testing.T) {
	const beta2 = "v0.4.0-beta.2"
	for name, c := range map[string]struct {
		dies   bool
		starts []startArgs
		want   string
		beside map[string]string
	}{
		"it comes up": {starts: []startArgs{{updatedFrom: beta2}}, want: "new", beside: map[string]string{}},
		"it comes up at the next start, as the first died before it could note anything": {
			starts: []startArgs{{}}, want: "new", beside: map[string]string{},
		},
		"it dies twice": {dies: true, starts: []startArgs{{updatedFrom: beta2}, {}}, want: "old", beside: map[string]string{".new": "new"}},
	} {
		t.Run(name, func(t *testing.T) {
			var started []string
			was := startProgram
			t.Cleanup(func() { startProgram = was })
			b := newStartBench(t)
			startProgram = starts(func(exe string, args []string) error {
				started = append(started, read(t, exe))
				return nil
			})
			putInstallLocation(t, uninstallKey, filepath.Dir(b.exe))
			if _, err := setAppsListVersion(b.exe, newTag); err != nil {
				t.Fatal(err)
			}
			write(t, b.exe, "old")
			b.updateByBeta2(t, 5)
			b.dies = c.dies
			beCommander(t, newTag, "")
			for _, parsed := range c.starts {
				b.start(t, t.Context(), parsed)
			}
			got := besideExe(t, b.exe)
			if read(t, b.exe) != c.want || len(got) != len(c.beside) || got[".new"] != c.beside[".new"] {
				t.Errorf("commander.exe holds %q, and beside it is %q", read(t, b.exe), got)
			}
			noted, err := appdata.LoadUpdateFiles()
			if err != nil || (noted.New == b.exe+".new") != c.dies || (noted.Old == b.exe+".old") != c.dies {
				t.Errorf("noted %q, %v", noted, err)
			}
			if c.dies != (len(started) == 1 && started[0] == "old") {
				t.Errorf("started %q", started)
			}
			if want := map[bool]string{true: "0.4.0-beta.2", false: "0.6.0"}[c.dies]; shownVersion(t) != want {
				t.Errorf("the apps list shows %q, want %s", shownVersion(t), want)
			}
		})
	}
}

func TestAnUpdateByBeta2BrokenOffAtEveryStep(t *testing.T) {
	for steps := range 5 {
		b := newStartBench(t)
		write(t, b.exe, "old")
		b.updateByBeta2(t, steps)
		if steps == 4 {
			if exists(b.exe) || read(t, b.exe+".old") != "old" || read(t, b.exe+".new") != "new" {
				t.Errorf("between the two renames: %q", besideExe(t, b.exe))
			}
			if err := os.Rename(b.exe+".old", b.exe); err != nil {
				t.Fatal(err)
			}
		}
		beCommander(t, oldTag, "")
		b.start(t, t.Context(), startArgs{})
		if !isOnlyExe(t, b.exe, "old") {
			t.Errorf("after %d steps: %q", steps, besideExe(t, b.exe))
		}
		notNoted(t, savedUpdateFiles)
	}
}
