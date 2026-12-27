// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const Header = "# Saved by Commander. Commander rewrites this file when you save in its window; comments are not kept.\n"

type File struct {
	Profile           int          `toml:"profile"`
	Name              *string      `toml:"name,omitempty"`
	SwitchWhenRunning string       `toml:"switch_when_running,omitempty"`
	Light             *FileLight   `toml:"light,omitempty"`
	StoredLight       *FileStored  `toml:"stored_light,omitempty"`
	Buttons           []FileButton `toml:"button,omitempty"`
}

type FileLight struct {
	FPS    int64            `toml:"fps,omitempty"`
	Layers []map[string]any `toml:"layer,omitempty"`
}

type FileStored struct {
	Color      string `toml:"color,omitempty"`
	Brightness *int64 `toml:"brightness,omitempty"`
}

type FileButton struct {
	Page        int      `toml:"page"`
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
	State       string   `toml:"state,omitempty"`
	Confirm     string   `toml:"confirm,omitempty"`
	ConfirmOff  []string `toml:"confirm_off,omitempty"`
	Plugin      string   `toml:"plugin,omitempty"`
	PluginValue string   `toml:"plugin_value,omitempty"`
	PluginText  *string  `toml:"plugin_text,omitempty"`
}

type GameFile struct {
	Name      string         `toml:"name,omitempty"`
	ShortName string         `toml:"short_name,omitempty"`
	Program   string         `toml:"program,omitempty"`
	Order     int64          `toml:"order,omitempty"`
	Devices   map[string]any `toml:"devices"`
}

type ProfileFile struct {
	Light       *FileLight   `toml:"light,omitempty"`
	StoredLight *FileStored  `toml:"stored_light,omitempty"`
	Buttons     []FileButton `toml:"button,omitempty"`
}

func (p ProfileFile) Encode() ([]byte, error) {
	p.Buttons = savedButtons(p.Buttons)
	return encode(p)
}

func DecodeProfileFile(data []byte) (*ProfileFile, error) {
	var p ProfileFile
	if err := decodeStrict(data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func ProfileOf(f *File) *ProfileFile {
	return &ProfileFile{Light: f.Light, StoredLight: f.StoredLight, Buttons: f.Buttons}
}

func (p *ProfileFile) At(slot int) *File {
	return &File{Profile: slot, Light: p.Light, StoredLight: p.StoredLight, Buttons: p.Buttons}
}

func IsProfileFile(rel string) bool {
	n, ok := strings.CutPrefix(rel, KB7ProfilesFolder+"/")
	return ok && n != "" && !strings.Contains(n, "/")
}

func DecodeFile(data []byte) (*File, error) {
	var f File
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func DecodeGameFile(data []byte) (*GameFile, error) {
	var g GameFile
	if err := decodeStrict(data, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

func decodeStrict(data []byte, v any) error {
	md, err := toml.Decode(string(data), v)
	if err != nil {
		return err
	}
	if un := md.Undecoded(); len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		return fmt.Errorf("unknown key(s): %s", strings.Join(keys, ", "))
	}
	return nil
}

func (f File) Encode() ([]byte, error) {
	f.Buttons = savedButtons(f.Buttons)
	return encode(f)
}

func (g *GameFile) Encode() ([]byte, error) { return encode(g) }

func savedButtons(buttons []FileButton) []FileButton {
	saved := slices.Clone(buttons)
	for i, b := range buttons {
		saved[i] = b.ForSave()
	}
	return saved
}

func encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(Header + "\n")
	enc := toml.NewEncoder(&buf)
	enc.Indent = ""
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
