// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBadArchives(t *testing.T) {
	for _, name := range []string{"p", "/p/a", "p/../a", "p/a/../b", "p/./a", "p//a", "p/a\\b", "D:/p/a", "p/D:a", "p/a*b", "p/a:b", "p/hi?", "p/con", "p/COM1.txt", "p/AUX ", "p/NUL.bin", "p/hi.", "p/x\x01", "p/LPT²", "p/data", "p/DATA/a", "P/a", "other/x", "p/link", "p/duplicate", "p/d/x", "p/File", "p/file/child", "p/parent", "p/large", "p/many"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "bad.zip")
			f, err := os.Create(src)
			if err != nil {
				t.Fatal(err)
			}
			z := zip.NewWriter(f)
			add := func(path string) {
				h := &zip.FileHeader{Name: path}
				if path == "p/link" {
					h.SetMode(os.ModeSymlink | 0777)
				}
				w, err := z.CreateHeader(h)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = w.Write([]byte("x")); err != nil {
					t.Fatal(err)
				}
			}
			add(name)
			switch name {
			case "p/duplicate":
				add(name)
			case "p/file/child":
				add("p/file")
			case "p/parent":
				add("p/parent/child")
			case "p/File":
				add("p/file")
			case "p/d/x":
				add("p/D/y")
			case "p/many":
				for i := range maxFiles {
					add(fmt.Sprintf("p/item%d", i))
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			if name == "p/large" {
				limitUnpacked = 0
				defer func() { limitUnpacked = maxUnpacked }()
			}
			if err := Unpack(whole(t, src), filepath.Join(dir, "dst"), "p"); !errors.Is(err, ErrRejected) {
				t.Fatalf("wanted a rejected archive, got %v", err)
			}
		})
	}
}

func TestTheEmptyDataFolder(t *testing.T) {
	for _, c := range []struct {
		names []string
		fine  bool
	}{
		{[]string{"p/data/", "p/a"}, true},
		{[]string{"p/a", "p/data/"}, true},
		{[]string{"p/a", "p/data/", "p/data/"}, false},
		{[]string{"p/a", "p/data/save"}, false},
		{[]string{"p/a", "p/data/", "p/data/save"}, false},
		{[]string{"p/a", "p/data/more/"}, false},
		{[]string{"p/a", "p/DATA/"}, false},
	} {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "p.zip"), filepath.Join(dir, "dst")
		f, err := os.Create(src)
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		for _, name := range c.names {
			if _, err := z.Create(name); err != nil {
				t.Fatal(err)
			}
		}
		if err := errors.Join(z.Close(), f.Close()); err != nil {
			t.Fatal(err)
		}
		err = Unpack(whole(t, src), dst, "p")
		if (err == nil) != c.fine {
			t.Errorf("%q: %v", c.names, err)
		}
		if _, err := os.Lstat(filepath.Join(dst, "p", "data")); !os.IsNotExist(err) {
			t.Errorf("%q: made the data folder: %v", c.names, err)
		}
	}
}

func whole(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFilesChangedAfterUnpacking(t *testing.T) {
	src := filepath.Join(t.TempDir(), "p.zip")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, name := range []string{"p/data/", "p/a", "p/d/b"} {
		entry, err := z.Create(name)
		if err == nil && !strings.HasSuffix(name, "/") {
			_, err = entry.Write([]byte(name))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	data := whole(t, src)
	for name, change := range map[string]func(string) error{
		"nothing": func(string) error { return nil },
		"content": func(dir string) error { return os.WriteFile(filepath.Join(dir, "a"), []byte("p/x"), 0600) },
		"more":    func(dir string) error { return os.WriteFile(filepath.Join(dir, "c"), nil, 0600) },
		"less":    func(dir string) error { return os.Remove(filepath.Join(dir, "d", "b")) },
	} {
		dst := filepath.Join(t.TempDir(), "dst")
		if err := Unpack(data, dst, "p"); err != nil {
			t.Fatal(err)
		}
		if err := change(filepath.Join(dst, "p")); err != nil {
			t.Fatal(err)
		}
		if err := sameFiles(data, dst, "p"); (err == nil) != (name == "nothing") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, content := range files {
		w, err := z.Create(name)
		if err == nil {
			_, err = io.WriteString(w, content)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestUnpackedSizeLimit(t *testing.T) {
	limitUnpacked = 10
	t.Cleanup(func() { limitUnpacked = maxUnpacked })
	for _, c := range []struct {
		name  string
		files map[string]string
		fine  bool
	}{
		{"at the limit", map[string]string{"p/a": "12345", "p/b": "12345"}, true},
		{"one file over it", map[string]string{"p/a": "12345678901"}, false},
		{"together over it", map[string]string{"p/a": "123456", "p/b": "12345"}, false},
	} {
		if err := Unpack(zipOf(t, c.files), filepath.Join(t.TempDir(), "dst"), "p"); (err == nil) != c.fine {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestUnpackedFilesReachTheDisk(t *testing.T) {
	synced := map[string]bool{}
	fail := false
	syncFile = func(f *os.File) error {
		synced[filepath.Base(f.Name())] = true
		if fail {
			return errors.New("the drive is gone")
		}
		return f.Sync()
	}
	t.Cleanup(func() { syncFile = (*os.File).Sync })
	data := zipOf(t, map[string]string{"p/a": "1", "p/d/b": "2"})
	if err := Unpack(data, filepath.Join(t.TempDir(), "dst"), "p"); err != nil {
		t.Fatal(err)
	}
	if !synced["a"] || !synced["b"] || len(synced) != 2 {
		t.Error(synced)
	}
	fail = true
	if err := Unpack(data, filepath.Join(t.TempDir(), "dst"), "p"); err == nil {
		t.Error("went on with files that may not be on the disk")
	}
}

func TestDownloadRetriesAfterAWriteError(t *testing.T) {
	s := testStore(t)
	data := zipOf(t, map[string]string{"game/a": "one"})
	r := release("v1.1.0", "v0.3.0")
	r.Size = int64(len(data))
	r.SHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	s.Source = func(context.Context, string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	full := errors.New("disk full")
	syncFile = func(*os.File) error { return full }
	t.Cleanup(func() { syncFile = (*os.File).Sync })
	entry := Entry{Repo: "https://github.com/org/repo", Releases: []Release{r}}
	_, _, err := s.Download(t.Context(), "game", r.Version, entry)
	if !errors.Is(err, full) || errors.Is(err, ErrRejected) {
		t.Fatal(err)
	}
	syncFile = (*os.File).Sync
	if _, _, err := s.Download(t.Context(), "game", r.Version, entry); err != nil {
		t.Fatal(err)
	}
}
