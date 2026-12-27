// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/action"
	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

type rawButton struct {
	Page        *int     `toml:"page"`
	Position    *int     `toml:"position"`
	Title       string   `toml:"title"`
	TitleX      *float64 `toml:"title_x"`
	TitleY      *float64 `toml:"title_y"`
	TitleOnKey  bool     `toml:"title_on_key"`
	TitleSize   string   `toml:"title_size"`
	Frame       *bool    `toml:"frame"`
	HideTitle   bool     `toml:"hide_title"`
	SymbolSize  *int     `toml:"symbol_size"`
	TitleColor  *string  `toml:"title_color"`
	Font        string   `toml:"font"`
	Label       string   `toml:"label"`
	Color       string   `toml:"color"`
	Symbol      string   `toml:"symbol"`
	Picture     string   `toml:"picture"`
	PictureText bool     `toml:"picture_text"`
	PictureZoom *float64 `toml:"picture_zoom"`
	PictureX    *float64 `toml:"picture_x"`
	PictureY    *float64 `toml:"picture_y"`
	Action      []string `toml:"action"`
	Mode        string   `toml:"mode"`
	State       string   `toml:"state"`
	Confirm     string   `toml:"confirm"`
	ConfirmOff  []string `toml:"confirm_off"`

	Plugin      string  `toml:"plugin"`
	PluginValue string  `toml:"plugin_value"`
	PluginText  *string `toml:"plugin_text"`
}

func rawOf(b FileButton) rawButton {
	page, pos := b.Page, b.Position
	return rawButton{
		Page: &page, Position: &pos, Title: b.Title,
		TitleX: b.TitleX, TitleY: b.TitleY, TitleOnKey: b.TitleOnKey, TitleSize: b.TitleSize, Font: b.Font,
		Frame: b.Frame, HideTitle: b.HideTitle, SymbolSize: b.SymbolSize, TitleColor: b.TitleColor,
		Label: b.Label, Color: b.Color, Symbol: b.Symbol, Picture: b.Picture,
		PictureText: b.PictureText, PictureZoom: b.PictureZoom, PictureX: b.PictureX, PictureY: b.PictureY,
		Action: b.Action, Mode: b.Mode, State: b.State, Confirm: b.Confirm, ConfirmOff: b.ConfirmOff,
		Plugin: b.Plugin, PluginValue: b.PluginValue, PluginText: b.PluginText,
	}
}

func saysNothing(rb rawButton) bool { return rb.PluginText == nil || *rb.PluginText == "" }

func pluginValue(rb rawButton) (*PluginValue, error) {
	if rb.Plugin == "" && rb.PluginValue == "" && saysNothing(rb) {
		return nil, nil
	}
	if !action.ValidID(rb.Plugin) {
		return nil, fieldErr("plugin", fmt.Errorf("plugin %q: a plugin is named by its folder: letters, digits, - and _", rb.Plugin))
	}
	if !action.ValidID(rb.PluginValue) {
		return nil, fieldErr("plugin", fmt.Errorf("plugin_value %q: a value id is letters, digits, - and _", rb.PluginValue))
	}
	text := ValueMark
	if !saysNothing(rb) {
		text = *rb.PluginText
	}
	if n := len([]rune(text)); n > maxPluginText {
		return nil, fieldErr("plugin", fmt.Errorf("plugin_text must be at most %d characters, got %d", maxPluginText, n))
	}
	return &PluginValue{Plugin: rb.Plugin, Value: rb.PluginValue, Text: text}, nil
}

func titleLook(dir string, rb rawButton, b *Button) error {
	if (rb.TitleX == nil) != (rb.TitleY == nil) {
		return fieldErr("title", fmt.Errorf("title_x and title_y go together: set both or neither"))
	}
	if rb.TitleX != nil {
		for _, v := range []struct {
			key string
			v   float64
		}{{"title_x", *rb.TitleX}, {"title_y", *rb.TitleY}} {
			if math.IsNaN(v.v) || v.v < 0 || v.v > 1 {
				return fieldErr("title", fmt.Errorf("%s must be 0 to 1, got %v", v.key, v.v))
			}
		}
		b.TitleAt = picture.Place{X: *rb.TitleX, Y: *rb.TitleY, Set: true}
	} else if rb.TitleOnKey {
		return fieldErr("title", fmt.Errorf("title_on_key needs title_x and title_y"))
	}
	b.TitleOnKey = rb.TitleOnKey
	if !picture.ValidSize(rb.TitleSize) {
		return fieldErr("title", fmt.Errorf("title_size must be \"small\", \"medium\" or \"large\", got %q", rb.TitleSize))
	}
	b.TitleSize = rb.TitleSize
	switch {
	case rb.Font == "", picture.IsBuiltinFont(rb.Font):
		b.Font = rb.Font
	default:
		p, err := resolveFile(dir, "font", rb.Font)
		if err != nil {
			return fieldErr("font", err)
		}
		if _, err := picture.LoadFont(p); err != nil {
			return fieldErr("font", err)
		}
		b.Font = p
	}
	return nil
}

func CheckInside(what, rel string) error {
	if rel == "" || paths.IsInside(rel) {
		return nil
	}
	return fmt.Errorf("%s file %q is outside the configuration folder", what, rel)
}

func filesOf(b FileButton) [][2]string {
	font := b.Font
	if picture.IsBuiltinFont(font) {
		font = ""
	}
	return [][2]string{{"font", font}, {"symbol", b.Symbol}, {"picture", b.Picture}}
}

func CheckFiles(b FileButton, had ...FileButton) error {
	for _, f := range filesOf(b) {
		err := CheckInside(f[0], f[1])
		if err != nil && !slices.ContainsFunc(had, func(h FileButton) bool { return slices.Contains(filesOf(h), f) }) {
			return fieldErr(f[0], err)
		}
	}
	return nil
}

func PreviewButton(dir string, b FileButton, had ...FileButton) (Button, error) {
	if err := CheckFiles(b, had...); err != nil {
		return Button{}, err
	}
	rb := rawOf(b)
	rb.Action, rb.Mode, rb.State, rb.Confirm = nil, "", "", ""
	return buildButton(dir, rb, true, true)
}

func CheckButton(dir string, b FileButton, states []string) error {
	return checkButton(dir, b, states, false)
}

func checkButton(dir string, b FileButton, states []string, values bool) error {
	built, err := buildButton(dir, rawOf(b), false, values)
	if err != nil {
		return err
	}
	if built.State != "" {
		if err := checkState(states, built.State); err != nil {
			return err
		}
	}
	return nil
}

func resolveFile(dir, what, rel string) (string, error) {
	p := paths.Find(dir, rel)
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return "", &MissingFile{What: what, Rel: rel}
	}
	return p, nil
}

func parseColor(s string) (color.NRGBA, error) {
	h, ok := strings.CutPrefix(s, "#")
	if !ok || (len(h) != 6 && len(h) != 8) {
		return color.NRGBA{}, fmt.Errorf("color must be #RRGGBB or #RRGGBBAA, got %q", s)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("color must be #RRGGBB or #RRGGBBAA, got %q", s)
	}
	if len(h) == 6 {
		v = v<<8 | 0xFF
	}
	return color.NRGBA{R: byte(v >> 24), G: byte(v >> 16), B: byte(v >> 8), A: byte(v)}, nil
}

func drawingChoices(rb rawButton, b *Button) error {
	b.NoFrame = rb.Frame != nil && !*rb.Frame
	b.HideTitle = rb.HideTitle || (rb.Plugin != "" && rb.PluginText != nil && *rb.PluginText == "")
	if rb.SymbolSize != nil {
		if *rb.SymbolSize < 10 || *rb.SymbolSize > 100 {
			return fieldErr("symbolSize", fmt.Errorf("symbol_size must be 10 to 100, got %d", *rb.SymbolSize))
		}
		b.SymbolSize = *rb.SymbolSize
	}
	if rb.TitleColor != nil {
		c, err := parseColor(*rb.TitleColor)
		if len(*rb.TitleColor) != 7 || err != nil {
			return fieldErr("titleColor", fmt.Errorf("title_color must be #RRGGBB, got %q", *rb.TitleColor))
		}
		if c != (color.NRGBA{255, 255, 255, 255}) {
			b.TitleColor = c
		}
	}
	return nil
}

func (b FileButton) ForSave() FileButton {
	b.TitleOnKey = b.TitleOnKey && b.TitleX != nil && b.TitleY != nil
	if b.Frame != nil && *b.Frame {
		b.Frame = nil
	}
	if b.TitleColor != nil && strings.EqualFold(*b.TitleColor, "#FFFFFF") {
		b.TitleColor = nil
	}
	if b.Plugin != "" && b.PluginText != nil {
		if *b.PluginText == "" {
			b.HideTitle = true
		}
		if b.HideTitle && (*b.PluginText == "" || *b.PluginText == ValueMark) {
			b.PluginText = nil
		}
	}
	return b
}
