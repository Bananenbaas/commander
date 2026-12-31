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

type ReportFile interface {
	io.WriteCloser
	Prepend(summary []byte) error
}

type report struct {
	w     ReportFile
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

func hidePersonal(s string, names []string) string { return hideNames(s, names, testtool.Scrub) }

func (sys System) words(s string) string {
	return clean(hideNames(printable(s), sys.Personal, testtool.Typed))
}

const nameMark = "\x00"

func hideNames(s string, names []string, hideOthers func(string) string) string {
	s = strings.ReplaceAll(s, nameMark, "")
	longest := func(a, b string) int { return cmp.Compare(len(b), len(a)) }
	for _, n := range slices.SortedFunc(slices.Values(names), longest) {
		if n = strings.TrimSpace(n); n != "" {
			s = hideName(s, n)
		}
	}
	return strings.ReplaceAll(hideOthers(s), nameMark, textNameLeftOut)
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
		b.WriteString(nameMark)
		last = at[1]
	}
	return b.String() + s[last:]
}

func inWord(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
}

func clean(s string) string {
	s = printable(s)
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

func (j *job) remember(s string) {
	if j.brief == nil {
		j.brief = make(map[int]string)
	}
	j.brief[j.next] = s
}

func (j *job) result(i int) string {
	s := j.results[i]
	if s == textNotTested && j.shown[i] {
		return textNotFinished
	}
	return s
}

func (r *runner) prependSummary() {
	if len(r.jobs) == 0 || r.rep.w == nil {
		return
	}
	var b strings.Builder
	b.WriteString("Summary\n")
	for _, j := range r.jobs {
		fmt.Fprintf(&b, "%s\n", j.label())
		for _, line := range j.highlights() {
			fmt.Fprintf(&b, "  %s\n", line)
		}
	}
	b.WriteString("\n")
	r.rep.failed(r.rep.w.Prepend([]byte(testtool.Scrub(b.String()))))
}

func (j *job) outcome() (short, step string) {
	switch {
	case !j.read:
		return textNotRead, textNotRead
	case j.unread != "":
		return fmt.Sprintf(textSkipped, j.unread, j.name), textNotRead
	case j.told == "":
		return textNotFinished, textNotFinished
	case j.silent:
		return j.told, textNotRead
	case j.asked:
		return j.told, textReadOnly
	}
	return j.told, j.told
}

func (j *job) highlights() []string {
	if !j.color {
		short, _ := j.outcome()
		if j.why == "" || !j.read {
			return []string{short}
		}
		lines := []string{"Lights skipped: " + j.why}
		if j.told == "" {
			lines = append(lines, short)
		}
		return lines
	}
	var lines, dark, skipped []string
	for i, z := range j.dev.Zones {
		s := j.result(i)
		switch {
		case s == textNotTested:
			skipped = append(skipped, z.Name)
		case z.EachColor && s == textDarkZone:
			dark = append(dark, strings.TrimPrefix(z.Name, "zone "))
		case j.brief[i] != "":
			lines = append(lines, j.brief[i])
		case z.AllZones:
			if s == textNoneTyped || strings.EqualFold(s, "none") {
				s = textDarkZone
			}
			lines = append(lines, "All zones at once: "+s)
		case z.Guide != nil:
			lines = append(lines, z.Name+": "+s)
		default:
			lines = append(lines, z.Name+": "+shortColor(s))
		}
	}
	if len(dark) > 0 {
		lines = append(lines, "Zones that stayed dark: "+strings.Join(dark, ", ")+".")
	}
	if len(skipped) > 0 {
		why := j.reason
		if why == "" {
			why = "the test ended early"
		}
		lines = append(lines, fmt.Sprintf(textSkipped, why, strings.Join(skipped, ", ")))
	}
	if j.lightsBack != "" {
		lines = append(lines, j.lightsBack)
	}
	return lines
}

func shortColor(s string) string {
	if before, connected, ok := strings.Cut(s, textConnectedIs); ok {
		return shortColor(before) + connectedShort(connected)
	}
	if before, after, ok := strings.Cut(s, "; "+fmt.Sprintf(textSecondForm, "")); ok {
		return shortColor(before) + ". Second try: " + shortColor(after)
	}
	s = strings.TrimPrefix(s, fmt.Sprintf(textSecondForm, ""))
	switch {
	case strings.HasPrefix(s, fmt.Sprintf(textAnswerRight, "")):
		return textColorsRight
	case strings.HasPrefix(s, textAnswerNone):
		return textDarkZone
	case strings.HasPrefix(s, textAnswerOther+": "):
		return strings.TrimPrefix(s, textAnswerOther+": ")
	case s == textNothingThere:
		return textEmptyChannel
	default:
		return s
	}
}

func deckBrief(name string, answers []string) string {
	if len(answers) == 0 {
		return textNotFinished
	}
	first := answers[0]
	switch name {
	case textDeckListens:
		return fmt.Sprintf(textDeckTry, first)
	case textDeckOne, textDeckLast:
		picture := textDeckRed
		if name == textDeckLast {
			picture = textDeckGreen
		}
		if first == textDeckNone {
			picture += ": " + textDeckBlank + "."
		} else if len(answers) >= 2 {
			picture += ": " + first + "; " + textDeckTurned + deckAnswerWord(strings.TrimPrefix(answers[1], textDeckTurned)) + "."
		}
		if name == textDeckOne && len(answers) > 1 {
			picture += fmt.Sprintf(textDeckWith, answers[len(answers)-1])
		}
		return picture
	default:
		question := map[string]string{
			textDeckDim:   textDeckDimmed,
			textDeckFull:  textDeckLit,
			textDeckReset: textDeckLogoSeen,
		}[name]
		return question + ": " + deckAnswerWord(first)
	}
}

func deckAnswerWord(answer string) string {
	switch answer {
	case "y":
		return textYes
	case "n":
		return textNo
	}
	return answer
}
