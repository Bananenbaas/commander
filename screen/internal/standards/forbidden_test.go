// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import "testing"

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
		"internal/a/a.go", license+"package a\n\nimport \"example/internal/panics\"\n\nfunc f() {\n\tgo func() {\n\t\tdefer panics.Log()\n\t\tg()\n\t}()\n\tpanics.Go(g)\n\tpng.DecodeConfig(r)\n}\n",
		"internal/panics/a.go", license+"package panics\n\nfunc Go(f func()) {\n\tgo func() {\n\t\tdefer Log()\n\t\tf()\n\t}()\n}\n",
		"internal/picture/load.go", license+"package picture\n\nvar x, _ = png.Decode(r)\n",
		"internal/a/a_test.go", license+"package a\n\nfunc f() {\n\tgo g()\n\tpng.Decode(r)\n}\n",
		"web/a.js", "/* "+licenseLine+" */\n// innerHTML\n",
		"README.md", "A readme\n",
	))
}

func TestForbiddenPatterns(t *testing.T) {
	license := "// " + licenseLine + "\n\n"
	dash := string(rune(0x2014))
	expect(t, forbiddenFindings(t, testModule+"\nrequire example.com/fifth v1.0.0\n",
		"internal/a/a.go", license+"package a\n\nimport \"C\"\n\nfunc f() {\n\tgo g()\n\tgo func() {\n\t\tg()\n\t\tdefer panics.Log()\n\t}()\n}\n",
		"internal/a/b.go", license+"package a\n\nvar x, _, _ = image.Decode(r)\n",
		"internal/a/c.go", "package a\n",
		"web/a.js", "/* "+licenseLine+" */\nel.innerHTML = x;\nel[\"innerHTML\"] = x;\n",
		"web/b.js", "/* "+licenseLine+" */\nvar x = \"a "+dash+" b\";\nvar y = \"\\u2014\";\n",
		"README.md", "One\nTwo "+dash+" three\n",
	),
		"go.mod:12: go.mod requires example.com/fifth, a fifth library (rule 15).",
		"internal/a/a.go:5: cgo is used (rule 15).",
		"internal/a/a.go:8: a goroutine starts without the panic log 2 times (rule 15).",
		"internal/a/b.go:5: a picture is decoded without the size check (rule 15).",
		"internal/a/c.go:1: the license line is missing (rule 15).",
		"web/a.js:2: innerHTML is used 2 times (rule 15).",
		"web/b.js:2: an em dash is used 2 times (rule 15).",
		"README.md:2: an em dash is used (rule 15).",
	)
}
