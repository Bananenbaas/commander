// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func junction(t *testing.T, link, folder string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, folder).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestALinkUnderTheNameIsNotFollowed(t *testing.T) {
	b := newBench(t)
	gone := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	junction(t, b.at(ownName), gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if got := b.Look(); got != Other {
		t.Errorf("Look = %q", got)
	}
}

const setReparsePoint = 0x900A4

type link struct {
	t *testing.T
	h windows.Handle
}

func openLink(t *testing.T, path string) link {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.CloseHandle(h) })
	return link{t, h}
}

func (l link) target() []byte {
	l.t.Helper()
	buf, n := make([]byte, 16<<10), uint32(0)
	if err := windows.DeviceIoControl(l.h, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buf[0], uint32(len(buf)), &n, nil); err != nil {
		l.t.Fatal(err)
	}
	return buf[:n]
}

func (l link) aim(target []byte) error {
	var n uint32
	return windows.DeviceIoControl(l.h, setReparsePoint, &target[0], uint32(len(target)), nil, 0, &n, nil)
}

func TestAFolderThatChangesUnderTheNoteLosesNothing(t *testing.T) {
	b := newBench(t)
	links, other := t.TempDir(), t.TempDir()
	path, victim := filepath.Join(links, "link"), filepath.Join(other, oldName)
	junction(t, path, b.dir)
	junction(t, path+"2", other)
	changing := openLink(t, path)
	targets := [][]byte{openLink(t, path+"2").target(), changing.target()}
	over, done := make(chan struct{}), make(chan error, 1)
	go func() {
		for i := 0; ; i++ {
			select {
			case <-over:
				done <- nil
				return
			default:
			}
			if err := changing.aim(targets[i%2]); err != nil {
				done <- err
				return
			}
		}
	}()
	for try := range 300 {
		if err := os.WriteFile(victim, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		b.write(t, oldName, "old")
		note(t, filepath.Join(path, oldName))
		b.Tidy()
		if !isThere(victim) {
			t.Errorf("the file of another folder is gone after %d tries", try+1)
			break
		}
	}
	close(over)
	if err := <-done; err != nil {
		t.Error(err)
	}
}
