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

// SettingsFile is the file in Folder that says which plugins the user
// switched on. Whether a plugin may run is not kept here but in the
// ConsentStore.
const SettingsFile = "settings.toml"

// settingsHeader starts the settings file.
const settingsHeader = "# Saved by Commander: which plugins are on. Switch them in Settings.\n"

// Entry is what the settings say of one plugin.
type Entry struct {
	// On: the user switched the plugin on.
	On bool `toml:"on"`
	// Asked is the yes of a Commander from before the consent store: the
	// user answered the question for this plugin. It is read only to take
	// that yes over once (Manager.Start) and grants nothing after that;
	// Commander never writes it as true.
	Asked bool `toml:"asked,omitempty"`
}

type settingsFile struct {
	Plugins map[string]Entry `toml:"plugin"`
}

// LoadSettings reads plugins/settings.toml of dir; no file is every plugin
// off and never asked about.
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

// SaveSettings writes plugins/settings.toml of dir: to a temporary file
// first, which is then renamed over it.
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
