// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"testing"
)

func TestBrowserTestsGoThroughMapsByName(t *testing.T) {
	dir := filepath.Join("..", "gui", "browsertest")
	p, err := build.Default.ImportDir(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()
	var files []*ast.File
	for _, name := range slices.Concat(p.GoFiles, p.TestGoFiles) {
		f, err := parser.ParseFile(set, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	found, err := inMapOrder(set, files)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range found {
		t.Errorf("%s:%d: this takes a map in its own order, which changes from run to run, so TestCompare reports differences that aren't there; use byName", filepath.ToSlash(at.Filename), at.Line)
	}
}

func TestLoopsInMapOrderAreSeen(t *testing.T) {
	const source = `package example

import (
	"maps"
	"slices"
)

var cases = map[string]int{"one": 1}

func show(string) {}

func wrong(local map[int]bool) {
	for name := range cases {
		show(name)
	}
	for range local {
		show("")
	}
	for name := range map[string]int{"two": 2} {
		func() { show(name) }()
	}
	var names []string
	for name := range cases {
		names = append(names, name)
	}
	for name := range maps.Keys(cases) {
		show(name)
	}
	_ = slices.Collect(maps.Values(cases))
	all := ""
	for name := range cases {
		all += name
	}
}

func right() {
	copied, found := map[string]int{}, false
	for name, n := range cases {
		copied[name] = int(int64(n))
		found = found || len(name) == n
	}
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		show(name)
	}
}
`
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, "example.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	found, err := inMapOrder(set, []*ast.File{f})
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, at := range found {
		lines = append(lines, at.Line)
	}
	if want := []int{13, 16, 19, 23, 26, 29, 31}; !slices.Equal(lines, want) {
		t.Errorf("found on the lines %v, want %v", lines, want)
	}
}

func inMapOrder(set *token.FileSet, files []*ast.File) ([]token.Position, error) {
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	config := types.Config{Importer: importer.ForCompiler(set, "source", nil)}
	if _, err := config.Check("checked", set, files, info); err != nil {
		return nil, fmt.Errorf("type checking: %w", err)
	}
	var out []token.Position
	sorted := map[ast.Expr]bool{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.RangeStmt:
				if _, is := info.Types[n.X].Type.Underlying().(*types.Map); is && !onlyStores(info, n.Body) {
					out = append(out, set.Position(n.Pos()))
				}
			case *ast.CallExpr:
				switch from, name := imported(info, n.Fun); {
				case from == "slices" && (name == "Sorted" || name == "SortedFunc" || name == "SortedStableFunc"):
					sorted[n.Args[0]] = true
				case from == "maps" && (name == "Keys" || name == "Values" || name == "All") && !sorted[n]:
					out = append(out, set.Position(n.Pos()))
				}
			}
			return true
		})
	}
	return out, nil
}

func imported(info *types.Info, fun ast.Expr) (from, name string) {
	if s, ok := fun.(*ast.SelectorExpr); ok {
		if o := info.Uses[s.Sel]; o != nil && o.Pkg() != nil {
			return o.Pkg().Path(), o.Name()
		}
	}
	return "", ""
}

func onlyStores(info *types.Info, body *ast.BlockStmt) bool {
	stores := true
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			fun := info.Types[n.Fun]
			name, _ := n.Fun.(*ast.Ident)
			stores = stores && (fun.IsType() || fun.IsBuiltin() && name != nil && name.Name != "append")
		case *ast.AssignStmt:
			text, is := info.Types[n.Lhs[0]].Type.(*types.Basic)
			stores = stores && !(n.Tok == token.ADD_ASSIGN && is && text.Info()&types.IsString != 0)
		case *ast.SendStmt:
			stores = false
		}
		return stores
	})
	return stores
}
