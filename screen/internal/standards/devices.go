// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
)

type textAt struct {
	text string
	line int
}

func namedDevices(l layers, f *file, name string, known map[string]string, c *counter) {
	for _, s := range slices.Concat(textsOf(f), constantsOf(f, known)) {
		i := slices.IndexFunc(l.devices, func(device string) bool { return strings.EqualFold(s.text, device) })
		if i < 0 || strings.EqualFold(l.homes[name].group, l.devices[i]) {
			continue
		}
		c.add(f, s.line, "device "+l.devices[i], name+" names the device "+l.devices[i], "Let the device's own module or page say it.")
	}
}

func textsOf(f *file) []textAt {
	var out []textAt
	for _, tok := range f.tokens {
		if tok.kind == jsString {
			out = append(out, textAt{tok.value(), tok.line})
		}
	}
	if f.parsed == nil {
		return out
	}
	ast.Inspect(f.parsed, func(n ast.Node) bool {
		if s, ok := textIn(n); ok {
			out = append(out, textAt{s, f.lineAt(n.Pos())})
		}
		return true
	})
	return out
}

func textIn(n ast.Node) (string, bool) {
	lit, ok := n.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

func deviceConstants(t *tree, devices []string) map[string]string {
	known := map[string]string{}
	for _, f := range t.files {
		if f.parsed == nil || f.isTest() {
			continue
		}
		for _, d := range f.parsed.Decls {
			gen, ok := d.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				v := spec.(*ast.ValueSpec)
				for i, value := range v.Values {
					if s, ok := textIn(value); ok && slices.Contains(devices, strings.ToLower(s)) {
						known[f.dir()+"."+v.Names[i].Name] = strings.ToLower(s)
					}
				}
			}
		}
	}
	return known
}

func constantsOf(f *file, known map[string]string) []textAt {
	if f.parsed == nil {
		return nil
	}
	dirs := importsOf(f)
	var out []textAt
	other := map[*ast.Ident]bool{}
	ast.Inspect(f.parsed, func(n ast.Node) bool {
		name := ""
		switch n := n.(type) {
		case *ast.ValueSpec:
			for _, id := range n.Names {
				other[id] = true
			}
		case *ast.SelectorExpr:
			other[n.Sel] = true
			if id, ok := n.X.(*ast.Ident); ok && dirs[id.Name] != "" {
				name = dirs[id.Name] + "." + n.Sel.Name
			}
		case *ast.Ident:
			if !other[n] {
				name = f.dir() + "." + n.Name
			}
		}
		if device := known[name]; device != "" {
			out = append(out, textAt{device, f.lineAt(n.Pos())})
		}
		return true
	})
	return out
}

func importsOf(f *file) map[string]string {
	dirs := map[string]string{}
	for _, imp := range f.parsed.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		dir, ours := strings.CutPrefix(p, modulePath)
		if !ours {
			continue
		}
		name := path.Base(dir)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		dirs[name] = dir
	}
	return dirs
}
