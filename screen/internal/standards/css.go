// SPDX-License-Identifier: GPL-2.0-or-later

package standards

import "strings"

type declaration struct {
	media    string
	selector string
	name     string
	value    string
	line     int
}

func parseCSS(code string) []declaration {
	var out []declaration
	var open []string
	line, from, fromLine := 1, 0, 1
	parens := 0
	take := func(to int) string {
		s := strings.Join(strings.Fields(code[from:to]), " ")
		from = to + 1
		return s
	}
	add := func(to int) {
		name, value, ok := strings.Cut(take(to), ":")
		if !ok || len(open) == 0 {
			return
		}
		d := declaration{name: strings.TrimSpace(name), value: strings.TrimSpace(value), line: fromLine}
		for _, o := range open {
			if strings.HasPrefix(o, "@") {
				d.media = strings.TrimSpace(d.media + " " + o)
			} else {
				d.selector = strings.TrimSpace(d.selector + " " + o)
			}
		}
		out = append(out, d)
	}
	for i := 0; i < len(code); i++ {
		if strings.TrimSpace(code[from:i]) == "" {
			fromLine = line
		}
		switch code[i] {
		case '"', '\'':
			i = stringEnd(code, i) - 1
		case '\n':
			line++
		case '(':
			parens++
		case ')':
			parens--
		case '{':
			open = append(open, take(i))
		case ';':
			if parens == 0 {
				add(i)
			}
		case '}':
			add(i)
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
		}
	}
	return out
}

func splitList(s string) []string { return splitAt(s, ',') }

func splitAt(s string, sep byte) []string {
	var out []string
	depth, from := 0, 0
	for i := range len(s) {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[from:i]))
				from = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[from:]))
}

func callIn(s, name string) (before, args, after string, ok bool) {
	i := strings.Index(s, name+"(")
	if i < 0 {
		return s, "", "", false
	}
	from, depth := i+len(name)+1, 1
	for j := from; j < len(s); j++ {
		switch s[j] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return s[:i], s[from:j], s[j+1:], true
			}
		}
	}
	return s, "", "", false
}
