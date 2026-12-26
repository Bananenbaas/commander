// SPDX-License-Identifier: GPL-2.0-or-later

package picture

import (
	"errors"
	"image"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func fitKeyTitle(s Style) (string, string) {
	if ok, err := TitleFits(s); ok || err != nil {
		return s.Title, s.TitleSize
	}
	w, err := wordingOf(s)
	if err != nil {
		return s.Title, s.TitleSize
	}
	if !w.isShort(w.text, w.sizes[1]) {
		s.TitleSize = SizeSmall
		w.placement = placementOf(s)
	}
	return w.keyCut(), s.TitleSize
}

func (w wording) keyFits() (bool, error) {
	lines, err := w.keyLines()
	for _, line := range lines {
		line.face.Close()
	}
	if errors.Is(err, ErrTitleTooLong) {
		return false, nil
	}
	return err == nil, err
}

func (w wording) keyName(s Style) string {
	var title string
	if w.name != "" {
		title = w.choice()
	} else if name := w.atItsBreak(w.text); name != "" {
		title = name
	} else {
		title = w.ends(w.text)
	}
	s.Title = title
	if ok, _ := TitleFits(s); ok {
		return title
	}
	title, _ = CutTitle(s)
	return title
}

func (w wording) keyCut() string {
	text := w.text
	name := w.name
	if name != "" {
		name = w.cutName()
	} else if left, right := w.breakAt(text, w.sizes[1]); left != "" {
		name, text = left, right
	}
	for text = w.cut(text, w.sizes[1]); text != ""; text = w.cut(strings.TrimSpace(text), w.sizes[1]) {
		trial := w
		trial.name, trial.text = name, text
		if ok, _ := trial.keyFits(); ok {
			if name == "" {
				return text
			}
			return name + "\n" + text
		}
		text = dropLast(text)
	}
	return name
}

func dropLast(text string) string {
	_, n := utf8.DecodeLastRuneInString(text)
	return text[:len(text)-n]
}

func (w wording) breakAt(text string, px int) (string, string) {
	if len(text) > 256 || w.isShort(text, px) {
		return "", ""
	}
	words := strings.Fields(text)
	left, right, best := "", "", len(text)+1
	for i := 1; i < len(words); i++ {
		a, b := strings.Join(words[:i], " "), strings.Join(words[i:], " ")
		if !w.isShort(a, px) {
			break
		}
		if diff := max(len(a)-len(b), len(b)-len(a)); diff < best && w.isShort(b, px) {
			left, right, best = a, b, diff
		}
	}
	return left, right
}

func (w wording) keyLines() ([]titleLine, error) {
	if w.text == "" {
		return nil, nil
	}
	if w.name == "" {
		for px := min(w.sizes[0], 22); px >= w.sizes[1]; px-- {
			if w.isShort(w.text, px) {
				break
			}
			if top, bottom := w.breakAt(w.text, px); top != "" {
				if lines, err := w.keyStack([]string{top, bottom}, w.sizes); err == nil {
					return lines, nil
				}
				break
			}
		}
		return w.keyStack([]string{w.text}, w.over)
	}
	if top, bottom := w.breakAt(w.name, min(12, w.over[0])); top != "" {
		if lines, err := w.keyStack([]string{top, bottom, w.text}, w.over); err == nil {
			return lines, nil
		}
	}
	return w.keyStack([]string{w.name, w.text}, w.over)
}

func (w wording) keyStack(rows []string, label [2]int) ([]titleLine, error) {
	rooms := w.lineRooms(len(rows))
	last := len(rows) - 1
	value, px, err := w.keyLine(rows[last], w.sizes, rooms[last])
	if err != nil {
		return nil, err
	}
	if w.name != "" {
		label[0] = min(label[0], px-1)
	}
	lines := make([]titleLine, len(rows))
	lines[last] = value
	for i, name := range rows[:last] {
		line, _, err := w.keyLine(name, label, rooms[i])
		if err != nil {
			for _, l := range lines {
				if l.face != nil {
					l.face.Close()
				}
			}
			return nil, err
		}
		lines[i] = line
	}
	return lines, nil
}

func (w wording) keyLine(text string, sizes [2]int, room image.Rectangle) (titleLine, int, error) {
	for px := sizes[0]; px >= sizes[1]; px-- {
		face, err := newFace(w.font, px)
		if err != nil {
			return titleLine{}, 0, ErrBadFont
		}
		if fitting(face, text, w.wide) == len(text) {
			bounds, _ := font.BoundString(face, text)
			width, height := bounds.Max.X-bounds.Min.X, bounds.Max.Y-bounds.Min.Y
			x := (fixed.I(KeySide*ss) - width) / 2
			y := fixed.I((room.Min.Y+room.Max.Y)*ss)/2 - height/2
			if !w.frame.Empty() {
				y = min(y, fixed.I(keySafeSum*ss)-x-width-height)
			}
			if x >= fixed.I(room.Min.X*ss) && y >= fixed.I(room.Min.Y*ss) && y+height <= fixed.I(room.Max.Y*ss) {
				return titleLine{face, text, x - bounds.Min.X, y - bounds.Min.Y}, px, nil
			}
		}
		face.Close()
	}
	return titleLine{}, 0, ErrTitleTooLong
}
