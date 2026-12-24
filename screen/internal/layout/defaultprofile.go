// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

const ProfilesSettingsFile = paths.SettingsFile

type ProfilesFile struct {
	Default string `toml:"default,omitempty"`
}

func (f *ProfilesFile) Encode() ([]byte, error) { return encode(f) }

func DecodeProfilesFile(data []byte) (*ProfilesFile, error) {
	var f ProfilesFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func DefaultRel(name string) string { return paths.Profiles + "/" + name }

func loadDefaultChoice(dir string, files map[string][]byte) (string, error) {
	if b, ok := files[ProfilesSettingsFile]; ok && b == nil {
		return "", nil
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

func pathExt(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return ""
}
