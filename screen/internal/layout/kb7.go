// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// KB7SettingsFile is the file of the KB7's settings that are not per
// profile, relative to the configuration folder, with slashes.
var KB7SettingsFile = paths.KB7.Settings()

// KB7ProfilesFolder holds the KB7's settings of each game profile: its
// buttons and lighting, one file per game profile, named after the game
// profile's file in profiles/ in lower case (desktop.toml for Desktop). The
// game profile's own file says whether it is on the KB7 and in which
// profile (its kb7 in [devices]). A file of a game profile that is not on
// the KB7, or of no game profile, is kept and checked, and not used.
var KB7ProfilesFolder = paths.KB7.Profiles()

// RewriteFolder is where store prepares the rewrite of a folder whose
// layouts are in its root into KB7ProfilesFolder. Load reads nothing in it
// but LeftoversFile.
var RewriteFolder = paths.KB7.Dir() + "/.rewrite"

// LeftoversFile lists, one name a line, the layouts in the folder's root
// that a rewrite moved into KB7ProfilesFolder and has still to move to
// backup/changed/. Load passes over those; any other file directly in the
// folder is an error once KB7ProfilesFolder is there.
var LeftoversFile = RewriteFolder + "/root-layouts.txt"

// KB7FileOf is the KB7 file of game profile g, relative to the folder with
// slashes: KB7ProfilesFolder and the name of g's file in profiles/ in lower
// case; desktop.toml for a nil g.
func KB7FileOf(g *Game) string {
	name := desktopGameFile
	if g != nil && g.File != "" {
		name = strings.ToLower(filepath.Base(g.File))
	}
	return KB7ProfilesFolder + "/" + name
}

// KB7Settings are the KB7's settings that are not per profile, from
// devices/kb7/settings.toml.
type KB7Settings struct {
	// ScreenOffAfter is how many minutes the KB7's screen stays on when it
	// is not touched, 1 to 30; 0 leaves the KB7 as it is.
	ScreenOffAfter int
}

// KB7File is devices/kb7/settings.toml as it is written.
type KB7File struct {
	Screen *KB7Screen `toml:"screen,omitempty"`
}

// KB7Screen is the [screen] table of devices/kb7/settings.toml.
type KB7Screen struct {
	OffAfter *int64 `toml:"off_after,omitempty"` // minutes, 1 to 30
}

// Encode returns the file as TOML: Header, a blank line, then the tables.
func (f *KB7File) Encode() ([]byte, error) { return encode(f) }

// DecodeKB7File reads the bytes of devices/kb7/settings.toml. Unknown keys and
// a screen timeout outside 1 to 30 minutes are an error.
func DecodeKB7File(data []byte) (*KB7File, error) {
	var f KB7File
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	if f.Screen != nil && f.Screen.OffAfter != nil {
		if m := *f.Screen.OffAfter; m < proto.MinScreenOff || m > proto.MaxScreenOff {
			return nil, fmt.Errorf("screen.off_after must be %d to %d minutes, got %d", proto.MinScreenOff, proto.MaxScreenOff, m)
		}
	}
	return &f, nil
}

// Settings returns what the file sets.
func (f *KB7File) Settings() KB7Settings {
	var s KB7Settings
	if f.Screen != nil && f.Screen.OffAfter != nil {
		s.ScreenOffAfter = int(*f.Screen.OffAfter)
	}
	return s
}

// loadKB7 reads devices/kb7/settings.toml; an absent file sets nothing. Errors
// name the file.
func loadKB7(dir string, files map[string][]byte) (KB7Settings, error) {
	if b, ok := files[KB7SettingsFile]; ok && b == nil {
		return KB7Settings{}, nil // removed by the caller
	}
	data, err := fileBytes(dir, KB7SettingsFile, files)
	if errors.Is(err, fs.ErrNotExist) {
		return KB7Settings{}, nil
	}
	if err != nil {
		return KB7Settings{}, err
	}
	f, err := DecodeKB7File(data)
	if err != nil {
		return KB7Settings{}, fmt.Errorf("%s: %w", KB7SettingsFile, err)
	}
	return f.Settings(), nil
}
