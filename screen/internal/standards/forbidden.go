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
)

var (
	libraries = []string{
		"github.com/BurntSushi/toml", "github.com/wailsapp/go-webview2", "golang.org/x/image", "golang.org/x/sys",
	}
	decoders = []string{"image.Decode", "png.Decode", "jpeg.Decode", "gif.Decode", "gif.DecodeAll", "bmp.Decode", "tiff.Decode", "webp.Decode"}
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
		for _, tok := range f.tokens {
			if tok.kind != jsPattern && tok.value() == "innerHTML" {
				c.add(f, tok.line, "innerHTML", "innerHTML is used", "Build the element with el() and textContent.")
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
	for _, imp := range f.parsed.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == "C" {
			c.add(f, f.lineAt(imp.Pos()), "cgo", "cgo is used", "Use golang.org/x/sys; Commander builds without a C compiler.")
		}
	}
	if !f.isProduct() {
		return
	}
	ast.Inspect(f.parsed, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			if !logsItsPanic(n.Call) {
				c.add(f, f.lineAt(n.Pos()), "goroutine", "a goroutine starts without the panic log", "Start it with panics.Go, or begin it with defer panics.Log().")
			}
		case *ast.SelectorExpr:
			if id, ok := n.X.(*ast.Ident); ok && f.rel != pictureLoader && slices.Contains(decoders, id.Name+"."+n.Sel.Name) {
				c.add(f, f.lineAt(n.Pos()), "picture", "a picture is decoded without the size check", "Use picture.LoadPNG, LoadImage or DecodePNG.")
			}
		}
		return true
	})
}

func logsItsPanic(call *ast.CallExpr) bool {
	fn, ok := call.Fun.(*ast.FuncLit)
	if !ok || len(fn.Body.List) == 0 {
		return false
	}
	first, ok := fn.Body.List[0].(*ast.DeferStmt)
	if !ok {
		return false
	}
	switch log := first.Call.Fun.(type) {
	case *ast.SelectorExpr:
		id, ok := log.X.(*ast.Ident)
		return ok && id.Name == "panics" && log.Sel.Name == "Log"
	case *ast.Ident:
		return log.Name == "Log"
	}
	return false
}
