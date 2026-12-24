// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"strings"
	"testing"
)

func source(t *testing.T, rel, text string) *file {
	t.Helper()
	f, err := newFile(rel, []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestLinesCountWithoutCommentsAndBlankLines(t *testing.T) {
	for name, c := range map[string]struct {
		rel, text string
		want      int
	}{
		"go":              {"a.go", "// a\n\npackage a\n\n/* b\nb */\nvar x = 1 // c\n", 2},
		"go text":         {"a.go", "package a\n\nvar x = `// one\n\n/* two */`\n", 3},
		"go with returns": {"a.go", "// a\r\npackage a\r\n\r\nvar x = `a\r\nb` // c\r\n", 3},
		"js":              {"a.js", "/* a */\n\"use strict\";\n// b\n\nvar x = 1; // c\n/* d\n   d */ var y;\n", 3},
		"js text":         {"a.js", "var x = \"// no comment\";\nvar y = '/*';\nvar z = 1;\n", 3},
		"js pattern":      {"a.js", "var x = /[/*]\\/\\/\"/g;\nvar y = 4 / 2 / 1;\n// a\n", 2},
		"js template":     {"a.js", "var x = `// one ${ \"}\" }\n/* two */`;\n// a\n", 2},
		"css":             {"a.css", "/* a\n b */\na { color: red; } /* c */\n\nb::before { content: \"/*\"; }\nc { top: 0; }\n", 3},
		"html":            {"a.html", "<!-- a -->\n<!doctype html>\n<!-- b\n c -->\n<p>\"</p>\n", 2},
	} {
		if got := source(t, c.rel, c.text).lines(); got != c.want {
			t.Errorf("%s: %d lines, want %d", name, got, c.want)
		}
	}
}

func TestScriptFunctions(t *testing.T) {
	f := source(t, "a.js", `(function () {
  var A = 1;
  function one(a) {
    // a comment
    return function () { return "}"; };
  }
  var two = function () {

    return /[}]/;
  };
  api.three = (a) => {
    return a;
  };
  var o = {
    four: function (a) {
      return a;
    }
  };
  function outer() {
    function inner() {
      return 1;
    }
    list.forEach(function (x) {
      inner(x);
    });
  }
})();
`)
	got := map[string]int{}
	for _, fn := range f.functions() {
		got[fn.name] = fn.lines
	}
	want := map[string]int{"one": 3, "two": 3, "three": 3, "four": 3, "outer": 8, "inner": 3, "a function inside outer": 3, "a function inside one": 1}
	for name, lines := range want {
		if got[name] != lines {
			t.Errorf("%s has %d lines, want %d", name, got[name], lines)
		}
	}
	if len(got) != len(want) {
		t.Errorf("found %v", got)
	}
}

func TestGoFunctions(t *testing.T) {
	f := source(t, "a.go", "package a\n\nfunc one() {\n\t// a comment\n\n\ttwo()\n}\n\nfunc (s *T[K]) two() {}\n")
	got := f.functions()
	if len(got) != 2 || got[0].name != "one" || got[0].lines != 3 || got[0].line != 3 || got[1].name != "T.two" || got[1].lines != 1 {
		t.Errorf("found %+v", got)
	}
}

func TestSizes(t *testing.T) {
	long := func(before, line string, n int, after string) string {
		return before + strings.Repeat(line+"\n", n) + after
	}
	tree := &tree{files: []*file{
		source(t, "internal/a/a.go", long("package a\n", "var _ = 1", 600, "")),
		source(t, "internal/a/b.go", long("package a\n", "var _ = 1", 599, "")),
		source(t, "internal/a/a_test.go", long("package a\n", "var _ = 1", 1000, "")),
		source(t, "internal/a/b_test.go", long("package a\n", "var _ = 1", 999, "")),
		source(t, "internal/a/f.go", long("package a\nfunc f() {\n", "g()", 99, "}\nfunc g() {}\n")),
		source(t, "internal/a/f_test.go", long("package a\nfunc h() {\n", "g()", 200, "}\n")),
		source(t, "internal/a/table.go", long("package a\n", "var _ = 1", 700, "")),
		source(t, "internal/a/notable.go", long("package a\nfunc x() {}\n", "var _ = 1", 700, "")),
		source(t, "web/a.js", long("(function () {\nfunction f() {\n", "g();", 299, "}\nfunction g() {\n")+long("", "f();", 298, "}\n})();\n")),
		source(t, "web/a.css", long("", "a { top: 0; }", 601, "")),
	}, data: []string{"internal/a/table.go", "internal/a/notable.go"}}
	got := worse(nil, checkSizes(tree))
	want := []string{
		"internal/a/notable.go: it is listed as data and has functions (rule 3).",
		"internal/a/a.go: 601 lines without comments, and 600 is the most (rule 3).",
		"internal/a/a_test.go: 1001 lines without comments, and 1000 is the most (rule 3).",
		"internal/a/f.go:2: function f has 101 lines, and 100 is the most (rule 3).",
		"web/a.js: 603 lines without comments, and 600 is the most (rule 3).",
		"web/a.js:2: function f has 301 lines, and 300 is the most (rule 3).",
		"web/a.css: 601 lines without comments, and 600 is the most (rule 3).",
	}
	if len(got) != len(want) {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("got  %s\nwant %s", got[i], want[i])
		}
	}
}

func TestAFunctionHeldByAVariable(t *testing.T) {
	f := source(t, "a.go", "package a\n\nvar Big = func() int {\n\treturn 1\n}\n\nvar table = map[string]func(){\n\t\"a\": func() {},\n\t\"b\": func() {\n\t\tfunc() {}()\n\t},\n}\n")
	got := f.functions()
	if len(got) != 3 || got[0].name != "Big" || got[0].lines != 3 || got[0].line != 3 || got[1].name != "table" || got[2].name != "table" || got[2].lines != 3 {
		t.Errorf("found %+v", got)
	}
}

func TestScriptMethods(t *testing.T) {
	f := source(t, "a.js", `class A {
  constructor(a) {
    if (a) { b(a); }
  }
  static async load(a = {}) {
    return a;
  }
  get size() { return 1; }
}
var o = {
  draw() {
    while (x) { y(); }
  }
};
new B(a);
`)
	got := map[string]int{}
	for _, fn := range f.functions() {
		got[fn.name] = fn.lines
	}
	if len(got) != 4 || got["constructor"] != 3 || got["load"] != 3 || got["size"] != 1 || got["draw"] != 3 {
		t.Errorf("found %v", got)
	}
}

func TestDataFiles(t *testing.T) {
	tr := &tree{files: []*file{
		source(t, "internal/a/code.go", "package a\n\nvar big = func() {}\n"), source(t, "web/a.css", "a { top: 0; }\n"), source(t, "internal/a/table.go", "package a\n\nvar a = 1\n"),
	}, data: []string{"internal/a/code.go", "web/a.css", "internal/a/gone.go", "internal/a/table.go"}}
	findings := checkSizes(tr)
	got := worse(take(nil, findings, "x", "2026-12-24"), findings)
	expect(t, got,
		"internal/a/code.go: it is listed as data and has functions (rule 3).",
		"web/a.css: it is listed as data and is no Go file or script (rule 3).",
		"internal/a/gone.go: it is listed as data and is not there (rule 3).")
}
