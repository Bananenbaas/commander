// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"strings"
	"unicode"
)

const maxAccents = 2

func isJoiner(r rune) bool { return r == 0x200c || r == 0x200d }

func isAccent(r rune) bool { return unicode.In(r, unicode.Mn, unicode.Me) }

func isUnseen(r rune) bool {
	const blankBraille = 0x2800
	return r == blankBraille || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) ||
		unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}

func cleanText(s string, max int) string {
	var out []rune
	accents := 0
	for _, r := range strings.TrimSpace(strings.ToValidUTF8(s, "")) {
		afterLetter := len(out) > 0 && !unicode.IsSpace(out[len(out)-1])
		switch {
		case isJoiner(r):
			if !afterLetter || isJoiner(out[len(out)-1]) {
				continue
			}
		case isUnseen(r):
			continue
		case isAccent(r):
			if accents++; !afterLetter || accents > maxAccents {
				continue
			}
		default:
			accents = 0
		}
		out = append(out, r)
	}
	text := []rune(strings.TrimFunc(string(out), func(r rune) bool { return unicode.IsSpace(r) || isJoiner(r) }))
	if len(text) > max {
		text = text[:max]
	}
	return strings.TrimRightFunc(string(text), isJoiner)
}
