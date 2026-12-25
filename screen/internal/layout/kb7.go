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

var KB7SettingsFile = paths.KB7.Settings()

var KB7ProfilesFolder = paths.KB7.Profiles()

var kb7Dir = paths.KB7.Dir()

var RewriteFolder = kb7Dir + "/.rewrite"

var CopiesFolder = kb7Dir + "/copies"

var LeftoversFile = RewriteFolder + "/root-layouts.txt"

func KB7FileOf(g *Game) string {
	name := desktopGameFile
	if g != nil && g.File != "" {
		name = strings.ToLower(filepath.Base(g.File))
	}
	return KB7ProfilesFolder + "/" + name
}

type KB7Settings struct {
	ScreenOffAfter int
}

type KB7File struct {
	Screen *KB7Screen `toml:"screen,omitempty"`
}

type KB7Screen struct {
	OffAfter *int64 `toml:"off_after,omitempty"`
}

func (f *KB7File) Encode() ([]byte, error) { return encode(f) }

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

func (f *KB7File) Settings() KB7Settings {
	var s KB7Settings
	if f.Screen != nil && f.Screen.OffAfter != nil {
		s.ScreenOffAfter = int(*f.Screen.OffAfter)
	}
	return s
}

func loadKB7(dir string, files map[string][]byte) (KB7Settings, error) {
	if b, ok := files[KB7SettingsFile]; ok && b == nil {
		return KB7Settings{}, nil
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
