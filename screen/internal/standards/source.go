// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type file struct {
	rel    string
	text   string
	code   string
	set    *token.FileSet
	parsed *ast.File
	tokens []jsToken
	places []jsToken
}

type tree struct {
	files  []*file
	data   []string
	layers string
	gomod  string
}

type function struct {
	name  string
	line  int
	lines int
}

var kinds = []string{".go", ".js", ".css", ".html", ".md", ".toml", ".txt"}

func loadTree(root string) (*tree, error) {
	var paths []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() && slices.Contains(kinds, path.Ext(d.Name())) {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	t := &tree{files: make([]*file, len(paths))}
	errs := make([]error, len(paths))
	var wg sync.WaitGroup
	for i, p := range paths {
		wg.Go(func() {
			b, err := os.ReadFile(p)
			if err != nil {
				errs[i] = err
				return
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				errs[i] = err
				return
			}
			t.files[i], errs[i] = newFile(filepath.ToSlash(rel), b)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	t.gomod = string(mod)
	return t, nil
}

func newFile(rel string, b []byte) (*file, error) {
	f := &file{rel: rel, text: strings.ReplaceAll(string(b), "\r\n", "\n")}
	f.code = f.text
	switch f.ext() {
	case ".go":
		f.set = token.NewFileSet()
		parsed, err := parser.ParseFile(f.set, rel, f.text, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return nil, err
		}
		f.parsed = parsed
		f.code = withoutGoComments(f.text)
	case ".js":
		f.tokens, f.places, f.code = scanJS(f.text)
	case ".css":
		f.code = withoutBlocks(f.text, "/*", "*/", true)
	case ".html":
		f.code = withoutBlocks(f.text, "<!--", "-->", false)
	}
	return f, nil
}

func (f *file) ext() string     { return path.Ext(f.rel) }
func (f *file) dir() string     { return path.Dir(f.rel) }
func (f *file) isTest() bool    { return strings.HasSuffix(f.rel, "_test.go") }
func (f *file) isProduct() bool { return !f.isTest() && f.dir() != "internal/standards" }

func (f *file) inWindow() bool { return strings.HasPrefix(f.rel, scriptDir+"/") }

func (f *file) scriptName() string { return strings.TrimPrefix(f.rel, scriptDir+"/") }

func (f *file) words() []jsToken { return slices.Concat(f.tokens, f.places) }

func (f *file) lineAt(pos token.Pos) int { return f.set.Position(pos).Line }

func (f *file) lines() int { return codeLines(f.code) }

func codeLines(code string) int {
	n := 0
	for line := range strings.Lines(code) {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func (f *file) functions() []function {
	if f.parsed == nil {
		return f.scriptFunctions()
	}
	var out []function
	add := func(name string, n ast.Node) {
		from, to := f.set.Position(n.Pos()), f.set.Position(n.End())
		out = append(out, function{name, from.Line, codeLines(f.code[from.Offset:to.Offset])})
	}
	for _, d := range f.parsed.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			add(goName(d), d)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				heldFunctions(spec, add)
			}
		}
	}
	return out
}

func heldFunctions(spec ast.Spec, add func(string, ast.Node)) {
	v, ok := spec.(*ast.ValueSpec)
	if !ok {
		return
	}
	for i, value := range v.Values {
		name := v.Names[min(i, len(v.Names)-1)].Name
		ast.Inspect(value, func(n ast.Node) bool {
			fn, is := n.(*ast.FuncLit)
			if is {
				add(name, fn)
			}
			return !is
		})
	}
}

func goName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	name := ""
	ast.Inspect(fn.Recv.List[0].Type, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && name == "" {
			name = id.Name
		}
		return name == ""
	})
	return name + "." + fn.Name.Name
}

func withoutGoComments(text string) string {
	src := []byte(text)
	out := bytes.Clone(src)
	set := token.NewFileSet()
	var s scanner.Scanner
	at := set.AddFile("", set.Base(), len(src))
	s.Init(at, src, nil, scanner.ScanComments)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return string(out)
		}
		if tok == token.COMMENT {
			blank(out, at.Offset(pos), at.Offset(pos)+len(lit))
		}
	}
}

func blank(b []byte, from, to int) {
	for i := from; i < to; i++ {
		if b[i] != '\n' {
			b[i] = ' '
		}
	}
}

func withoutBlocks(text, open, end string, strs bool) string {
	out := []byte(text)
	for i := 0; i < len(text); {
		if strs && (text[i] == '"' || text[i] == '\'') {
			i = stringEnd(text, i)
			continue
		}
		if !strings.HasPrefix(text[i:], open) {
			i++
			continue
		}
		stop := len(text)
		if n := strings.Index(text[i+len(open):], end); n >= 0 {
			stop = i + len(open) + n + len(end)
		}
		blank(out, i, stop)
		i = stop
	}
	return string(out)
}

func stringEnd(text string, i int) int {
	quote := text[i]
	for i++; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		case '\n':
			return i
		}
	}
	return len(text)
}
