// SPDX-License-Identifier: GPL-2.0-or-later

package answer

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryAnswerGoesThroughARule(t *testing.T) {
	reads := map[string]bool{"Read": true, "GetFeature": true, "GetFeatureCount": true, "Ask": true, "Request": true}
	rules := map[string]bool{"Feature": true, "Input": true, "Reply": true}
	notADevice := map[string]bool{"q.Read": true, "r.Ask": true, "back.Ask": true}
	used := map[string]int{}
	for _, name := range []string{"deviceread", "devicetest", "streamdeck"} {
		files, err := filepath.Glob(filepath.Join("..", name, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %d files, %v", name, len(files), err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			set := token.NewFileSet()
			tree, err := parser.ParseFile(set, f, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			inRule := map[ast.Node]bool{}
			ast.Inspect(tree, func(n ast.Node) bool {
				if l, ok := n.(*ast.CompositeLit); ok {
					if s, ok := l.Type.(*ast.SelectorExpr); ok && s.Sel.Name == "Input" {
						ast.Inspect(l, func(m ast.Node) bool { inRule[m] = true; return true })
					}
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if s, ok := call.Fun.(*ast.SelectorExpr); ok && rules[s.Sel.Name] {
					used[name]++
					ast.Inspect(call, func(m ast.Node) bool { inRule[m] = true; return true })
				}
				return true
			})
			ast.Inspect(tree, func(n ast.Node) bool {
				s, ok := n.(*ast.SelectorExpr)
				if !ok || !reads[s.Sel.Name] || inRule[n] {
					return true
				}
				of := "?"
				if x, ok := s.X.(*ast.Ident); ok {
					of = x.Name
				}
				if !notADevice[of+"."+s.Sel.Name] {
					t.Errorf("%s: %s.%s reads a device outside a rule", set.Position(n.Pos()), of, s.Sel.Name)
				}
				return true
			})
		}
	}
	if used["deviceread"] < 4 || used["devicetest"] < 3 {
		t.Errorf("rules are used %v times", used)
	}
}
