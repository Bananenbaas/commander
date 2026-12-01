// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// KB7SettingsFile is the file of the KB7's settings that are not per
// profile, relative to the configuration folder, with slashes.
const KB7SettingsFile = "kb7/settings.toml"

// KB7Settings are the KB7's settings that are not per profile, from
// kb7/settings.toml.
type KB7Settings struct {
	// ScreenOffAfter is how many minutes the KB7's screen stays on when it
	// is not touched, 1 to 30; 0 leaves the KB7 as it is.
	ScreenOffAfter int
}

// KB7File is kb7/settings.toml as it is written.
type KB7File struct {
	Screen *KB7Screen `toml:"screen,omitempty"`
}

// KB7Screen is the [screen] table of kb7/settings.toml.
type KB7Screen struct {
	OffAfter *int64 `toml:"off_after,omitempty"` // minutes, 1 to 30
}

// Encode returns the file as TOML: Header, a blank line, then the tables.
func (f *KB7File) Encode() ([]byte, error) { return encode(f) }

// DecodeKB7File reads the bytes of kb7/settings.toml. Unknown keys and a
// screen timeout outside 1 to 30 minutes are an error.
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

// loadKB7 reads kb7/settings.toml; an absent file sets nothing. Errors name
// the file.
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
