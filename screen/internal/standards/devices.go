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
	named := slices.Concat(textsOf(f), constantsOf(f, known), scriptWords(f, l.devices))
	slices.SortStableFunc(named, func(a, b textAt) int { return a.line - b.line })
	for _, s := range named {
		for _, device := range devicesIn(s.text, l.devices) {
			if !strings.EqualFold(l.homes[name].group, device) {
				c.add(f, s.line, "device "+device, name+" names the device "+device, "Let the device's own module or page say it.")
			}
		}
	}
}

func devicesIn(text string, devices []string) []string {
	var out []string
	words := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" ,;|", r) })
	for _, word := range words {
		i := slices.IndexFunc(devices, func(device string) bool { return strings.EqualFold(word, device) })
		if i < 0 {
			return nil
		}
		out = append(out, devices[i])
	}
	return out
}

func scriptWords(f *file, devices []string) []textAt {
	tokens := f.words()
	var out []textAt
	held := map[int]string{}
	for i, tok := range tokens {
		if tok.kind != jsWord {
			continue
		}
		if len(devicesIn(tok.text, devices)) > 0 {
			out = append(out, textAt{tok.text, tok.line})
			continue
		}
		if device, end := heldDevice(tokens, i, devices); device != "" {
			for j := i + 1; j < end; j++ {
				if tokens[j].kind == jsWord && tokens[j].text == tok.text && !tokens[j-1].is(".") && !isKey(tokens, j) {
					held[j] = device
				}
			}
		}
	}
	for i, device := range held {
		out = append(out, textAt{device, tokens[i].line})
	}
	return out
}

func heldDevice(tokens []jsToken, i int, devices []string) (device string, end int) {
	if i == 0 || i+2 >= len(tokens) || !tokens[i+1].is("=") || tokens[i+2].kind != jsString {
		return "", 0
	}
	if !slices.Contains([]string{"var", "let", "const", ","}, tokens[i-1].text) {
		return "", 0
	}
	value := tokens[i+2 : expressionEnd(tokens, i+2)]
	if slices.ContainsFunc(value, func(t jsToken) bool { return t.kind != jsString && !t.is("+") }) {
		return "", 0
	}
	run := textRuns(value)[0]
	if len(devicesIn(run.text, devices)) == 0 {
		return "", 0
	}
	return run.text, blockEnd(tokens, i)
}

func isKey(tokens []jsToken, i int) bool {
	return i+1 < len(tokens) && tokens[i+1].is(":") && (tokens[i-1].is("{") || tokens[i-1].is(","))
}

func blockEnd(tokens []jsToken, i int) int {
	depth := 0
	for ; i < len(tokens); i++ {
		if tokens[i].is("{") {
			depth++
		}
		if tokens[i].is("}") {
			if depth--; depth < 0 {
				return i
			}
		}
	}
	return i
}

func textsOf(f *file) []textAt {
	var out []textAt
	if f.parsed == nil {
		tokens := f.words()
		runs := textRuns(tokens)
		for i, tok := range tokens {
			if run, ok := runs[i]; ok && run.text != tok.value() {
				out = append(out, run)
			}
			if tok.kind == jsString {
				out = append(out, textAt{tok.value(), tok.line})
			}
		}
		return out
	}
	inner := map[ast.Node]bool{}
	ast.Inspect(f.parsed, func(n ast.Node) bool {
		if sum, ok := n.(*ast.BinaryExpr); ok {
			inner[ast.Unparen(sum.X)], inner[ast.Unparen(sum.Y)] = true, true
		}
		_, piece := n.(*ast.BasicLit)
		if s, ok := textIn(n); ok && (piece || !inner[n]) {
			out = append(out, textAt{s, f.lineAt(n.Pos())})
		}
		return true
	})
	return out
}

func textIn(n ast.Node) (string, bool) {
	switch n := n.(type) {
	case *ast.BasicLit:
		s, err := strconv.Unquote(n.Value)
		return s, n.Kind == token.STRING && err == nil
	case *ast.BinaryExpr:
		a, one := textIn(ast.Unparen(n.X))
		b, two := textIn(ast.Unparen(n.Y))
		return a + b, n.Op == token.ADD && one && two
	}
	return "", false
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
					if s, ok := textIn(ast.Unparen(value)); ok && slices.Contains(devices, strings.ToLower(s)) {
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
		dirs[importName(imp)] = dir
	}
	return dirs
}

func importName(imp *ast.ImportSpec) string {
	if imp.Name != nil {
		return imp.Name.Name
	}
	p, _ := strconv.Unquote(imp.Path.Value)
	return path.Base(p)
}
