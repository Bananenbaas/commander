// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"slices"
	"strings"
)

type jsKind int

const (
	jsWord jsKind = iota
	jsSign
	jsString
	jsPattern
	jsNumber
)

type jsToken struct {
	kind jsKind
	text string
	from int
	to   int
	line int
}

var beforePattern = []string{"return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do", "instanceof"}

func isWord(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

func scanJS(text string) ([]jsToken, string) {
	code := []byte(text)
	var out []jsToken
	line := 1
	for i := 0; i < len(text); {
		from := i
		kind := jsSign
		switch c := text[i]; {
		case strings.HasPrefix(text[i:], "//"):
			i = until(text, i, "\n")
			blank(code, from, i)
			continue
		case strings.HasPrefix(text[i:], "/*"):
			i = min(until(text, i+2, "*/")+2, len(text))
			blank(code, from, i)
			line += strings.Count(text[from:i], "\n")
			continue
		case c == '\n':
			line++
			i++
			continue
		case c == ' ' || c == '\t' || c == '\r':
			i++
			continue
		case c == '"' || c == '\'':
			kind, i = jsString, stringEnd(text, i)
		case c == '`':
			kind, i = jsString, templateEnd(text, i)
		case c == '/' && patternMayStart(out) && patternEnd(text, i) > 0:
			kind, i = jsPattern, patternEnd(text, i)
		case c >= '0' && c <= '9':
			kind = jsNumber
			for i < len(text) && (isWord(text[i]) || text[i] == '.') {
				i++
			}
		case isWord(c):
			kind = jsWord
			for i < len(text) && isWord(text[i]) {
				i++
			}
		case strings.HasPrefix(text[i:], "=>"):
			i += 2
		default:
			i++
		}
		out = append(out, jsToken{kind, text[from:i], from, i, line})
		line += strings.Count(text[from:i], "\n")
	}
	return out, string(code)
}

func until(text string, i int, end string) int {
	if n := strings.Index(text[min(i, len(text)):], end); n >= 0 {
		return i + n
	}
	return len(text)
}

func patternMayStart(before []jsToken) bool {
	if len(before) == 0 {
		return true
	}
	last := before[len(before)-1]
	switch last.kind {
	case jsSign:
		return last.text != ")" && last.text != "]" && last.text != "}"
	case jsWord:
		return slices.Contains(beforePattern, last.text)
	}
	return false
}

func patternEnd(text string, i int) int {
	class := false
	for i++; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '[':
			class = true
		case ']':
			class = false
		case '\n':
			return 0
		case '/':
			if class {
				continue
			}
			for i++; i < len(text) && isWord(text[i]); i++ {
			}
			return i
		}
	}
	return 0
}

func templateEnd(text string, i int) int {
	for i++; i < len(text); i++ {
		switch {
		case text[i] == '\\':
			i++
		case text[i] == '`':
			return i + 1
		case strings.HasPrefix(text[i:], "${"):
			i = placeEnd(text, i+2) - 1
		}
	}
	return len(text)
}

func placeEnd(text string, i int) int {
	for depth := 1; i < len(text); {
		switch text[i] {
		case '"', '\'':
			i = stringEnd(text, i)
			continue
		case '`':
			i = templateEnd(text, i)
			continue
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return len(text)
}

func (t jsToken) is(text string) bool { return t.kind != jsString && t.text == text }

func (t jsToken) value() string { return strings.Trim(t.text, "\"'`") }

func (f *file) scriptFunctions() []function {
	type open struct {
		name string
		to   int
	}
	var out []function
	var inside []open
	for i, tok := range f.tokens {
		for len(inside) > 0 && tok.from >= inside[len(inside)-1].to {
			inside = inside[:len(inside)-1]
		}
		if !tok.is("function") && !tok.is("=>") {
			continue
		}
		brace := f.bodyOf(i)
		if brace < 0 || f.wrapsTheFile(i) {
			continue
		}
		start := i
		if tok.is("=>") {
			start = f.arrowStart(i)
		}
		from, to := f.tokens[start].from, f.tokens[f.closing(brace)].to
		name := f.nameOf(i, start)
		if name == "" {
			name = "a function at the top"
			if len(inside) > 0 {
				name = "a function inside " + strings.TrimPrefix(inside[len(inside)-1].name, "a function inside ")
			}
		}
		out = append(out, function{name, f.tokens[start].line, codeLines(f.code[from:to])})
		inside = append(inside, open{name, to})
	}
	return out
}

func (f *file) wrapsTheFile(i int) bool {
	if i == 0 || !f.tokens[i-1].is("(") || i > 1 && !f.tokens[i-2].is(";") {
		return false
	}
	after := f.tokens[f.closing(f.bodyOf(i))+1:]
	return !slices.ContainsFunc(after, func(t jsToken) bool { return t.kind != jsSign })
}

func (f *file) bodyOf(i int) int {
	if f.tokens[i].is("function") {
		for i++; i < len(f.tokens) && !f.tokens[i].is("("); i++ {
		}
		if i < len(f.tokens) {
			i = f.closing(i)
		}
	}
	if i+1 < len(f.tokens) && f.tokens[i+1].is("{") {
		return i + 1
	}
	return -1
}

func (f *file) closing(i int) int {
	depth := 0
	for ; i < len(f.tokens); i++ {
		switch t := f.tokens[i]; {
		case t.is("(") || t.is("[") || t.is("{"):
			depth++
		case t.is(")") || t.is("]") || t.is("}"):
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(f.tokens) - 1
}

func (f *file) arrowStart(i int) int {
	if i--; !f.tokens[i].is(")") {
		return i
	}
	for depth := 0; i >= 0; i-- {
		if f.tokens[i].is(")") {
			depth++
		}
		if f.tokens[i].is("(") {
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return 0
}

func (f *file) nameOf(i, start int) string {
	if f.tokens[i].is("function") && f.tokens[i+1].kind == jsWord {
		return f.tokens[i+1].text
	}
	if start < 2 || !f.tokens[start-1].is("=") && !f.tokens[start-1].is(":") {
		return ""
	}
	return f.tokens[start-2].value()
}
