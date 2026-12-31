// SPDX-License-Identifier: GPL-2.0-or-later

package device

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOnlyWhatIsAskedForIsPluggedIn(t *testing.T) {
	paths := []string{
		`\\?\hid#vid_1532&pid_0287&mi_00#7&1&0&0000#{4d1e55b2}`,
		`\\?\HID#VID_1532&PID_0287&MI_02&COL01#8&1&0&0000#{4d1e55b2}`,
		`\\?\hid#vid_10f5&pid_5007&mi_01#7&1&0&0000#{4d1e55b2}`,
		`\\?\hid#{00001812}_dev#1`,
		`\\?\hid#vid_1e71&pid_1532#1`,
		`\\?\hid#vid_1532&pid_0099#1`,
	}
	want := []Plugged{{0x1532, 0x0287, paths[0]}, {0x1532, 0x0287, paths[1]}, {0x1532, 0x0099, paths[5]}}
	if got := pluggedIn(paths, []uint16{0x1532}); !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := pluggedIn(paths, nil); len(got) != 0 {
		t.Errorf("without a vendor: %+v", got)
	}
	if got := pluggedIn(paths, []uint16{0x1532, 0x1e71}); len(got) != 4 {
		t.Errorf("two vendors: %+v", got)
	}
}

func bodiesHere(t *testing.T) map[string]*ast.BlockStmt {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	bodies := map[string]*ast.BlockStmt{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_linux.go") || strings.HasSuffix(name, "_other.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil {
				bodies[fn.Name.Name] = fn.Body
			}
		}
	}
	return bodies
}

func reaches(bodies map[string]*ast.BlockStmt, from string) map[string]bool {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		if body := bodies[name]; body != nil {
			ast.Inspect(body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					walk(id.Name)
				}
				return true
			})
		}
	}
	walk(from)
	return seen
}

func TestTheListOfWhatIsPluggedInOpensNothing(t *testing.T) {
	bodies := bodiesHere(t)
	if !reaches(bodies, "ListHID")["CreateFile"] {
		t.Error("this test doesn't see that ListHID opens each device")
	}
	if got := reaches(bodies, "PluggedIn"); got["CreateFile"] || !got["hidPaths"] {
		t.Errorf("PluggedIn uses %v", got)
	}
}
