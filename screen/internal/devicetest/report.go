// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

const wordsMax = 300

var errNotSaved = errors.New("devicetest: the report couldn't be saved")

type report struct {
	w     io.WriteCloser
	err   error
	cause error
}

func (r *report) failed(err error) {
	if err != nil && r.err == nil {
		r.err, r.cause = fmt.Errorf("%w: %w", errNotSaved, err), err
	}
}

func (r *report) line(format string, a ...any) {
	if r.w == nil {
		return
	}
	for l := range strings.SplitSeq(fmt.Sprintf(format, a...), "\n") {
		b := []byte(testtool.Scrub(l) + "\n")
		n, err := r.w.Write(b)
		if err == nil && n < len(b) {
			err = io.ErrShortWrite
		}
		r.failed(err)
	}
}

func (r *report) close() {
	if r.w == nil {
		return
	}
	r.failed(r.w.Close())
}

func hidePersonal(s string, names []string) string {
	longest := func(a, b string) int { return cmp.Compare(len(b), len(a)) }
	for _, n := range slices.SortedFunc(slices.Values(names), longest) {
		if n = strings.TrimSpace(n); n != "" {
			s = hideName(s, n)
		}
	}
	return testtool.Scrub(s)
}

func hideName(s, name string) string {
	var b strings.Builder
	last := 0
	for _, at := range regexp.MustCompile("(?i)"+regexp.QuoteMeta(name)).FindAllStringIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(s[:at[0]])
		after, _ := utf8.DecodeRuneInString(s[at[1]:])
		if inWord(before) || inWord(after) {
			continue
		}
		b.WriteString(s[last:at[0]])
		b.WriteString(textNameLeftOut)
		last = at[1]
	}
	return b.String() + s[last:]
}

func inWord(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(strings.TrimSpace(s)); len(r) > wordsMax {
		return string(r[:wordsMax])
	}
	return strings.TrimSpace(s)
}

func collectionLines(c device.HIDCollection) []string {
	place := ""
	if c.Interface >= 0 {
		place += fmt.Sprintf("interface %d, ", c.Interface)
	}
	if c.Number >= 0 {
		place += fmt.Sprintf("collection %d, ", c.Number)
	}
	out := []string{fmt.Sprintf("  %susage page %04x usage %04x, input %d, output %d, feature %d bytes",
		place, c.UsagePage, c.Usage, c.InputLen, c.OutputLen, c.FeatureLen)}
	for _, cp := range c.Caps {
		kind := "value"
		if cp.Button {
			kind = "buttons"
		}
		usage := fmt.Sprintf("usage %04x", cp.UsageMin)
		if cp.UsageMax != cp.UsageMin {
			usage = fmt.Sprintf("usages %04x to %04x", cp.UsageMin, cp.UsageMax)
		}
		l := fmt.Sprintf("    %s report %02x: %s, usage page %04x %s", cp.Kind, cp.ReportID, kind, cp.UsagePage, usage)
		if !cp.Button {
			l += fmt.Sprintf(", %d bits x %d", cp.BitSize, cp.Count)
		}
		out = append(out, l)
	}
	return out
}
