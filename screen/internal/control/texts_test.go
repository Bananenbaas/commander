// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var forbiddenWords = []string{
	"Commander profiles",
	"keyboard defaults",
	"Keyboard defaults",
	"Put Commander profiles back",
	"Apply buttons",
	"Buttons applied",
	"Putting the",
	"factory layout",
	"Do not restore",
	"Do not reset",
	"Keep the defaults",
	"No newer version was found",
	"Writing buttons",
	"Writing lighting",
	"as it left the factory",
	"leave it alone",
	"leaves the KB7 alone",
	"the loop is not running",
	"go back on the KB7",
	"loop ended unexpectedly",
	"uploaded",
	"Uploading",
	"never changed this keyboard",
	"saved as the defaults",
	"save the default settings. Nothing",
	"old Commander was put back",
	"mouse defaults could not be saved",
	"it is left alone",
	"already on the keyboard",
	"before using the keyboard",
	"way to put the layouts",
}

var textDirs = []string{
	"../battery",
	".",
	"../supervisor",
	"../access",
	"../apply",
	"../mouse",
	"../../cmd/commander",
	"../../cmd/kb7screen",
	"../displaypad",
	"../plugin",
}

var forbiddenAllowed = map[string]map[string]string{}

func TestTextsAvoidTheOldWords(t *testing.T) {
	fset := token.NewFileSet()
	seen := map[string]bool{}
	for _, dir := range textDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			seen[name] = true
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				text, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Errorf("%s: %v", fset.Position(lit.Pos()), err)
					return true
				}
				for _, word := range forbiddenWords {
					if !strings.Contains(text, word) {
						continue
					}
					if _, ok := forbiddenAllowed[name][text]; ok {
						continue
					}
					t.Errorf("%s: %q holds %q, which docs/UI-TEXT.md replaced", fset.Position(lit.Pos()), text, word)
				}
				return true
			})
		}
	}
	for _, want := range []string{"control.go", "supervisor.go", "access.go", "apply.go", "defaults.go", "save.go", "restore.go", "commander.go", "main_windows.go", "main.go", "cli.go", "text.go"} {
		if !seen[want] {
			t.Errorf("%s was not read", want)
		}
	}
}
