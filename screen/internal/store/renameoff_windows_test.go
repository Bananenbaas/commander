// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestARenameLeavesAFileOfADeviceThatIsOffAloneWhenItCantBeRead(t *testing.T) {
	const held = "devices/displaypad/profiles/elite.toml"
	dir := namingFolder(t, nil)
	name, err := windows.UTF16PtrFromString(filepath.Join(dir, filepath.FromSlash(held)))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := renamedWith(t, dir, GameEdit{NoLayout: true, NoPad: true})
	windows.CloseHandle(h)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.LeftAlone) != 1 || !strings.Contains(filepath.ToSlash(res.LeftAlone[0].Error()), held) {
		t.Errorf("left alone = %v", res.LeftAlone)
	}
	if left := namesOld(snapshot(t, dir)); !reflect.DeepEqual(left, []string{held}) {
		t.Errorf("these files still have the old name: %v", left)
	}
}
