// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Bananenbaas/commander/screen/internal/supervisor"
)

func TestErrorBoxTextWhenTheConversionFails(t *testing.T) {
	withBoxLog(t, true)
	const lead = "Commander can't start."
	text := func(dir string) string {
		err := supervisor.Convert(dir, t.Logf)
		if err == nil {
			t.Fatal("the folder was converted")
		}
		return errorBoxText(lead, fmt.Errorf("converting the configuration folder: %w", err))
	}
	files := map[string]string{"games/desktop.toml": "name = \"Desktop\"\n[devices]\nkb7 = 0\n", "symbols/gear.png": "x"}
	for rel := range files {
		dir := t.TempDir()
		writeTree(t, dir, files)
		before := readTree(t, dir)
		path := filepath.Join(dir, filepath.FromSlash(rel))
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := text(dir)
		windows.CloseHandle(h)
		if want := lead + " Another program is using " + path + ". Close that program, then try again."; got != want {
			t.Errorf("%q, want %q", got, want)
		}
		if after := readTree(t, dir); !reflect.DeepEqual(after, before) {
			t.Errorf("the folder holds %v, want %v", after, before)
		}
	}
}
