// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var oldNames = []string{
	"games", "kept", "kb7", "g703", "displaypad", "defaults",
	"pictures", "symbols", "fonts", "backgrounds",
}

var noFolderPath = map[string][]string{
	"internal/displaypad/loop.go": {"displaypad/%s/%d"},
	"internal/picture/fonts.go": {
		"fonts/BarlowCondensed-SemiBold.ttf", "fonts/Orbitron[wght].ttf",
		"fonts/Rajdhani-SemiBold.ttf", "fonts/ShareTechMono-Regular.ttf",
	},
}

func isOldLiteral(s string) bool {
	s = strings.ToLower(strings.ReplaceAll(s, `\`, "/"))
	first, _, inside := strings.Cut(s, "/")
	return inside && slices.Contains(oldNames, first) || strings.HasPrefix(s, "profiles/settings.toml")
}

func oldPathsIn(file *ast.File) map[token.Pos]string {
	found := map[token.Pos]string{}
	text := func(n ast.Node) (string, bool) {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(lit.Value)
		return s, err == nil
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := text(n); ok && isOldLiteral(s) {
			found[n.Pos()] = s
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); !ok || !slices.Contains([]string{"filepath.Join", "folder.Path", "paths.Path"}, pkg.Name+"."+sel.Sel.Name) {
			return true
		}
		for _, arg := range call.Args {
			if s, ok := text(arg); ok && slices.Contains(oldNames, strings.ToLower(s)) {
				found[arg.Pos()] = s
			}
		}
		return true
	})
	return found
}

func TestNoOldPathsOutsideTheConversion(t *testing.T) {
	root := filepath.Join("..", "..")
	files := 0
	used := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "internal/folder/old.go" || rel == "internal/store/convert.go" {
			return nil
		}
		files++
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for pos, s := range oldPathsIn(file) {
			if slices.Contains(noFolderPath[rel], s) {
				used[rel+" "+s] = true
				continue
			}
			t.Errorf("%s:%d: %q is a path of the old layout; use internal/folder", rel, set.Position(pos).Line, s)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Errorf("only %d files looked at", files)
	}
	for rel, texts := range noFolderPath {
		for _, s := range texts {
			if !used[rel+" "+s] {
				t.Errorf("%s no longer has %q; take it off the list", rel, s)
			}
		}
	}
}

func TestTheGuardSeesOldPaths(t *testing.T) {
	for expr, want := range map[string]int{
		`"games/sc.toml"`:                    1,
		`"games/"`:                           1,
		"`Pictures\\one.png`":                1,
		`"profiles/settings.toml"`:           1,
		`"displaypad/" + name`:               1,
		`filepath.Join(dir, "kept")`:         1,
		`folder.Path(dir, "kb7")`:            1,
		`paths.Path(dir, "defaults")`:        1,
		`filepath.Join(dir, "kb7/profiles")`: 1,
		`f("kb7")`:                           0,
		`"kb7"`:                              0,
		`"profiles/sc.toml"`:                 0,
		`"devices/kb7/settings.toml"`:        0,
		`"media/pictures/one.png"`:           0,
		`filepath.Join(dir, "media")`:        0,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "x.go", fmt.Sprintf("package x\n\nvar x = %s\n", expr), 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(oldPathsIn(file)); got != want {
			t.Errorf("%s: %d old paths found, want %d", expr, got, want)
		}
	}
}
