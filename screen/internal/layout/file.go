// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

// Header starts every file Commander writes.
const Header = "# Saved by Commander. Commander rewrites this file when you save in its window; comments are not kept.\n"

// File is one layout file as it is written: every key the format has.
type File struct {
	Profile           int          `toml:"profile"`
	Name              *string      `toml:"name,omitempty"`
	SwitchWhenRunning string       `toml:"switch_when_running,omitempty"`
	Light             *FileLight   `toml:"light,omitempty"`
	StoredLight       *FileStored  `toml:"stored_light,omitempty"`
	Buttons           []FileButton `toml:"button,omitempty"`
}

// FileLight is the [light] table.
type FileLight struct {
	FPS    int64            `toml:"fps,omitempty"`
	Layers []map[string]any `toml:"layer,omitempty"`
}

// FileStored is the [stored_light] table.
type FileStored struct {
	Color      string `toml:"color,omitempty"`
	Brightness *int64 `toml:"brightness,omitempty"`
}

// FileButton is one [[button]] table.
type FileButton struct {
	Page      int      `toml:"page"`
	Position  int      `toml:"position"`
	Title     string   `toml:"title,omitempty"`
	TitleX    *float64 `toml:"title_x,omitempty"`    // the title's center as a fraction of the width, 0 to 1; nil with TitleY: the default place
	TitleY    *float64 `toml:"title_y,omitempty"`    // the title's center as a fraction of the height, 0 to 1
	TitleSize string   `toml:"title_size,omitempty"` // "small", "medium" or "large"; "" is medium
	Font      string   `toml:"font,omitempty"`       // a built-in font's name, or a font file relative to the folder, slashes; "" is the default font
	Label     string   `toml:"label,omitempty"`
	Color     string   `toml:"color,omitempty"`
	Symbol    string   `toml:"symbol,omitempty"`  // relative to the folder, slashes
	Picture   string   `toml:"picture,omitempty"` // relative to the folder, slashes
	// The part of the own picture that shows: picture_zoom is 1 for Fit
	// and larger to zoom in, 1 to picture.MaxZoom (nil: Fit); picture_x
	// and picture_y are the point of the picture shown at the center of
	// the button, as fractions of its width and height, 0 to 1, set
	// together (nil: the center). Only with a picture.
	PictureZoom *float64 `toml:"picture_zoom,omitempty"`
	PictureX    *float64 `toml:"picture_x,omitempty"`
	PictureY    *float64 `toml:"picture_y,omitempty"`
	Action      []string `toml:"action,omitempty"`
	Mode        string   `toml:"mode,omitempty"`
	State       string   `toml:"state,omitempty"`
	Confirm     string   `toml:"confirm,omitempty"`
	// The plugin value the button shows in place of its title: the
	// plugin's id (its folder in plugins/), the value's id, and the text
	// with "{value}" in it ("" is "{value}"). All three empty: the title.
	// Only a DisplayPad button (PadButton.File) may set them: a KB7 button
	// with any of them is refused.
	Plugin      string `toml:"plugin,omitempty"`
	PluginValue string `toml:"plugin_value,omitempty"`
	PluginText  string `toml:"plugin_text,omitempty"`
}

// GameFile is one file of profiles/ as it is written.
type GameFile struct {
	Name      string         `toml:"name,omitempty"`
	ShortName string         `toml:"short_name,omitempty"` // see Game.ShortName
	Program   string         `toml:"program,omitempty"`
	Order     int64          `toml:"order,omitempty"` // place among the games, see Game.Order
	Devices   map[string]any `toml:"devices"`         // "kb7": int64 profile 0-4
}

// ProfileFile is the KB7 file of one game profile (in KB7ProfilesFolder) as
// it is written: a layout without a profile number, a name or a program,
// which the game profile's own file gives.
type ProfileFile struct {
	Light       *FileLight   `toml:"light,omitempty"`
	StoredLight *FileStored  `toml:"stored_light,omitempty"`
	Buttons     []FileButton `toml:"button,omitempty"`
}

// Encode returns the file as TOML: Header, a blank line, then the tables.
func (p *ProfileFile) Encode() ([]byte, error) { return encode(p) }

// DecodeProfileFile reads the bytes of a KB7 file of a game profile.
// Unknown keys, profile, name and switch_when_running included, are an
// error.
func DecodeProfileFile(data []byte) (*ProfileFile, error) {
	var p ProfileFile
	if err := decodeStrict(data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ProfileOf is the KB7 file of a game profile with the sections of f.
func ProfileOf(f *File) *ProfileFile {
	return &ProfileFile{Light: f.Light, StoredLight: f.StoredLight, Buttons: f.Buttons}
}

// At is p as a layout of KB7 profile slot, without a name.
func (p *ProfileFile) At(slot int) *File {
	return &File{Profile: slot, Light: p.Light, StoredLight: p.StoredLight, Buttons: p.Buttons}
}

// IsProfileFile reports whether rel (relative to the configuration folder,
// slashes) is a KB7 file of a game profile.
func IsProfileFile(rel string) bool {
	n, ok := strings.CutPrefix(rel, KB7ProfilesFolder+"/")
	return ok && n != "" && !strings.Contains(n, "/")
}

// DecodeFile reads a layout file's bytes. Unknown keys are an error, as in Load.
func DecodeFile(data []byte) (*File, error) {
	var f File
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// DecodeGameFile reads a profiles/ file's bytes. Unknown keys are an error.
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

// Encode returns the file as TOML: Header, a blank line, then the tables.
func (f *File) Encode() ([]byte, error) { return encode(f) }

// Encode returns the file as TOML: Header, a blank line, then the tables.
func (g *GameFile) Encode() ([]byte, error) { return encode(g) }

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
