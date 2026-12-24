// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"strings"
	"testing"
)

const testModule = `module github.com/Bananenbaas/commander/screen

require (
	github.com/BurntSushi/toml v1.6.0
	github.com/wailsapp/go-webview2 v1.0.23
	golang.org/x/image v0.48.0
	golang.org/x/sys v0.50.0
)

require golang.org/x/text v0.44.0 // indirect
`

func forbiddenFindings(t *testing.T, gomod string, files ...string) []string {
	t.Helper()
	tr := &tree{gomod: gomod}
	for i := 0; i < len(files); i += 2 {
		tr.files = append(tr.files, source(t, files[i], files[i+1]))
	}
	return worse(nil, checkForbidden(tr))
}

func TestNothingForbidden(t *testing.T) {
	license := "// " + licenseLine + "\n\n"
	expect(t, forbiddenFindings(t, testModule,
		"internal/a/a.go", license+"package a\n\nimport (\n\t\"github.com/Bananenbaas/commander/screen/internal/panics\"\n\t\"image/png\"\n)\n\nfunc f() {\n\tgo func() {\n\t\tdefer panics.Log()\n\t\tg()\n\t}()\n\tpanics.Go(g)\n\tpng.DecodeConfig(r)\n}\n",
		"internal/panics/a.go", license+"package panics\n\nfunc Go(f func()) {\n\tgo func() {\n\t\tdefer Log()\n\t\tf()\n\t}()\n}\n",
		"internal/picture/load.go", license+"package picture\n\nimport \"image/png\"\n\nvar x, _ = png.Decode(r)\n",
		"internal/a/a_test.go", license+"package a\n\nimport \"image/png\"\n\nfunc f() {\n\tgo g()\n\tpng.Decode(r)\n}\n",
		"web/a.js", "/* "+licenseLine+" */\n// innerHTML\n",
		"README.md", "A readme\n",
	))
}

func TestForbiddenPatterns(t *testing.T) {
	license := "// " + licenseLine + "\n\n"
	dash := string(rune(0x2014))
	expect(t, forbiddenFindings(t, testModule+"\nrequire example.com/fifth v1.0.0\n",
		"internal/a/a.go", license+"package a\n\nimport (\n\t\"C\"\n\t\"github.com/Bananenbaas/commander/screen/internal/panics\"\n)\n\nfunc f() {\n\tgo g()\n\tgo func() {\n\t\tg()\n\t\tdefer panics.Log()\n\t}()\n}\n",
		"internal/a/b.go", license+"package a\n\nimport \"image\"\n\nvar x, _, _ = image.Decode(r)\n",
		"internal/a/c.go", "package a\n",
		"web/a.js", "/* "+licenseLine+" */\nel.innerHTML = x;\nel[\"innerHTML\"] = x;\n",
		"web/b.js", "/* "+licenseLine+" */\nvar x = \"a "+dash+" b\";\nvar y = \"\\u2014\";\n",
		"README.md", "One\nTwo "+dash+" three\n",
	),
		"go.mod:12: go.mod requires example.com/fifth, a fifth library (rule 15).",
		"internal/a/a.go:6: cgo is used (rule 15).",
		"internal/a/a.go:11: a goroutine starts without the panic log 2 times (rule 15).",
		"internal/a/b.go:7: a picture is decoded without the size check (rule 15).",
		"internal/a/c.go:1: the license line is missing (rule 15).",
		"web/a.js:2: innerHTML is used 2 times (rule 15).",
		"web/b.js:2: an em dash is used 2 times (rule 15).",
		"README.md:2: an em dash is used (rule 15).",
	)
}

func TestForbiddenInAnotherForm(t *testing.T) {
	license := "// " + licenseLine + "\n\n"
	script := "/* " + licenseLine + " */\n"
	for code, want := range map[string]string{
		"import \"sync\"\n\nfunc a(f func()) { var wg sync.WaitGroup; wg.Go(f) }\n": "a goroutine starts without the panic log",
		"import \"time\"\n\nfunc a(f func()) { time.AfterFunc(1, f) }\n":            "a goroutine starts without the panic log",
		"import \"context\"\n\nfunc a(f func()) { context.AfterFunc(c, f) }\n":      "a goroutine starts without the panic log",
		"func Log() {}\n\nfunc a(f func()) { go func() { defer Log(); f() }() }\n":  "a goroutine starts without the panic log",
		"import p \"image/png\"\n\nfunc a() { p.Decode(r) }\n":                      "a picture is decoded without the size check",
		"import \"github.com/x/y\"\n\nvar a = y.B\n":                                "github.com/x/y is a fifth library",
	} {
		got := forbiddenFindings(t, testModule, "internal/a/a.go", license+"package a\n\n"+code)
		if len(got) != 1 || !strings.Contains(got[0], ": "+want+" (rule 15).") {
			t.Errorf("%s: %q", code, got)
		}
	}
	expect(t, forbiddenFindings(t, testModule, "internal/a/a.go", license+`package a

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/panics"
	"golang.org/x/image/draw"
)

func a(f func()) {
	time.AfterFunc(1, func() {
		defer panics.Log()
		f()
	})
	wg.Go(func() {
		defer panics.Log()
		f()
	})
	png.Decode(draw.Src)
}
`))
	for code, want := range map[string]string{
		`e.insertAdjacentHTML("beforeend", t);`: "insertAdjacentHTML is used",
		`e.outerHTML = t;`:                      "outerHTML is used",
		"f(`a ${e.innerHTML = s}`);":            "innerHTML is used",
		"if (s) /`/.test(s); e.innerHTML = s;":  "innerHTML is used",
		"document.write(t);":                    "document.write is used",
	} {
		got := forbiddenFindings(t, testModule, "web/a.js", script+code+"\n")
		if len(got) != 1 || !strings.HasPrefix(got[0], "web/a.js:2: "+want+" (rule 15).") {
			t.Errorf("%s: %q", code, got)
		}
	}
	expect(t, forbiddenFindings(t, testModule, "web/a.js", script+"file.write(t); var a = (b + c) / 2 / d;\n"))
}
