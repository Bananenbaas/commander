// SPDX-License-Identifier: GPL-2.0-or-later

package pluginupdate

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBadArchives(t *testing.T) {
	for _, name := range []string{"p", "/p/a", "p/../a", "p/a/../b", "p/./a", "p//a", "p/a\\b", "D:/p/a", "p/D:a", "p/a*b", "p/a:b", "p/hi?", "p/con", "p/COM1.txt", "p/AUX ", "p/NUL.bin", "p/hi.", "p/x\x01", "p/LPT²", "p/data", "p/DATA/a", "P/a", "other/x", "p/link", "p/duplicate", "p/d/x", "p/File", "p/large", "p/many"} {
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
				b, err := os.ReadFile(src)
				if err != nil {
					t.Fatal(err)
				}
				offset := strings.Index(string(b), "PK\x01\x02")
				binary.LittleEndian.PutUint32(b[offset+24:], maxUnpacked+1)
				if err := os.WriteFile(src, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := Unpack(whole(t, src), filepath.Join(dir, "dst"), "p"); err == nil {
				t.Fatal("extracted unsafe archive")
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
