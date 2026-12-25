// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"go/ast"
	"slices"
	"strconv"
	"strings"
)

const (
	emDash        = string(rune(0x2014))
	pictureLoader = "internal/picture/load.go"
	panicsPath    = modulePath + "internal/panics"
)

var (
	libraries = []string{
		"github.com/BurntSushi/toml", "github.com/wailsapp/go-webview2", "golang.org/x/image", "golang.org/x/sys",
	}
	decoders = []string{
		"image.Decode", "image/png.Decode", "image/jpeg.Decode", "image/gif.Decode", "image/gif.DecodeAll",
		"golang.org/x/image/bmp.Decode", "golang.org/x/image/tiff.Decode", "golang.org/x/image/webp.Decode",
	}
	delayed  = []string{"time.AfterFunc", "context.AfterFunc"}
	htmlSets = []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "setHTMLUnsafe", "createContextualFragment", "srcdoc", "document.write"}
	sources  = []string{".go", ".js", ".css", ".html"}
)

func checkForbidden(t *tree) []Finding {
	out := fifthLibrary(t.gomod)
	for _, f := range t.files {
		c := newCounter(15)
		c.perFile = true
		if f.parsed != nil {
			forbiddenGo(f, c)
		}
		words := f.words()
		for i, tok := range words {
			name := tok.value()
			if name == "write" && i > 1 && words[i-1].is(".") && words[i-2].is("document") {
				name = "document.write"
			}
			if tok.kind != jsPattern && slices.Contains(htmlSets, name) {
				c.add(f, tok.line, name, name+" is used", "Build the element with el() and textContent.")
			}
		}
		if slices.Contains(sources, f.ext()) && !hasLicense(f.text) {
			c.add(f, 1, "license line", "the license line is missing", "Start the file with "+licenseLine+" in a comment.")
		}
		emDashes(f, c)
		out = append(out, c.findings...)
	}
	return out
}

func fifthLibrary(gomod string) []Finding {
	c := newCounter(15)
	c.perFile = true
	inBlock := false
	for i, line := range strings.Split(strings.ReplaceAll(gomod, "\r\n", "\n"), "\n") {
		one, single := strings.CutPrefix(line, "require ")
		switch {
		case strings.HasPrefix(line, "require ("):
			inBlock = true
			continue
		case strings.HasPrefix(line, ")"):
			inBlock = false
		}
		words := strings.Fields(one)
		if !inBlock && !single || len(words) < 2 || strings.Contains(line, "// indirect") || slices.Contains(libraries, words[0]) {
			continue
		}
		c.add(&file{rel: "go.mod"}, i+1, "library "+words[0], "go.mod requires "+words[0]+", a fifth library", "Do without it, or get a yes for it first.")
	}
	return c.findings
}

func hasLicense(text string) bool {
	first, _, _ := strings.Cut(text, "\n")
	return strings.Contains(first, licenseLine)
}

func emDashes(f *file, c *counter) {
	line := 0
	for text := range strings.Lines(f.text) {
		line++
		n := strings.Count(text, emDash)
		if f.isProduct() && f.ext() != ".md" {
			n += strings.Count(strings.ToLower(text), `\u2014`) + strings.Count(text, "&mdash;")
		}
		for range n {
			c.add(f, line, "em dash", "an em dash is used", "Use a colon, a comma or a new sentence.")
		}
	}
}

func forbiddenGo(f *file, c *counter) {
	paths := map[string]string{}
	for _, imp := range f.parsed.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		paths[importName(imp)] = p
		if p == "C" {
			c.add(f, f.lineAt(imp.Pos()), "cgo", "cgo is used", "Use golang.org/x/sys; Commander builds without a C compiler.")
		}
		if isOutside(p) {
			c.add(f, f.lineAt(imp.Pos()), "library "+p, p+" is a fifth library", "Do without it, or get a yes for it first.")
		}
	}
	if !f.isProduct() {
		return
	}
	starts := func(at ast.Node, fn ast.Expr) {
		if !logsItsPanic(f, paths, fn) {
			c.add(f, f.lineAt(at.Pos()), "goroutine", "a goroutine starts without the panic log", "Start it with panics.Go, or begin it with defer panics.Log().")
		}
	}
	ast.Inspect(f.parsed, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			starts(n, n.Call.Fun)
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok || len(n.Args) == 0 {
				return true
			}
			name := fullName(paths, sel)
			if slices.Contains(delayed, name) || sel.Sel.Name == "Go" && len(n.Args) == 1 && name != panicsPath+".Go" {
				starts(n, n.Args[len(n.Args)-1])
			}
		case *ast.SelectorExpr:
			if f.rel != pictureLoader && slices.Contains(decoders, fullName(paths, n)) {
				c.add(f, f.lineAt(n.Pos()), "picture", "a picture is decoded without the size check", "Use picture.LoadPNG, LoadImage or DecodePNG.")
			}
		}
		return true
	})
}

func isOutside(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return strings.Contains(first, ".") && !strings.HasPrefix(importPath, modulePath) &&
		!slices.ContainsFunc(libraries, func(l string) bool { return strings.HasPrefix(importPath+"/", l+"/") })
}

func fullName(paths map[string]string, sel *ast.SelectorExpr) string {
	id, ok := sel.X.(*ast.Ident)
	if !ok || paths[id.Name] == "" {
		return ""
	}
	return paths[id.Name] + "." + sel.Sel.Name
}

func logsItsPanic(f *file, paths map[string]string, started ast.Expr) bool {
	fn, ok := started.(*ast.FuncLit)
	if !ok || len(fn.Body.List) == 0 {
		return false
	}
	first, ok := fn.Body.List[0].(*ast.DeferStmt)
	if !ok {
		return false
	}
	switch log := first.Call.Fun.(type) {
	case *ast.SelectorExpr:
		return fullName(paths, log) == panicsPath+".Log"
	case *ast.Ident:
		return log.Name == "Log" && modulePath+f.dir() == panicsPath
	}
	return false
}
