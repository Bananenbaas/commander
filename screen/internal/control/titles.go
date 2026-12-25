// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"errors"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

const titleTooLongText = "This text doesn't fit on the button. Shorten it."

var errTitleTooLong = errors.New("this text doesn't fit on the button")

func errorAt(page, position int, fe *layout.FieldError) buttonErrorOut {
	message := fe.Error()
	if errors.Is(fe, picture.ErrTitleTooLong) {
		message = titleTooLongText
	}
	return buttonErrorOut{page, position, fe.Field, fe.Step, message}
}

type titleJSON struct {
	Title     string   `json:"title"`
	TitleX    *float64 `json:"titleX"`
	TitleY    *float64 `json:"titleY"`
	TitleSize string   `json:"titleSize"`
	Font      string   `json:"font"`
}

func (s *Service) cutTitle(t titleJSON) (string, error) {
	b, err := layout.PreviewButton(s.d.Dir, layout.FileButton{Page: 1, Title: t.Title, TitleX: t.TitleX, TitleY: t.TitleY, TitleSize: t.TitleSize, Font: t.Font})
	if err != nil {
		return "", err
	}
	return picture.CutTitle(b.Style(nil))
}

func (s *Service) titleThatFits(b buttonJSON) string {
	if b.Picture != "" || b.Plugin != "" {
		return b.Title
	}
	title, err := s.cutTitle(titleJSON{b.Title, b.TitleX, b.TitleY, b.TitleSize, b.Font})
	if err != nil || title == b.Title {
		return b.Title
	}
	if at := strings.LastIndex(title, " "); at > 0 && !strings.HasPrefix(b.Title[len(title):], " ") && !strings.Contains(title, "\n") {
		title = title[:at]
	}
	return strings.TrimSpace(title)
}

func cutToFit(b *layout.Button) bool {
	if b.Picture != "" {
		return false
	}
	title, err := picture.CutTitle(b.Style(nil))
	if err != nil || title == b.Title {
		return false
	}
	b.Title = title
	return true
}
