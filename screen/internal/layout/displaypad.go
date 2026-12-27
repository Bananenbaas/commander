// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

var PadFolder = paths.DisplayPad.Dir()

var PadProfilesFolder = paths.DisplayPad.Profiles()

var PadSettingsFile = paths.DisplayPad.Settings()

const PadKeys = 12

const PadDesktopFile = "desktop.toml"

type PadSettings struct {
	Brightness      *int64   `toml:"brightness,omitempty"`
	LockPicture     string   `toml:"lock_picture,omitempty"`
	LockPictureZoom *float64 `toml:"lock_picture_zoom,omitempty"`
	LockPictureX    *float64 `toml:"lock_picture_x,omitempty"`
	LockPictureY    *float64 `toml:"lock_picture_y,omitempty"`
}

func (f *PadSettings) Encode() ([]byte, error) { return encode(f) }

func DecodePadSettings(data []byte) (*PadSettings, error) {
	var f PadSettings
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

type PadFile struct {
	Brightness      *int64      `toml:"brightness,omitempty"`
	LockPicture     string      `toml:"lock_picture,omitempty"`
	LockPictureZoom *float64    `toml:"lock_picture_zoom,omitempty"`
	LockPictureX    *float64    `toml:"lock_picture_x,omitempty"`
	LockPictureY    *float64    `toml:"lock_picture_y,omitempty"`
	Buttons         []PadButton `toml:"button,omitempty"`
}

type PadButton struct {
	Position    int      `toml:"position"`
	Title       string   `toml:"title,omitempty"`
	TitleX      *float64 `toml:"title_x,omitempty"`
	TitleY      *float64 `toml:"title_y,omitempty"`
	TitleOnKey  bool     `toml:"title_on_key,omitempty"`
	TitleSize   string   `toml:"title_size,omitempty"`
	Frame       *bool    `toml:"frame,omitempty"`
	HideTitle   bool     `toml:"hide_title,omitempty"`
	SymbolSize  *int     `toml:"symbol_size,omitempty"`
	TitleColor  *string  `toml:"title_color,omitempty"`
	Font        string   `toml:"font,omitempty"`
	Label       string   `toml:"label,omitempty"`
	Color       string   `toml:"color,omitempty"`
	Symbol      string   `toml:"symbol,omitempty"`
	Picture     string   `toml:"picture,omitempty"`
	PictureText bool     `toml:"picture_text,omitempty"`
	PictureZoom *float64 `toml:"picture_zoom,omitempty"`
	PictureX    *float64 `toml:"picture_x,omitempty"`
	PictureY    *float64 `toml:"picture_y,omitempty"`
	Action      []string `toml:"action,omitempty"`
	Mode        string   `toml:"mode,omitempty"`
	Confirm     string   `toml:"confirm,omitempty"`
	ConfirmOff  []string `toml:"confirm_off,omitempty"`
	Plugin      string   `toml:"plugin,omitempty"`
	PluginValue string   `toml:"plugin_value,omitempty"`
	PluginText  *string  `toml:"plugin_text,omitempty"`
}

func (f PadFile) Encode() ([]byte, error) {
	f.Buttons = slices.Clone(f.Buttons)
	for i, b := range f.Buttons {
		f.Buttons[i] = PadButtonOf(b.File().ForSave())
	}
	return encode(f)
}

func DecodePadFile(data []byte) (*PadFile, error) {
	var f PadFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func (b PadButton) File() FileButton {
	return FileButton{
		Page: 1, Position: b.Position, Title: b.Title,
		TitleX: b.TitleX, TitleY: b.TitleY, TitleOnKey: b.TitleOnKey, TitleSize: b.TitleSize, Font: b.Font,
		Frame: b.Frame, HideTitle: b.HideTitle, SymbolSize: b.SymbolSize, TitleColor: b.TitleColor,
		Label: b.Label, Color: b.Color,
		Symbol: b.Symbol, Picture: b.Picture, Action: b.Action, Mode: b.Mode, Confirm: b.Confirm, ConfirmOff: b.ConfirmOff,
		PictureText: b.PictureText, PictureZoom: b.PictureZoom, PictureX: b.PictureX, PictureY: b.PictureY,
		Plugin: b.Plugin, PluginValue: b.PluginValue, PluginText: b.PluginText,
	}
}

func PadButtonOf(b FileButton) PadButton {
	return PadButton{
		Position: b.Position, Title: b.Title,
		TitleX: b.TitleX, TitleY: b.TitleY, TitleOnKey: b.TitleOnKey, TitleSize: b.TitleSize, Font: b.Font,
		Frame: b.Frame, HideTitle: b.HideTitle, SymbolSize: b.SymbolSize, TitleColor: b.TitleColor,
		Label: b.Label, Color: b.Color,
		Symbol: b.Symbol, Picture: b.Picture, Action: b.Action, Mode: b.Mode, Confirm: b.Confirm, ConfirmOff: b.ConfirmOff,
		PictureText: b.PictureText, PictureZoom: b.PictureZoom, PictureX: b.PictureX, PictureY: b.PictureY,
		Plugin: b.Plugin, PluginValue: b.PluginValue, PluginText: b.PluginText,
	}
}

func CheckPadButton(dir string, b PadButton) error {
	if b.Position < 0 || b.Position >= PadKeys {
		return fieldErr("position", fmt.Errorf("position must be 0 to %d", PadKeys-1))
	}
	return checkButton(dir, b.File(), nil, true)
}

type Pad struct {
	Brightness  int
	LockPicture string
	LockCrop    picture.Crop
	Buttons     map[string][]Button
}

func PadFileOf(g *Game) string {
	if g == nil || g.File == "" || IsDesktopFile(g.File) {
		return PadDesktopFile
	}
	return strings.ToLower(filepath.Base(g.File))
}

func (p *Pad) ShownFile(g, def *Game) string {
	fallback := PadFileOf(def)
	if g == nil {
		return fallback
	}
	own := PadFileOf(g)
	if own == fallback || len(p.Buttons[own]) > 0 {
		return own
	}
	return fallback
}

func LoadPad(dir string, files map[string][]byte) (*Pad, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	pad := &Pad{Brightness: -1, Buttons: map[string][]Button{}}
	if err := pad.loadSettings(abs, files); err != nil {
		return nil, err
	}
	pdir := filepath.Join(abs, filepath.FromSlash(PadProfilesFolder))
	names := map[string]bool{}
	entries, err := os.ReadDir(pdir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
			names[e.Name()] = true
		}
	}
	for rel, b := range files {
		n, ok := strings.CutPrefix(rel, PadProfilesFolder+"/")
		if !ok || strings.Contains(n, "/") || !strings.EqualFold(filepath.Ext(n), ".toml") {
			continue
		}
		if b == nil {
			delete(names, n)
		} else {
			names[n] = true
		}
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		label := PadProfilesFolder + "/" + n
		data, err := fileBytes(abs, label, files)
		if err != nil {
			return nil, err
		}
		f, err := DecodePadFile(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		key := strings.ToLower(n)
		if _, dup := pad.Buttons[key]; dup {
			return nil, fmt.Errorf("%s: another file has the same name in other letters", label)
		}
		if f.Brightness != nil || f.LockPicture != "" || f.LockPictureZoom != nil || f.LockPictureX != nil || f.LockPictureY != nil {
			return nil, fmt.Errorf("%s: brightness and lock_picture belong in %s", label, PadSettingsFile)
		}
		seen := map[int]bool{}
		var buttons []Button
		for _, pb := range f.Buttons {
			where := fmt.Sprintf("%s: position %d", label, pb.Position)
			if err := CheckPadButton(abs, pb); err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			pos := pb.Position
			b, err := buildButton(abs, rawOf(pb.File()), false, true)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			if seen[pos] {
				return nil, fmt.Errorf("%s: duplicate button", where)
			}
			seen[pos] = true
			buttons = append(buttons, b)
		}
		pad.Buttons[key] = buttons
	}
	return pad, nil
}

func (p *Pad) loadSettings(dir string, files map[string][]byte) error {
	if b, ok := files[PadSettingsFile]; ok && b == nil {
		return nil
	}
	data, err := fileBytes(dir, PadSettingsFile, files)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	f, err := DecodePadSettings(data)
	if err != nil {
		return fmt.Errorf("%s: %w", PadSettingsFile, err)
	}
	if f.Brightness != nil {
		if v := *f.Brightness; v < 0 || v > 100 {
			return fmt.Errorf("%s: brightness must be 0 to 100, got %d", PadSettingsFile, v)
		}
		p.Brightness = int(*f.Brightness)
	}
	if f.LockPicture != "" {
		if p.LockPicture, err = resolveFile(dir, "picture", f.LockPicture); err != nil {
			return fmt.Errorf("%s: lock_picture: %w", PadSettingsFile, err)
		}
	}
	if p.LockCrop, err = CheckCrop("lock_picture", f.LockPictureZoom, f.LockPictureX, f.LockPictureY, f.LockPicture != ""); err != nil {
		return fmt.Errorf("%s: %w", PadSettingsFile, err)
	}
	return nil
}
