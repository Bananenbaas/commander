// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func keepOpen(t *testing.T, path string, share uint32) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING, 0, 0)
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
		for reads, share := range map[string]uint32{"that lets others read it": windows.FILE_SHARE_READ, "that lets no one else in": 0} {
			t.Run(name+" in a program "+reads, func(t *testing.T) {
				s := c.service(t)
				was := call(t, s, "deviceProfile", "{"+c.side.args+"}")
				path := filepath.Join(s.d.Dir, filepath.FromSlash(was["file"].(string)))
				keepOpen(t, path, share)
				res := call(t, s, c.call, fmt.Sprintf(c.args, c.side.args+`,"version":"`+was["version"].(string)+`","buttons":[]`))
				if want := "Another program is using " + path + ". Close that program, then try again."; res["ok"] != false || res["error"] != want {
					t.Errorf("answer %v, want %s", res, want)
				}
			})
		}
	}
}

func TestSaveOverAFileThatIsReadOnly(t *testing.T) {
	s, dir, _ := buttonDeps(t)
	was := call(t, s, "deviceProfile", `{"device":"kb7","profile":0}`)
	path := filepath.Join(dir, filepath.FromSlash(was["file"].(string)))
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) })
	res := call(t, s, "saveDeviceProfile", `{"device":"kb7","profile":0,"version":"`+was["version"].(string)+`","buttons":[]}`)
	if want := "Windows won't let Commander open " + path + "."; res["ok"] != false || res["error"] != want {
		t.Errorf("answer %v, want %s", res, want)
	}
}

func TestWhyASaveFailedInPlainWords(t *testing.T) {
	s, _, _ := buttonDeps(t)
	at := func(err error) error { return &fs.PathError{Op: "write", Path: `C:\cfg\a.toml`, Err: err} }
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"the drive is full":            {at(windows.ERROR_DISK_FULL), "The drive is full."},
		"the full drive of a handle":   {fmt.Errorf("save: %w", at(windows.ERROR_HANDLE_DISK_FULL)), "The drive is full."},
		"a full drive while it copies": {errors.Join(at(windows.ERROR_DISK_FULL), nil), "The drive is full."},
		"a file that Windows protects": {at(windows.ERROR_ACCESS_DENIED), `Windows won't let Commander open C:\cfg\a.toml.`},
		"another cause":                {at(windows.ERROR_CRC), at(windows.ERROR_CRC).Error()},
		"a refusal that names no file": {windows.ERROR_ACCESS_DENIED, windows.ERROR_ACCESS_DENIED.Error()},
	} {
		if got := s.storeErrorText(c.err); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestASaveThatIsPartlyDoneSaysSo(t *testing.T) {
	s, _, _ := buttonDeps(t)
	for _, cause := range []error{windows.ERROR_SHARING_VIOLATION, windows.ERROR_DISK_FULL, windows.ERROR_ACCESS_DENIED} {
		held := &fs.PathError{Op: "rename", Path: `C:\cfg\a.toml`, Err: cause}
		err := errors.Join(held, fmt.Errorf("could not put b.toml back: %w", held))
		if got := s.storeErrorText(err); got != err.Error() {
			t.Errorf("got %q, want %q", got, err)
		}
	}
}
