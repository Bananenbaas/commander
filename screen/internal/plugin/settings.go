// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

const SettingsFile = "settings.toml"

const settingsHeader = "# Saved by Commander: which plugins are on. Switch them in Settings.\n"

type Entry struct {
	New   bool   `toml:"new,omitempty"`
	On    bool   `toml:"on"`
	Asked bool   `toml:"asked,omitempty"`
	Seen  string `toml:"seen,omitempty"`
}

type settingsFile struct {
	Plugins map[string]Entry `toml:"plugin"`
}

func LoadSettings(dir string) (map[string]Entry, error) {
	data, err := os.ReadFile(filepath.Join(dir, Folder, SettingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f settingsFile
	if _, err := toml.Decode(string(data), &f); err != nil {
		return nil, err
	}
	if f.Plugins == nil {
		f.Plugins = map[string]Entry{}
	}
	return f.Plugins, nil
}

func SaveSettings(dir string, entries map[string]Entry) error {
	var buf bytes.Buffer
	buf.WriteString(settingsHeader + "\n")
	enc := toml.NewEncoder(&buf)
	enc.Indent = ""
	if err := enc.Encode(settingsFile{Plugins: entries}); err != nil {
		return err
	}
	folder := filepath.Join(dir, Folder)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(folder, "."+SettingsFile+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(buf.Bytes())
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, filepath.Join(folder, SettingsFile)); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
