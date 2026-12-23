// SPDX-License-Identifier: GPL-2.0-or-later

// Package plugin runs the plugins of the configuration folder: programs in
// plugins/<id>/ that Commander starts and talks to over their standard
// input and output, one JSON object per line (docs/PLUGINS.md). A plugin
// gives values that buttons show, is told when such a button is pressed,
// carries out actions that a Plugin action step asks for, and switches
// signals that lighting states follow. It never reaches a device: Commander
// draws and lights everything itself.
//
// Every plugin is off until the user switches it on; which ones are on is
// kept in plugins/settings.toml, written only by this package. A plugin
// runs only while the ConsentStore holds the user's yes for the exact
// files it has (Fingerprint).
package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/folder"
)

// Folder is the folder of the plugins in the configuration folder: one
// folder per plugin, whose name is the plugin's id.
const Folder = folder.Plugins

// ManifestFile is the file in a plugin's folder that says what to start.
const ManifestFile = "plugin.toml"

// Manifest is a plugin found in Folder.
type Manifest struct {
	ID      string   // the folder's name
	Dir     string   // the folder, absolute
	Name    string   // the name the user sees; the ID when plugin.toml gives none
	Program string   // absolute, inside Dir
	Args    []string // the arguments it is started with
	// Err says why the plugin cannot be started, such as a plugin.toml
	// that cannot be read; "" when it can.
	Err string
	// Unreadable says that Err is a plugin.toml that cannot be read or
	// whose content is not valid; NoProgram that Err is a program that
	// plugin.toml names and the folder does not have. Neither is set for
	// a program path that Commander refuses, such as one outside the
	// plugin's folder.
	Unreadable bool
	NoProgram  bool
}

type rawManifest struct {
	Name    string   `toml:"name"`
	Program string   `toml:"program"`
	Args    []string `toml:"args"`
}

// maxName is the longest name of a plugin, value, action or signal shown;
// a longer one is cut.
const maxName = 64

// Find lists the plugins in the Folder of dir, by id. A folder whose name
// is not an id (action.ValidID) is left out; a folder without a usable
// plugin.toml is listed with Err. No folder is no plugins.
func Find(dir string) ([]Manifest, error) {
	root := filepath.Join(dir, Folder)
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Manifest
	for _, e := range entries {
		if !e.IsDir() || !action.ValidID(e.Name()) {
			continue
		}
		out = append(out, readManifest(root, e.Name()))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// readManifest reads plugins/<id>/plugin.toml.
func readManifest(root, id string) Manifest {
	m := Manifest{ID: id, Dir: filepath.Join(root, id), Name: id}
	data, err := os.ReadFile(filepath.Join(m.Dir, ManifestFile))
	if err != nil {
		m.Err = fmt.Sprintf("%s cannot be read: %v", ManifestFile, err)
		m.Unreadable = true
		return m
	}
	var raw rawManifest
	md, err := toml.Decode(string(data), &raw)
	if err != nil {
		m.Err = fmt.Sprintf("%s: %v", ManifestFile, err)
		m.Unreadable = true
		return m
	}
	if un := md.Undecoded(); len(un) > 0 {
		keys := make([]string, len(un))
		for i, k := range un {
			keys[i] = k.String()
		}
		m.Err = fmt.Sprintf("%s: unknown key(s): %s", ManifestFile, strings.Join(keys, ", "))
		m.Unreadable = true
		return m
	}
	if n := cleanText(raw.Name, maxName); n != "" {
		m.Name = n
	}
	m.Args = raw.Args
	if raw.Program == "" {
		m.Err = ManifestFile + ": program is required"
		m.Unreadable = true
		return m
	}
	p, err := inside(m.Dir, raw.Program)
	if err != nil {
		m.Err = fmt.Sprintf("%s: program: %v", ManifestFile, err)
		var nt notThere
		m.NoProgram = errors.As(err, &nt)
		return m
	}
	if inData(m.Dir, p) {
		m.Err = fmt.Sprintf("%s: program: %q is in the %s folder, which the fingerprint leaves out", ManifestFile, shortPath(raw.Program), DataFolder)
		return m
	}
	m.Program = p
	return m
}

// inData reports whether p, a cleaned path inside dir, lies in dir's
// top-level DataFolder, which Fingerprint leaves out. Names are compared as
// Fingerprint does (ASCII case folding), also without the dots and spaces
// at the end that Windows drops, and the folder is compared with each
// DataFolder of dir as a file too, so no other spelling of its name gets
// past. When that cannot be checked it reports true.
func inData(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return true
	}
	first, _, sub := strings.Cut(filepath.ToSlash(rel), "/")
	if !sub {
		return false // a file directly in dir
	}
	if strings.TrimRight(asciiLower(first), ". ") == DataFolder {
		return true
	}
	st, err := os.Stat(filepath.Join(dir, first))
	if err != nil {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if !e.IsDir() || asciiLower(e.Name()) != DataFolder {
			continue
		}
		ds, err := os.Stat(filepath.Join(dir, e.Name()))
		if err != nil || os.SameFile(st, ds) {
			return true
		}
	}
	return false
}

// inside resolves rel against dir and makes sure the result lies inside
// dir, also after following links, and is a file.
func inside(dir, rel string) (string, error) {
	if rel == "" {
		return "", errors.New("no path given")
	}
	p := filepath.Clean(filepath.Join(dir, filepath.FromSlash(rel)))
	if filepath.IsAbs(filepath.FromSlash(rel)) || filepath.VolumeName(rel) != "" {
		p = filepath.Clean(rel)
	}
	if !within(dir, p) {
		return "", fmt.Errorf("%q is outside the plugin's folder", shortPath(rel))
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", notThere(shortPath(rel))
	}
	if err != nil {
		return "", fmt.Errorf("%q does not exist", shortPath(rel))
	}
	if !within(realDir, real) {
		return "", fmt.Errorf("%q is outside the plugin's folder", shortPath(rel))
	}
	fi, err := os.Stat(real)
	if err != nil || fi.IsDir() {
		return "", fmt.Errorf("%q is not a file", shortPath(rel))
	}
	return p, nil
}

// notThere is inside's error for a program path that does not exist in a
// plugin's folder that does; a folder that is gone is another error.
type notThere string

func (e notThere) Error() string { return fmt.Sprintf("%q does not exist", string(e)) }

// within reports whether p is dir or lies under it.
func within(dir, p string) bool {
	r, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r)
}

// cleanText leaves out control characters and invalid bytes and the
// spaces around them, and cuts the text to max characters.
func cleanText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}
