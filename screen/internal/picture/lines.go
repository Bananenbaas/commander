// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	tallest = "\u00c9g"
)

type titleLine struct {
	face font.Face
	text string
	x, y fixed.Int26_6
}

type wording struct {
	font       *opentype.Font
	name, text string
	placement
}

func splitTitle(title string) (name, text string) {
	if !strings.Contains(title, "\n") {
		return "", title
	}
	var lines []string
	for line := range strings.SplitSeq(title, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	switch len(lines) {
	case 0:
		return "", ""
	case 1:
		return "", lines[0]
	}
	return lines[0], strings.Join(lines[1:], " ")
}

func wordingOf(s Style) (wording, error) {
	size := s.TitleSize
	if size == "" {
		size = SizeMedium
	}
	if !ValidSize(size) {
		return wording{}, fmt.Errorf("picture: unknown title size %q", s.TitleSize)
	}
	f, err := LoadFont(s.Font)
	if err != nil {
		return wording{}, err
	}
	w := wording{font: f, placement: placementOf(s)}
	w.name, w.text = splitTitle(s.Title)
	if s.Shape == DisplayPad {
		return w, nil
	}
	if w.name == "" {
		w.wide = titleMaxW
	}
	if w.middle {
		w.wrap()
	}
	return w, nil
}

func (w wording) fits(text string, px int) (bool, error) {
	fc, _, err := w.face(text, px, px)
	if errors.Is(err, ErrTitleTooLong) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, fc.Close()
}

func (w wording) face(text string, most, least int) (font.Face, int, error) {
	for px := most; px >= least; px-- {
		fc, err := newFace(w.font, px)
		if err != nil {
			return nil, 0, ErrBadFont
		}
		if fitting(fc, text, w.wide) == len(text) {
			return fc, px, nil
		}
		fc.Close()
	}
	return nil, 0, ErrTitleTooLong
}

func TitleFits(s Style) (bool, error) {
	if s.HideTitle || s.Title == "" {
		return true, nil
	}
	w, err := wordingOf(s)
	if err != nil {
		return false, err
	}
	if s.Shape == DisplayPad {
		return w.keyFits()
	}
	name, err := w.fits(w.name, w.over[1])
	if err != nil {
		return false, err
	}
	text, err := w.fits(w.text, w.sizes[1])
	return name && text, err
}

func FitTitle(s Style) (title, size string) {
	if s.Shape == DisplayPad {
		return fitKeyTitle(s)
	}
	if ok, err := TitleFits(s); ok || err != nil {
		return s.Title, s.TitleSize
	}
	w, err := wordingOf(s)
	if err != nil {
		return s.Title, s.TitleSize
	}
	if ok, err := w.fits(w.text, w.sizes[1]); err != nil || !ok {
		s.TitleSize = SizeSmall
		w.placement = placementOf(s)
		if w.name == "" {
			w.wide = titleMaxW
		}
	}
	text := w.cut(w.text, w.sizes[1])
	if w.name == "" {
		return text, s.TitleSize
	}
	return w.cutName() + "\n" + text, s.TitleSize
}

func CutTitle(s Style) (string, error) {
	if ok, err := TitleFits(s); ok || err != nil {
		return s.Title, err
	}
	w, err := wordingOf(s)
	if err != nil {
		return "", err
	}
	if s.Shape == DisplayPad {
		return w.keyCut(), nil
	}
	if w.name != "" {
		return w.cutName() + "\n" + w.cut(w.text, w.sizes[1]), nil
	}
	return w.cut(w.text, w.sizes[1]), nil
}

func FitName(s Style) (title, size string, err error) {
	sizes := []string{s.TitleSize}
	if s.TitleSize == "" {
		sizes = append(sizes, SizeSmall)
	}
	for _, s.TitleSize = range sizes {
		if ok, err := TitleFits(s); ok || err != nil {
			return s.Title, s.TitleSize, err
		}
	}
	w, err := wordingOf(s)
	if err != nil {
		return s.Title, s.TitleSize, err
	}
	if s.Shape == DisplayPad {
		return w.keyName(s), s.TitleSize, nil
	}
	if w.name != "" {
		return w.choice(), s.TitleSize, nil
	}
	s.Title = w.text
	var all []wording
	for _, size := range sizes {
		trial := s
		trial.Title, trial.TitleSize = "-\n-", size
		w, err := wordingOf(trial)
		if err != nil {
			return s.Title, s.TitleSize, err
		}
		all = append(all, w)
	}
	for _, split := range []func(wording, string) string{wording.atItsBreak, wording.halves} {
		for i, w := range all {
			if title = split(w, s.Title); title != "" {
				return title, sizes[i], nil
			}
		}
	}
	return all[len(all)-1].ends(s.Title), s.TitleSize, nil
}

const nameEnd = ": "

func (w wording) isShort(text string, px int) bool { return w.cut(text, px) == text }

func (w wording) isBoth(start, end string) bool {
	return w.isShort(start, w.over[1]) && w.isShort(end, w.sizes[1])
}

func (w wording) atItsBreak(name string) string {
	if start, end, ok := strings.Cut(name, nameEnd); ok && w.isBoth(start, end) {
		return start + "\n" + end
	}
	if start, end, ok := strings.Cut(name, " ("); ok && w.isBoth(start, "("+end) {
		return start + "\n(" + end
	}
	return ""
}

func (w wording) halves(name string) string {
	words, best, least := strings.Fields(name), "", 0
	for i := 1; i < len(words); i++ {
		start, end := strings.Join(words[:i], " "), strings.Join(words[i:], " ")
		if !w.isShort(start, w.over[1]) {
			break
		}
		if off := max(len(start)-len(end), len(end)-len(start)); w.isShort(end, w.sizes[1]) && (best == "" || off < least) {
			best, least = start+"\n"+end, off
		}
	}
	return best
}

func (w wording) ends(name string) string {
	start, rest, ok := strings.Cut(name, nameEnd)
	words := strings.Fields(rest)
	if !ok || len(words) == 0 || !w.isShort(start, w.over[1]) {
		if words = strings.Fields(name); len(words) < 2 {
			return w.cut(strings.TrimSpace(name), w.sizes[1])
		}
		start, words = w.cut(words[0], w.over[1]), words[1:]
		for len(words) > 1 && w.isShort(start+" "+words[0], w.over[1]) {
			start, words = start+" "+words[0], words[1:]
		}
	}
	return start + "\n" + w.lastWords("", words)
}

func (w wording) choice() string {
	words := strings.Fields(w.text)
	start := words[0] + " "
	switch {
	case w.isShort(w.text, w.sizes[1]) || len(words) == 1:
		return w.cutName() + "\n" + w.cut(w.text, w.sizes[1])
	case w.isShort(start+words[len(words)-1], w.sizes[1]):
		return w.cutName() + "\n" + w.lastWords(start, words[1:])
	}
	return w.ends(w.text)
}

func (w wording) lastWords(start string, words []string) string {
	last := len(words) - 1
	end := w.cut(words[last], w.sizes[1])
	for i := last - 1; i >= 0 && w.isShort(start+words[i]+" "+end, w.sizes[1]); i-- {
		end = words[i] + " " + end
	}
	return start + end
}

func fitting(face font.Face, text string, wide int) (most int) {
	at, end, before := int64(0), int64(fixed.I(wide*ss)), rune(-1)
	for i := 0; i < len(text) && at <= 4*end; {
		c, size := utf8.DecodeRuneInString(text[i:])
		i += size
		if before >= 0 {
			at += int64(face.Kern(before, c))
		}
		step, _ := face.GlyphAdvance(c)
		at += int64(step)
		before = c
		if at <= end {
			most = i
		}
	}
	return most
}

func (w wording) cut(text string, px int) string {
	fc, err := newFace(w.font, px)
	if err != nil {
		return text
	}
	defer fc.Close()
	return text[:fitting(fc, text, w.wide)]
}

func (w wording) cutName() string {
	name := w.cut(w.name, w.over[1])
	if name == w.name || strings.HasPrefix(w.name[len(name):], " ") {
		return strings.TrimSpace(name)
	}
	if at := strings.LastIndex(name, " "); at > 0 {
		return strings.TrimSpace(name[:at])
	}
	return name
}

func titleLines(s Style) ([]titleLine, error) {
	w, err := wordingOf(s)
	switch {
	case err != nil:
		return nil, err
	case w.text == "":
		return nil, nil
	case s.Shape == DisplayPad:
		lines, err := w.keyLines()
		if err == nil && w.at.Set {
			w.moveTo(lines)
		}
		return lines, err
	case w.name == "":
		return w.oneLine(s)
	case w.middle:
		return w.centered()
	}
	return w.twoLines(s)
}

func capHeight(face font.Face) fixed.Int26_6 {
	if capH := face.Metrics().CapHeight; capH > 0 {
		return capH
	}
	return face.Metrics().Ascent * 7 / 10
}

func (w wording) oneLine(s Style) ([]titleLine, error) {
	face, _, err := w.face(w.text, w.sizes[0], w.sizes[1])
	if err != nil {
		return nil, err
	}
	wide := font.MeasureString(face, w.text)
	centerY := fixed.I(w.titleY * ss)
	x := (fixed.I(W*ss) - wide) / 2
	if w.at.Set {
		x = alongside(w.at.X, W) - wide/2
		centerY = alongside(w.at.Y, H)
	}
	y := centerY + capHeight(face)/2
	if s.NoFrame || w.at.Set || (s.TitleSize != "" && s.TitleSize != SizeMedium) || (s.Font != "" && s.Font != DefaultFont) {
		ink, _ := font.BoundString(face, w.text)
		x = keepInside(x, ink.Min.X, ink.Max.X, fixed.I(W*ss))
		y = keepInside(y, ink.Min.Y, ink.Max.Y, fixed.I(H*ss))
	}
	return []titleLine{{face, w.text, x, y}}, nil
}

func alongside(part float64, whole int) fixed.Int26_6 {
	return fixed.Int26_6(math.Round(clamp01(part) * float64(whole) * ss * 64))
}

type twoSlots struct {
	most, over                   int
	name, gap, text, above, deep fixed.Int26_6
}

func (t twoSlots) caps() fixed.Int26_6 { return t.name + t.gap + t.text }

func (w wording) slots(most int) (twoSlots, error) {
	t := twoSlots{most: most, over: max(w.over[0]*most/w.sizes[0], w.over[1])}
	name, err := newFace(w.font, t.over)
	if err != nil {
		return t, ErrBadFont
	}
	defer name.Close()
	text, err := newFace(w.font, t.most)
	if err != nil {
		return t, ErrBadFont
	}
	defer text.Close()
	t.name, t.text = capHeight(name), capHeight(text)
	t.gap = t.name * 2 / 5
	high, _ := font.BoundString(name, tallest)
	low, _ := font.BoundString(text, tallest)
	t.above, t.deep = max(-high.Min.Y-t.name, 0), max(low.Max.Y, 0)
	return t, nil
}

func (w wording) twoLines(s Style) ([]titleLine, error) {
	const outline = 2 * outlineR
	t, err := w.slots(w.sizes[0])
	for px := w.sizes[0] - 1; err == nil && !w.at.Set && px >= w.sizes[1] && t.above+t.caps()+t.deep > fixed.I((H-w.twoTop-outline)*ss); px-- {
		t, err = w.slots(px)
	}
	if err != nil {
		return nil, err
	}
	text, px, err := w.face(w.text, t.most, w.sizes[1])
	if err != nil {
		return nil, err
	}
	name, _, err := w.face(w.name, min(t.over, px-1), w.over[1])
	if err != nil {
		return nil, err
	}

	x := fixed.I(W*ss) / 2
	y := fixed.I((w.twoTop+H)*ss)/2 + (t.above-t.caps()-t.deep)/2
	if w.at.Set {
		x = alongside(w.at.X, W)
		y = alongside(w.at.Y, H) - t.caps()/2
	}
	lines := []titleLine{
		{name, w.name, 0, (t.name + capHeight(name)) / 2},
		{text, w.text, 0, t.name + t.gap + (t.text+capHeight(text))/2},
	}
	left, right, top, bottom := fixed.Int26_6(0), fixed.Int26_6(0), -t.above, t.caps()+t.deep
	for i, l := range lines {
		ink, wide := font.BoundString(l.face, l.text)
		lines[i].x = -wide / 2
		left, right = min(left, ink.Min.X-wide/2), max(right, ink.Max.X-wide/2)
		top, bottom = min(top, ink.Min.Y+l.y), max(bottom, ink.Max.Y+l.y)
	}
	x = keepInside(x, left, right, fixed.I(W*ss))
	y = keepInside(y, top, bottom, fixed.I(H*ss))
	for i := range lines {
		lines[i].x += x
		lines[i].y += y
	}
	return lines, nil
}
