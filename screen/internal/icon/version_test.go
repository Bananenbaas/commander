// SPDX-License-Identifier: GPL-2.0-or-later

package icon

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func TestVersionTextAndNumbers(t *testing.T) {
	for _, c := range []struct {
		tag, text string
		nums      [4]uint16
	}{
		{"v0.2.0-beta.1", "0.2.0-beta.1", [4]uint16{0, 2, 0, 0}},
		{"v1.12.3", "1.12.3", [4]uint16{1, 12, 3, 0}},
		{"dev", "dev", [4]uint16{}},
		{"0.2.0", "0.2.0", [4]uint16{}},
		{"v1.2", "v1.2", [4]uint16{}},
		{"v1.2.70000", "v1.2.70000", [4]uint16{}},
	} {
		v := Version{Tag: c.tag}
		if got := v.Text(); got != c.text {
			t.Errorf("Text(%q) = %q, want %q", c.tag, got, c.text)
		}
		if got := v.Numbers(); got != c.nums {
			t.Errorf("Numbers(%q) = %v, want %v", c.tag, got, c.nums)
		}
	}
}

// verInfo is a parsed version block: the four numbers of FILEVERSION and
// PRODUCTVERSION and the string table.
type verInfo struct {
	file, product [4]uint16
	fileType      uint32
	strs          map[string]string
	translation   [2]uint16
}

// parseVersion reads a VS_VERSIONINFO block the way Windows does: each node
// is its length, its value length, its type and its key, with the value and
// the children on 32-bit boundaries.
func parseVersion(t *testing.T, b []byte) verInfo {
	t.Helper()
	le := binary.LittleEndian
	type node struct {
		key      string
		typ      uint16
		value    []byte
		children []byte
	}
	align := func(n int) int { return (n + 3) &^ 3 }
	read := func(b []byte) (node, int) {
		if len(b) < 6 {
			t.Fatalf("node of %d bytes", len(b))
		}
		length, vlen, typ := int(le.Uint16(b)), int(le.Uint16(b[2:])), le.Uint16(b[4:])
		if length > len(b) || length < 6 {
			t.Fatalf("node length %d of %d bytes", length, len(b))
		}
		b = b[:length]
		var key []uint16
		i := 6
		for ; i+1 < len(b); i += 2 {
			u := le.Uint16(b[i:])
			if u == 0 {
				break
			}
			key = append(key, u)
		}
		i = align(i + 2)
		size := vlen
		if typ == 1 {
			size = 2 * vlen
		}
		if i+size > len(b) {
			t.Fatalf("value of %q outside its node", string(utf16.Decode(key)))
		}
		n := node{key: string(utf16.Decode(key)), typ: typ, value: b[i : i+size]}
		if c := align(i + size); c < len(b) {
			n.children = b[c:]
		}
		return n, length
	}
	each := func(b []byte, fn func(node)) {
		for len(b) > 0 {
			n, l := read(b)
			fn(n)
			if align(l) >= len(b) {
				return
			}
			b = b[align(l):]
		}
	}
	root, _ := read(b)
	if root.key != "VS_VERSION_INFO" || len(root.value) != 52 || le.Uint32(root.value) != 0xFEEF04BD {
		t.Fatalf("root %q with %d bytes of value", root.key, len(root.value))
	}
	var vi verInfo
	f := root.value
	vi.file = [4]uint16{le.Uint16(f[10:]), le.Uint16(f[8:]), le.Uint16(f[14:]), le.Uint16(f[12:])}
	vi.product = [4]uint16{le.Uint16(f[18:]), le.Uint16(f[16:]), le.Uint16(f[22:]), le.Uint16(f[20:])}
	vi.fileType = le.Uint32(f[36:])
	vi.strs = map[string]string{}
	each(root.children, func(n node) {
		switch n.key {
		case "StringFileInfo":
			each(n.children, func(table node) {
				if table.key != langCodePage {
					t.Errorf("string table %q, want %s", table.key, langCodePage)
				}
				each(table.children, func(s node) {
					var u []uint16
					for i := 0; i+1 < len(s.value); i += 2 {
						if c := le.Uint16(s.value[i:]); c != 0 {
							u = append(u, c)
						}
					}
					vi.strs[s.key] = string(utf16.Decode(u))
				})
			})
		case "VarFileInfo":
			each(n.children, func(v node) {
				if v.key == "Translation" && len(v.value) == 4 {
					vi.translation = [2]uint16{le.Uint16(v.value), le.Uint16(v.value[2:])}
				}
			})
		default:
			t.Errorf("unknown child %q", n.key)
		}
	})
	return vi
}

// checkVersion checks the version block of sec against the table of
// docs/design/installer-portable.md.
func checkVersion(t *testing.T, sec []byte, text string, nums [4]uint16, desc, file string) {
	t.Helper()
	vi := parseVersion(t, resource(t, sec, rtVersion, 1, langUS))
	if vi.file != nums || vi.product != nums {
		t.Errorf("%s: numbers %v and %v, want %v", file, vi.file, vi.product, nums)
	}
	if vi.fileType != 1 {
		t.Errorf("%s: file type %d, want 1 (application)", file, vi.fileType)
	}
	if vi.translation != [2]uint16{0x0409, 0x04B0} {
		t.Errorf("%s: translation %04x", file, vi.translation)
	}
	want := map[string]string{
		"CompanyName":      "Bananenbaas",
		"ProductName":      "Commander",
		"FileDescription":  desc,
		"FileVersion":      text,
		"ProductVersion":   text,
		"OriginalFilename": file,
		"LegalCopyright":   "Copyright 2026 Bananenbaas. GPL-2.0-or-later.",
	}
	for k, v := range want {
		if got := vi.strs[k]; got != v {
			t.Errorf("%s: %s = %q, want %q", file, k, got, v)
		}
	}
	if len(vi.strs) != len(want) {
		t.Errorf("%s: strings %q", file, vi.strs)
	}
}

func TestResourcesWithVersion(t *testing.T) {
	ico, err := ICO(Sizes, false)
	if err != nil {
		t.Fatal(err)
	}
	v := Version{Tag: "v0.2.0-beta.1", Description: "Commander", OriginalFilename: "commander.exe"}
	obj, err := Resources(ico, []byte(Manifest), &v)
	if err != nil {
		t.Fatal(err)
	}
	sec := rsrcOf(t, obj)
	if got := dirIDs(t, sec, 0); len(got) != 4 || got[0] != rtIcon || got[1] != rtGroupIcon || got[2] != rtVersion || got[3] != rtManifest {
		t.Fatalf("resource types %v, want [3 14 16 24]", got)
	}
	checkVersion(t, sec, "0.2.0-beta.1", [4]uint16{0, 2, 0, 0}, "Commander", "commander.exe")
	if got := resource(t, sec, rtManifest, 1, langUS); string(got) != Manifest {
		t.Error("manifest differs")
	}

	// kb7screen: the version only.
	v = Version{Tag: "v1.0.0", Description: "kb7screen command line", OriginalFilename: "kb7screen.exe"}
	obj, err = Resources(nil, nil, &v)
	if err != nil {
		t.Fatal(err)
	}
	sec = rsrcOf(t, obj)
	if got := dirIDs(t, sec, 0); len(got) != 1 || got[0] != rtVersion {
		t.Fatalf("resource types %v, want [16]", got)
	}
	checkVersion(t, sec, "1.0.0", [4]uint16{1, 0, 0, 0}, "kb7screen command line", "kb7screen.exe")

	if _, err := Resources(nil, nil, nil); err == nil {
		t.Error("Resources without anything gave no error")
	}
}

// The committed resource objects are what the generator writes for dev: the
// version 0.0.0.0 and "dev", Commander with its icon and manifest, the
// device test and the write test with the helmet, kb7screen with its
// version only.
func TestCommittedResources(t *testing.T) {
	want := map[string]struct {
		types []uint32
		desc  string
		file  string
	}{
		"cmd/commander":  {[]uint32{rtIcon, rtGroupIcon, rtVersion, rtManifest}, "Commander", "commander.exe"},
		"cmd/devicetest": {[]uint32{rtIcon, rtGroupIcon, rtVersion}, "Commander device test", "commander-devicetest.exe"},
		"cmd/writetest":  {[]uint32{rtIcon, rtGroupIcon, rtVersion}, "Commander write test", "commander-writetest.exe"},
		"cmd/kb7screen":  {[]uint32{rtVersion}, "kb7screen command line", "kb7screen.exe"},
	}
	progs := Programs("dev")
	if len(progs) != len(want) {
		t.Fatalf("%d programs, want %d", len(progs), len(want))
	}
	for _, p := range progs {
		w, ok := want[p.Dir]
		if !ok {
			t.Errorf("unexpected program %s", p.Dir)
			continue
		}
		obj, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(p.Dir), SysoName))
		if err != nil {
			t.Errorf("%s: %v (run go run internal/icon/gen/main.go)", p.Dir, err)
			continue
		}
		sec := rsrcOf(t, obj)
		got := dirIDs(t, sec, 0)
		if len(got) != len(w.types) {
			t.Errorf("%s: resource types %v, want %v", p.Dir, got, w.types)
			continue
		}
		for i := range got {
			if got[i] != w.types[i] {
				t.Errorf("%s: resource types %v, want %v", p.Dir, got, w.types)
				break
			}
		}
		checkVersion(t, sec, "dev", [4]uint16{}, w.desc, w.file)
	}
}

// The generator writes the same resource objects as Programs describes.
func TestFiles(t *testing.T) {
	files, err := Files("v0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"cmd/commander/commander.ico", "internal/icon/helmet-256.png",
		"cmd/commander/" + SysoName, "cmd/devicetest/" + SysoName, "cmd/writetest/" + SysoName, "cmd/kb7screen/" + SysoName,
	} {
		if len(files[name]) == 0 {
			t.Errorf("no %s", name)
		}
	}
	if len(files) != 6 {
		t.Errorf("%d files, want 6", len(files))
	}
	sec := rsrcOf(t, files["cmd/devicetest/"+SysoName])
	checkVersion(t, sec, "0.2.0", [4]uint16{0, 2, 0, 0}, "Commander device test", "commander-devicetest.exe")
	sec = rsrcOf(t, files["cmd/writetest/"+SysoName])
	checkVersion(t, sec, "0.2.0", [4]uint16{0, 2, 0, 0}, "Commander write test", "commander-writetest.exe")
}
