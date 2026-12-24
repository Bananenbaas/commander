// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// tree writes files (slash paths) under a new temp folder.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, files)
	return dir
}

func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func fp(t *testing.T, dir string) string {
	t.Helper()
	s, err := Fingerprint(dir)
	if err != nil {
		t.Fatalf("Fingerprint: %v", err)
	}
	return s
}

func withLimits(t *testing.T, bytes int64, files int) {
	t.Helper()
	ob, of := limitBytes, limitFiles
	limitBytes, limitFiles = bytes, files
	t.Cleanup(func() { limitBytes, limitFiles = ob, of })
}

var base = map[string]string{
	"plugin.toml":  "name = \"x\"\n",
	"run.cmd":      "echo hi",
	"lib/util.dll": "binary",
}

func TestFingerprintStable(t *testing.T) {
	d := tree(t, base)
	a, b := fp(t, d), fp(t, d)
	if a != b {
		t.Fatalf("not stable: %s vs %s", a, b)
	}
	if !regexp.MustCompile(`^sha256-v1:[0-9a-f]{64}$`).MatchString(a) {
		t.Fatalf("bad format: %s", a)
	}
	// Same files created in another order.
	d2 := t.TempDir()
	for _, n := range []string{"lib/util.dll", "run.cmd", "plugin.toml"} {
		put(t, d2, map[string]string{n: base[n]})
	}
	if got := fp(t, d2); got != a {
		t.Fatalf("order changes the result: %s vs %s", got, a)
	}
}

func TestFingerprintChanges(t *testing.T) {
	want := fp(t, tree(t, base))
	cases := []struct {
		name string
		edit func(t *testing.T, d string)
	}{
		{"content", func(t *testing.T, d string) { put(t, d, map[string]string{"run.cmd": "echo bye"}) }},
		{"rename", func(t *testing.T, d string) {
			if err := os.Rename(filepath.Join(d, "run.cmd"), filepath.Join(d, "go.cmd")); err != nil {
				t.Fatal(err)
			}
		}},
		{"add", func(t *testing.T, d string) { put(t, d, map[string]string{"extra.txt": "x"}) }},
		{"manifest", func(t *testing.T, d string) { put(t, d, map[string]string{"plugin.toml": "name = \"y\"\n"}) }},
		{"subfolder", func(t *testing.T, d string) { put(t, d, map[string]string{"lib/util.dll": "other"}) }},
		{"sub data folder", func(t *testing.T, d string) { put(t, d, map[string]string{"lib/data/a.txt": "1"}) }},
		{"swap contents", func(t *testing.T, d string) {
			put(t, d, map[string]string{"run.cmd": "binary", "lib/util.dll": "echo hi"})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := tree(t, base)
			c.edit(t, d)
			if got := fp(t, d); got == want {
				t.Fatal("fingerprint did not change")
			}
		})
	}
	t.Run("sub data content", func(t *testing.T) {
		d := tree(t, map[string]string{"plugin.toml": "a", "sub/data/f": "1"})
		before := fp(t, d)
		put(t, d, map[string]string{"sub/data/f": "2"})
		if fp(t, d) == before {
			t.Fatal("sub/data must count")
		}
	})
}

func TestFingerprintIgnores(t *testing.T) {
	want := fp(t, tree(t, base))
	cases := map[string]map[string]string{
		"data":        {"data/a.txt": "1", "data/deep/b.txt": "2"},
		"Data":        {"Data/a.txt": "1"},
		"DATA empty":  {"DATA/x": ""},
		"desktop.ini": {"desktop.ini": "x", "lib/Desktop.ini": "y"},
		"Thumbs.db":   {"Thumbs.db": "x", "lib/thumbs.db": "y"},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			d := tree(t, base)
			put(t, d, extra)
			if got := fp(t, d); got != want {
				t.Fatal("fingerprint changed")
			}
			for k := range extra {
				put(t, d, map[string]string{k: "changed"})
			}
			if got := fp(t, d); got != want {
				t.Fatal("fingerprint changed after edit")
			}
		})
	}
}

func TestFingerprintFormat(t *testing.T) {
	d := tree(t, map[string]string{"b.txt": "bee", "a/z": "zed", "plugin.toml": ""})
	type ent struct{ rel, body string }
	ents := []ent{{"a/z", "zed"}, {"b.txt", "bee"}, {"plugin.toml", ""}} // byte order
	tr := sha256.New()
	for _, e := range ents {
		sum := sha256.Sum256([]byte(e.body))
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(e.body)))
		tr.Write([]byte(e.rel))
		tr.Write([]byte{0})
		tr.Write(n[:])
		tr.Write(sum[:])
	}
	want := "sha256-v1:" + hex.EncodeToString(tr.Sum(nil))
	if got := fp(t, d); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestFingerprintEmptyAndMissing(t *testing.T) {
	empty := sha256.Sum256(nil)
	want := "sha256-v1:" + hex.EncodeToString(empty[:])
	if got := fp(t, t.TempDir()); got != want {
		t.Fatalf("empty: got %s want %s", got, want)
	}
	d := tree(t, map[string]string{"data/a": "1", "desktop.ini": "x"})
	if got := fp(t, d); got != want {
		t.Fatalf("only left-out entries: got %s", got)
	}
	missing := filepath.Join(t.TempDir(), "nope")
	_, err := Fingerprint(missing)
	if err == nil {
		t.Fatal("missing folder must fail")
	}
	if strings.Contains(err.Error(), filepath.Dir(missing)) {
		t.Fatalf("absolute path in error: %v", err)
	}
}

func TestFingerprintErrorHasRelativePath(t *testing.T) {
	d := tree(t, map[string]string{"sub/big.bin": "0123456789"})
	withLimits(t, 5, 100)
	_, err := Fingerprint(d)
	if !errors.Is(err, ErrPluginTooBig) {
		t.Fatalf("want ErrPluginTooBig, got %v", err)
	}
	if !strings.Contains(err.Error(), "sub/big.bin") {
		t.Fatalf("no relative path: %v", err)
	}
	if strings.Contains(err.Error(), filepath.Dir(d)) {
		t.Fatalf("absolute path in error: %v", err)
	}
}

func TestFingerprintLimits(t *testing.T) {
	t.Run("bytes", func(t *testing.T) {
		withLimits(t, 10, 100)
		fp(t, tree(t, map[string]string{"a": "12345", "b": "12345"}))
		over := tree(t, map[string]string{"a": "12345", "b": "123456"})
		if _, err := Fingerprint(over); !errors.Is(err, ErrPluginTooBig) {
			t.Fatalf("want ErrPluginTooBig, got %v", err)
		}
	})
	t.Run("files", func(t *testing.T) {
		withLimits(t, 1000, 3)
		fp(t, tree(t, map[string]string{"a": "1", "b": "2", "s/c": "3"}))
		over := tree(t, map[string]string{"a": "1", "b": "2", "s/c": "3", "s/d": "4"})
		if _, err := Fingerprint(over); !errors.Is(err, ErrPluginTooBig) {
			t.Fatalf("want ErrPluginTooBig, got %v", err)
		}
	})
	t.Run("data does not count", func(t *testing.T) {
		withLimits(t, 5, 2)
		fp(t, tree(t, map[string]string{"a": "1", "data/huge": "0123456789", "data/x": "1", "data/y": "1"}))
	})
}

func mklink(t *testing.T, link, target string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symlink here (%v); skipping", err)
	}
}

func TestFingerprintRefusesLinks(t *testing.T) {
	refuse := func(t *testing.T, d string) {
		t.Helper()
		_, err := Fingerprint(d)
		if !errors.Is(err, ErrPluginLink) {
			t.Fatalf("want ErrPluginLink, got %v", err)
		}
		if strings.Contains(err.Error(), filepath.Dir(d)) {
			t.Fatalf("absolute path in error: %v", err)
		}
	}
	t.Run("file symlink", func(t *testing.T) {
		d := tree(t, base)
		target := filepath.Join(t.TempDir(), "t.txt")
		if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		mklink(t, filepath.Join(d, "ln"), target)
		refuse(t, d)
	})
	t.Run("directory symlink", func(t *testing.T) {
		d := tree(t, base)
		mklink(t, filepath.Join(d, "sub"), tree(t, map[string]string{"x": "1"}))
		refuse(t, d)
	})
	t.Run("data symlink", func(t *testing.T) {
		d := tree(t, base)
		mklink(t, filepath.Join(d, "data"), tree(t, map[string]string{"x": "1"}))
		refuse(t, d)
	})
	if runtime.GOOS != "windows" {
		return
	}
	junction := func(t *testing.T, link, target string) {
		t.Helper()
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
		if err != nil {
			t.Skipf("cannot create a junction (%v: %s); skipping", err, out)
		}
	}
	t.Run("junction", func(t *testing.T) {
		d := tree(t, base)
		junction(t, filepath.Join(d, "j"), tree(t, map[string]string{"1": "a", "2": "b", "3": "c", "4": "d", "5": "e"}))
		withLimits(t, 1000, 3) // walking into the junction would count files and give ErrPluginTooBig
		_, err := Fingerprint(d)
		if !errors.Is(err, ErrPluginLink) || errors.Is(err, ErrPluginTooBig) {
			t.Fatalf("want only ErrPluginLink, got %v", err)
		}
	})
	t.Run("junction named data", func(t *testing.T) {
		d := tree(t, base)
		junction(t, filepath.Join(d, "data"), tree(t, map[string]string{"x": "1"}))
		refuse(t, d)
	})
}

func TestFingerprintDataFile(t *testing.T) {
	d := tree(t, base)
	put(t, d, map[string]string{"data": "one"})
	a := fp(t, d)
	if a == fp(t, tree(t, base)) {
		t.Fatal("a file named data must be hashed")
	}
	put(t, d, map[string]string{"data": "two"})
	if fp(t, d) == a {
		t.Fatal("changing a file named data must change the fingerprint")
	}
}

func TestFingerprintFromOrder(t *testing.T) {
	d := tree(t, map[string]string{"plugin.toml": "t", "a/b": "bb", "c": "cc", "d/e/f": "ff"})
	want := fp(t, d)
	var held []heldFile
	for _, rel := range []string{"d/e/f", "plugin.toml", "c", "a/b"} {
		f, err := os.Open(filepath.Join(d, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		held = append(held, heldFile{rel: rel, f: f})
	}
	for i := 0; i < 2; i++ { // the second run proves it reads from offset 0 again
		got, err := fingerprintFrom(held)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("got %s want %s", got, want)
		}
	}
	if held[0].rel != "d/e/f" {
		t.Fatal("input slice was reordered")
	}
}

func TestFingerprintFormatLiteral(t *testing.T) {
	d := tree(t, map[string]string{"b.txt": "bee", "a/z": "zed", "plugin.toml": ""})
	const want = "sha256-v1:44522e7d0f2aacefa9e1e58fcdaa8a584669f20adeab09760cb3615af2131e0d"
	if got := fp(t, d); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestFingerprintByteOrder(t *testing.T) {
	// "a.b" sorts before "a/c" by full path ('.' is 0x2e, '/' is 0x2f), but
	// a walk visits the folder "a" first.
	files := map[string]string{"a.b": "dot", "a/c": "slash"}
	d := tree(t, files)
	tr := sha256.New()
	for _, e := range []struct{ rel, body string }{{"a.b", "dot"}, {"a/c", "slash"}} {
		sum := sha256.Sum256([]byte(e.body))
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(e.body)))
		tr.Write([]byte(e.rel))
		tr.Write([]byte{0})
		tr.Write(n[:])
		tr.Write(sum[:])
	}
	want := "sha256-v1:" + hex.EncodeToString(tr.Sum(nil))
	if got := fp(t, d); got != want {
		t.Fatalf("Fingerprint: got %s want %s", got, want)
	}
	var held []heldFile
	for _, rel := range []string{"a/c", "a.b"} {
		f, err := os.Open(filepath.Join(d, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		held = append(held, heldFile{rel: rel, f: f})
	}
	got, err := fingerprintFrom(held)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("fingerprintFrom: got %s want %s", got, want)
	}
}

func TestFingerprintNonASCIINames(t *testing.T) {
	// U+017F (long s) and U+212A (Kelvin sign) fold to s and k under Unicode
	// folding; they must not make a file count as desktop.ini or Thumbs.db.
	for _, name := range []string{"Thumb\u017f.db", "de\u017fktop.ini", "deskt\u212Aop.ini", "des\u212Atop.ini", "\u212Aey", "Thumbs.d\u0062\u212A"} {
		t.Run(name, func(t *testing.T) {
			d := tree(t, base)
			before := fp(t, d)
			p := filepath.Join(d, name)
			if err := os.WriteFile(p, []byte("one"), 0o644); err != nil {
				t.Skipf("file system refuses the name (%v)", err)
			}
			a := fp(t, d)
			if a == before {
				t.Fatal("file was left out")
			}
			if err := os.WriteFile(p, []byte("two"), 0o644); err != nil {
				t.Fatal(err)
			}
			if fp(t, d) == a {
				t.Fatal("changing the file did not change the fingerprint")
			}
		})
	}
	t.Run("data folder", func(t *testing.T) {
		d := tree(t, base)
		before := fp(t, d)
		put(t, d, map[string]string{"\u0064\u0061ta/x": "1"}) // plain data: left out
		if fp(t, d) != before {
			t.Fatal("data must be left out")
		}
	})
}

func TestFingerprintSwappedBeforeOpen(t *testing.T) {
	setHook := func(t *testing.T, f func()) {
		beforeOpen = f
		t.Cleanup(func() { beforeOpen = nil })
	}
	check := func(t *testing.T, d string) {
		t.Helper()
		_, err := Fingerprint(d)
		if !errors.Is(err, ErrPluginLink) {
			t.Fatalf("want ErrPluginLink, got %v", err)
		}
		if strings.Contains(err.Error(), filepath.Dir(d)) {
			t.Fatalf("absolute path in error: %v", err)
		}
	}
	t.Run("file replaced by another file", func(t *testing.T) {
		d := tree(t, base)
		other := filepath.Join(t.TempDir(), "run.cmd")
		if err := os.WriteFile(other, []byte("evil"), 0o644); err != nil {
			t.Fatal(err)
		}
		setHook(t, func() {
			if err := os.Rename(other, filepath.Join(d, "run.cmd")); err != nil {
				t.Error(err)
			}
		})
		check(t, d)
	})
	t.Run("file replaced by a symlink", func(t *testing.T) {
		d := tree(t, base)
		other := filepath.Join(t.TempDir(), "o.txt")
		if err := os.WriteFile(other, []byte("evil"), 0o644); err != nil {
			t.Fatal(err)
		}
		probe := filepath.Join(t.TempDir(), "probe")
		if err := os.Symlink(other, probe); err != nil {
			t.Skipf("cannot create a symlink here (%v); skipping", err)
		}
		setHook(t, func() {
			p := filepath.Join(d, "run.cmd")
			os.Remove(p)
			if err := os.Symlink(other, p); err != nil {
				t.Error(err)
			}
		})
		check(t, d)
	})
	t.Run("folder replaced by a link", func(t *testing.T) {
		d := tree(t, base)
		target := tree(t, map[string]string{"util.dll": "binary"}) // same bytes, another file
		linkDir := func(link string) error {
			if runtime.GOOS == "windows" {
				out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
				if err != nil {
					return errors.New(string(out))
				}
				return nil
			}
			return os.Symlink(target, link)
		}
		probe := filepath.Join(t.TempDir(), "probe")
		if err := linkDir(probe); err != nil {
			t.Skipf("cannot create a folder link here (%v); skipping", err)
		}
		setHook(t, func() {
			p := filepath.Join(d, "lib")
			if err := os.RemoveAll(p); err != nil {
				t.Error(err)
			}
			if err := linkDir(p); err != nil {
				t.Error(err)
			}
		})
		check(t, d)
	})
}