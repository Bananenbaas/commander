// SPDX-License-Identifier: GPL-2.0-or-later

package sentence

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func Join(lead, reason string) string {
	lead = strings.TrimSpace(lead)
	if !ends(lead) {
		lead += "."
	}
	reason = One(reason)
	if reason == "" {
		return lead
	}
	return lead + " " + reason
}

func One(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSpace(strings.TrimRight(s, ":;,"))
	if s == "" {
		return ""
	}
	first := s
	if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
		first = s[:i]
	}
	first = strings.TrimRight(first, ":,")
	if plainWord(first) {
		r, n := utf8.DecodeRuneInString(s)
		s = string(unicode.ToUpper(r)) + s[n:]
	}
	if !ends(s) {
		s += "."
	}
	return s
}

func plainWord(w string) bool {
	if w == "" {
		return false
	}
	for _, r := range w {
		if !unicode.IsLower(r) {
			return false
		}
	}
	return true
}

func ends(s string) bool {
	return strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?")
}
