// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import (
	"slices"
	"strings"
)

type styledText struct {
	textAt
	styles  []declaration
	selects bool
}

var selecting = []string{"querySelector", "querySelectorAll", "closest", "matches", "getElementById"}

func scriptStyles(f *file) []styledText {
	tokens := f.words()
	properties := map[int]string{}
	for i := range tokens {
		name, from := setsProperty(tokens, i)
		if name == "" {
			continue
		}
		for j := from; j < expressionEnd(tokens, from); j++ {
			properties[j] = name
		}
	}
	var out []styledText
	for i, run := range textRuns(tokens) {
		s := styledText{textAt: run}
		s.selects = i > 1 && tokens[i-1].is("(") && slices.Contains(selecting, tokens[i-2].text)
		switch name := properties[i]; name {
		case "":
		case "css-text", "style":
			s.styles = parseCSS("a{" + run.text + "}")
		default:
			s.styles = []declaration{{name: name, value: run.text}}
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b styledText) int { return a.line - b.line })
	return out
}

func setsProperty(tokens []jsToken, i int) (string, int) {
	at := func(n int) jsToken {
		if i+n < 0 || i+n >= len(tokens) {
			return jsToken{kind: jsSign}
		}
		return tokens[i+n]
	}
	tok := at(0)
	switch {
	case tok.kind == jsWord && at(1).is("=") && !at(2).is("=") && at(-1).is(".") && at(-2).is("style"):
		return kebab(tok.text), i + 2
	case tok.kind == jsString && at(1).is(",") && at(-1).is("(") && (at(-2).is("setProperty") || at(-2).is("setAttribute")):
		return tok.value(), i + 2
	case at(1).is(":") && (at(-1).is("{") || at(-1).is(",")) && colorsPart(kebab(tok.value())):
		return kebab(tok.value()), i + 2
	}
	return "", 0
}

func colorsPart(name string) bool {
	return slices.ContainsFunc(colorParts, func(p string) bool { return strings.Contains(name, p) })
}

func kebab(name string) string {
	var b strings.Builder
	for _, c := range name {
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('-')
			c += 'a' - 'A'
		}
		b.WriteRune(c)
	}
	return b.String()
}

func expressionEnd(tokens []jsToken, i int) int {
	for depth := 0; i < len(tokens); i++ {
		switch t := tokens[i]; {
		case t.is("(") || t.is("[") || t.is("{"):
			depth++
		case t.is(")") || t.is("]") || t.is("}"):
			if depth--; depth < 0 {
				return i
			}
		case depth == 0 && (t.is(",") || t.is(";")):
			return i
		}
	}
	return i
}

func textRuns(tokens []jsToken) map[int]textAt {
	out := map[int]textAt{}
	for i := 0; i < len(tokens); i++ {
		if tokens[i].kind != jsString {
			continue
		}
		start, text := i, tokens[i].value()
		for i+2 < len(tokens) && tokens[i+1].is("+") && tokens[i+2].kind == jsString {
			i += 2
			text += tokens[i].value()
		}
		out[start] = textAt{text, tokens[start].line}
	}
	return out
}
