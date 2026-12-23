// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// PadFolder is the DisplayPad's folder in the configuration folder.
var PadFolder = paths.DisplayPad.Dir()

// PadProfilesFolder holds the DisplayPad's buttons: one file per game
// profile, named after the game profile's file in profiles/ (desktop.toml for
// Desktop).
var PadProfilesFolder = paths.DisplayPad.Profiles()

// PadSettingsFile holds the DisplayPad's settings that are not per game
// profile.
var PadSettingsFile = paths.DisplayPad.Settings()

// PadKeys is the number of the DisplayPad's keys: positions 0 to 11, 0 at
// the top left and 6 the first of the bottom row.
const PadKeys = 12

// PadDesktopFile is the file of the buttons of Desktop.
const PadDesktopFile = "desktop.toml"

// PadSettings is PadSettingsFile as it is written.
type PadSettings struct {
	Brightness  *int64 `toml:"brightness,omitempty"`   // percent, 0 to 100
	LockPicture string `toml:"lock_picture,omitempty"` // relative to the configuration folder, slashes
	// The part of the lock picture that shows, as picture_zoom, picture_x
	// and picture_y of a button (FileButton).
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

// PadFile is one file of devices/displaypad/profiles/ as it is written.
// LoadPad refuses one that sets Brightness or the lock picture: they belong in
// PadSettingsFile.
type PadFile struct {
	Brightness      *int64      `toml:"brightness,omitempty"`
	LockPicture     string      `toml:"lock_picture,omitempty"`
	LockPictureZoom *float64    `toml:"lock_picture_zoom,omitempty"`
	LockPictureX    *float64    `toml:"lock_picture_x,omitempty"`
	LockPictureY    *float64    `toml:"lock_picture_y,omitempty"`
	Buttons         []PadButton `toml:"button,omitempty"`
}

// PadButton is one [[button]] table of a file of devices/displaypad/profiles/:
// a KB7 button without a page and without a lighting state.
type PadButton struct {
	Position    int      `toml:"position"`
	Title       string   `toml:"title,omitempty"`
	TitleX      *float64 `toml:"title_x,omitempty"`    // as in FileButton
	TitleY      *float64 `toml:"title_y,omitempty"`    // as in FileButton
	TitleSize   string   `toml:"title_size,omitempty"` // as in FileButton
	Font        string   `toml:"font,omitempty"`       // as in FileButton
	Label       string   `toml:"label,omitempty"`
	Color       string   `toml:"color,omitempty"`
	Symbol      string   `toml:"symbol,omitempty"`       // relative to the folder, slashes
	Picture     string   `toml:"picture,omitempty"`      // relative to the folder, slashes
	PictureZoom *float64 `toml:"picture_zoom,omitempty"` // as in FileButton
	PictureX    *float64 `toml:"picture_x,omitempty"`    // as in FileButton
	PictureY    *float64 `toml:"picture_y,omitempty"`    // as in FileButton
	Action      []string `toml:"action,omitempty"`
	Mode        string   `toml:"mode,omitempty"`
	Confirm     string   `toml:"confirm,omitempty"`
	// As in FileButton.
	Plugin      string `toml:"plugin,omitempty"`
	PluginValue string `toml:"plugin_value,omitempty"`
	PluginText  string `toml:"plugin_text,omitempty"`
}

// Encode returns the file as TOML: Header, a blank line, then the tables.
func (f *PadFile) Encode() ([]byte, error) { return encode(f) }

// DecodePadFile reads the bytes of a file of devices/displaypad/profiles/.
// Unknown keys are an error.
func DecodePadFile(data []byte) (*PadFile, error) {
	var f PadFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// File is the button as a KB7 button on page 1, for the checks and the
// drawing they share.
func (b PadButton) File() FileButton {
	return FileButton{
		Page: 1, Position: b.Position, Title: b.Title,
		TitleX: b.TitleX, TitleY: b.TitleY, TitleSize: b.TitleSize, Font: b.Font,
		Label: b.Label, Color: b.Color,
		Symbol: b.Symbol, Picture: b.Picture, Action: b.Action, Mode: b.Mode, Confirm: b.Confirm,
		PictureZoom: b.PictureZoom, PictureX: b.PictureX, PictureY: b.PictureY,
		Plugin: b.Plugin, PluginValue: b.PluginValue, PluginText: b.PluginText,
	}
}

// PadButtonOf is the DisplayPad button of a KB7 button: its page and
// lighting state are dropped.
func PadButtonOf(b FileButton) PadButton {
	return PadButton{
		Position: b.Position, Title: b.Title,
		TitleX: b.TitleX, TitleY: b.TitleY, TitleSize: b.TitleSize, Font: b.Font,
		Label: b.Label, Color: b.Color,
		Symbol: b.Symbol, Picture: b.Picture, Action: b.Action, Mode: b.Mode, Confirm: b.Confirm,
		PictureZoom: b.PictureZoom, PictureX: b.PictureX, PictureY: b.PictureY,
		Plugin: b.Plugin, PluginValue: b.PluginValue, PluginText: b.PluginText,
	}
}

// CheckPadButton checks one DisplayPad button as LoadPad does. It returns
// nil or a *FieldError.
func CheckPadButton(dir string, b PadButton) error {
	if b.Position < 0 || b.Position >= PadKeys {
		return fieldErr("position", fmt.Errorf("position must be 0 to %d", PadKeys-1))
	}
	return checkButton(dir, b.File(), nil, true)
}

// Pad is the DisplayPad's part of the configuration folder.
type Pad struct {
	// Brightness is the brightness of the screens in percent, 0 to 100;
	// -1 when none is saved.
	Brightness int
	// LockPicture is the absolute path of the picture shown while Windows
	// is locked; "" for none.
	LockPicture string
	// LockCrop is the part of LockPicture that shows; zero: Fit.
	LockCrop picture.Crop
	// Buttons are the buttons of each file of devices/displaypad/profiles/ by
	// its name in lower case, such as "desktop.toml". Their Page is 1.
	Buttons map[string][]Button
}

// PadFileOf is the name of the file of devices/displaypad/profiles/ that holds
// the buttons of game profile g, in lower case: that of its file in profiles/
// (for a game built from a layout, that layout's), and PadDesktopFile for
// profiles/desktop.toml or a nil g (a folder without a default profile's
// file).
func PadFileOf(g *Game) string {
	if g == nil || g.File == "" || IsDesktopFile(g.File) {
		return PadDesktopFile
	}
	return strings.ToLower(filepath.Base(g.File))
}

// ShownFile is the file of devices/displaypad/profiles/ whose buttons the
// DisplayPad shows while game profile g is active (nil for the default
// profile), with def the default profile (Config.Desktop): the game profile's
// own once it holds at least one button, the default profile's while it holds
// none. The default profile always shows its own.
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

// LoadPad reads devices/displaypad/ of dir, taking the files named in files
// (paths relative to dir with slashes, such as
// "devices/displaypad/profiles/sc.toml") from the map as LoadWith does. A
// folder that is not there is a Pad without buttons and without settings.
// Errors name the file by its path in dir.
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
