// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func keepOpen(t *testing.T, path string) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.CloseHandle(h) })
}

func TestSaveWhileAnotherProgramHasTheFileOpen(t *testing.T) {
	type side struct {
		service func(*testing.T) *Service
		args    string
	}
	kb7 := side{func(t *testing.T) *Service { s, _, _ := buttonDeps(t); return s }, `"device":"kb7","profile":0`}
	pad := side{func(t *testing.T) *Service {
		s, _ := padService(t)
		const args = `"device":"displaypad","profile":"profiles/sc.toml"`
		v := call(t, s, "deviceProfile", "{"+args+"}")["version"].(string)
		if res := call(t, s, "saveDeviceProfile", `{`+args+`,"version":"`+v+`","buttons":[{"page":1,"position":7,"title":"Gear","steps":[{"keys":["N"]}]}]}`); res["ok"] != true {
			t.Fatalf("the first save: %v", res)
		}
		return s
	}, `"device":"displaypad","profile":"profiles/sc.toml"`}
	for name, c := range map[string]struct {
		side
		call, args string
	}{
		"the KB7's buttons":        {kb7, "saveDeviceProfile", "{%s}"},
		"the DisplayPad's buttons": {pad, "saveDeviceProfile", "{%s}"},
		"more than one file":       {kb7, "saveDeviceProfiles", `{"sides":[{%s}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			s := c.service(t)
			was := call(t, s, "deviceProfile", "{"+c.side.args+"}")
			path := filepath.Join(s.d.Dir, filepath.FromSlash(was["file"].(string)))
			keepOpen(t, path)
			res := call(t, s, c.call, fmt.Sprintf(c.args, c.side.args+`,"version":"`+was["version"].(string)+`","buttons":[]`))
			if want := "Another program is using " + path + "."; res["ok"] != false || res["error"] != want {
				t.Errorf("answer %v, want %s", res, want)
			}
		})
	}
}

func TestASaveThatIsPartlyDoneSaysSo(t *testing.T) {
	s, _, _ := buttonDeps(t)
	held := &fs.PathError{Op: "rename", Path: `C:\cfg\a.toml`, Err: windows.ERROR_SHARING_VIOLATION}
	err := errors.Join(held, fmt.Errorf("could not put b.toml back: %w", held))
	if got := s.storeErrorText(err); got != err.Error() {
		t.Errorf("got %q, want %q", got, err)
	}
}
