// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

// ProfilesSettingsFile holds the settings of the game profiles that are not
// per game profile, relative to the configuration folder with slashes. Today
// it says which game profile is the default profile.
const ProfilesSettingsFile = paths.SettingsFile

// ProfilesFile is ProfilesSettingsFile as it is written.
type ProfilesFile struct {
	// Default is the file of the default profile, relative to the configuration
	// folder with slashes, such as "profiles/sc.toml". "" (or no file at all)
	// means profiles/desktop.toml.
	Default string `toml:"default,omitempty"`
}

// Encode returns the file as TOML: Header, a blank line, then the keys.
func (f *ProfilesFile) Encode() ([]byte, error) { return encode(f) }

// DecodeProfilesFile reads the bytes of ProfilesSettingsFile. Unknown keys
// are an error.
func DecodeProfilesFile(data []byte) (*ProfilesFile, error) {
	var f ProfilesFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// DefaultRel is the value ProfilesFile.Default has for the game file name in
// profiles/ (such as "sc.toml").
func DefaultRel(name string) string { return paths.Profiles + "/" + name }

// loadDefaultChoice reads ProfilesSettingsFile and returns the name in
// profiles/ of the file it names as the default profile, such as "sc.toml"; ""
// when there is no file, when it names none, or when what it names is not a
// file directly in profiles/. Whether that file is there and can be the
// default profile is for loadGames to say. An absent file sets nothing; a file
// that does not decode is an error that names it.
func loadDefaultChoice(dir string, files map[string][]byte) (string, error) {
	if b, ok := files[ProfilesSettingsFile]; ok && b == nil {
		return "", nil // removed by the caller
	}
	data, err := fileBytes(dir, ProfilesSettingsFile, files)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	f, err := DecodeProfilesFile(data)
	if err != nil {
		return "", fmt.Errorf("%s: %w", ProfilesSettingsFile, err)
	}
	def := strings.ReplaceAll(f.Default, `\`, "/")
	name, ok := strings.CutPrefix(def, paths.Profiles+"/")
	if !ok {
		name, ok = strings.CutPrefix(def, paths.OldProfiles+"/")
	}
	if !ok || name == "" || strings.Contains(name, "/") || !strings.EqualFold(pathExt(name), ".toml") {
		return "", nil
	}
	return name, nil
}

// pathExt is the extension of a name with slashes, with its dot.
func pathExt(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return ""
}
