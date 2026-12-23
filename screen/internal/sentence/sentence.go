// SPDX-License-Identifier: GPL-2.0-or-later

// Package sentence makes the texts of a failure into sentences for the user:
// a lead sentence, then the reason as its own sentence.
package sentence

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Join joins a lead and the reason it failed as two sentences: the lead with
// a full stop, then the reason with its first letter capitalized and one full
// stop. Without a reason it is the lead alone.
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

// One makes s a sentence: a closing ":", ";" or "," is dropped, the first
// letter is capitalized when the first word is all lowercase letters, and a
// full stop ends it unless it ends in ".", "!" or "?" already. An empty s
// stays empty.
func One(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSpace(strings.TrimRight(s, ":;,"))
	if s == "" {
		return ""
	}
	// A name, a path, an identifier, a number or a quote at the start keeps
	// its case: only a plain lowercase word is capitalized.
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

// plainWord reports whether w is made of lowercase letters only.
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
