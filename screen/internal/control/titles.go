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
	PictureText bool     `json:"pictureText"`
	Device      string   `json:"device"`
	Frame       *bool    `json:"frame"`
	HideTitle   bool     `json:"hideTitle"`
	SymbolSize  *int     `json:"symbolSize"`
	TitleColor  *string  `json:"titleColor"`
	Symbol      string   `json:"symbol"`
	Title       string   `json:"title"`
	TitleX      *float64 `json:"titleX"`
	TitleY      *float64 `json:"titleY"`
	TitleOnKey  bool     `json:"titleOnKey"`
	TitleSize   string   `json:"titleSize"`
	Font        string   `json:"font"`
	Name        bool     `json:"name"`
}

func (s *Service) styleOf(t titleJSON) (picture.Style, error) {
	fb := layout.FileButton{
		Page: 1, Title: t.Title, TitleX: t.TitleX, TitleY: t.TitleY, TitleOnKey: t.TitleOnKey, TitleSize: t.TitleSize, Font: t.Font,
		Frame: t.Frame, HideTitle: t.HideTitle, SymbolSize: t.SymbolSize, TitleColor: t.TitleColor,
	}
	b, err := layout.PreviewButton(s.d.Dir, fb)
	b.Symbol = t.Symbol
	b.PictureText = t.PictureText
	style := b.Style(nil)
	if t.Device == devicePad {
		style = style.OnPad()
	}
	return style, err
}

func (s *Service) cutTitle(t titleJSON) (string, error) {
	style, err := s.styleOf(t)
	if err != nil {
		return "", err
	}
	return picture.CutTitle(style)
}

func (s *Service) fitName(t titleJSON) (title, size string, err error) {
	style, err := s.styleOf(t)
	if err != nil {
		return "", "", err
	}
	return picture.FitName(style)
}

func (s *Service) titleThatFits(b buttonJSON, device string) string {
	if b.Picture != "" && !b.PictureText || b.Plugin != "" || b.HideTitle {
		return b.Title
	}
	title, err := s.cutTitle(titleJSON{
		PictureText: b.PictureText, Device: device, Title: b.Title, TitleX: b.TitleX, TitleY: b.TitleY, TitleOnKey: b.TitleOnKey, TitleSize: b.TitleSize, Font: b.Font,
		Frame: b.Frame, Symbol: b.Symbol, SymbolSize: b.SymbolSize, TitleColor: b.TitleColor,
	})
	if err != nil || title == b.Title {
		return b.Title
	}
	if at := strings.LastIndex(title, " "); at > 0 && !strings.HasPrefix(b.Title[len(title):], " ") && !strings.Contains(title, "\n") {
		title = title[:at]
	}
	return strings.TrimSpace(title)
}

func cutToFit(b *layout.Button, onPad bool) bool {
	if b.Picture != "" && !b.PictureText || b.HideTitle {
		return false
	}
	style := b.Style(nil)
	if onPad {
		style = style.OnPad()
	}
	title, err := picture.CutTitle(style)
	if err != nil || title == b.Title {
		return false
	}
	b.Title = title
	return true
}
