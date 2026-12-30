// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"

	"github.com/BurntSushi/toml"

	"github.com/Bananenbaas/commander/screen/internal/action"
	"github.com/Bananenbaas/commander/screen/internal/folder"
)

const Folder = folder.Plugins

const ManifestFile = "plugin.toml"

type Manifest struct {
	ID         string
	Dir        string
	Name       string
	Program    string
	Args       []string
	Err        string
	Unreadable bool
	NoProgram  bool
	readErr    error
}

type rawManifest struct {
	Name    string   `toml:"name"`
	Program string   `toml:"program"`
	Args    []string `toml:"args"`
}

const maxName = 64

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

func readManifest(root, id string) Manifest {
	m := Manifest{ID: id, Dir: filepath.Join(root, id), Name: id}
	data, err := os.ReadFile(filepath.Join(m.Dir, ManifestFile))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			m.readErr = err
		}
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
		if isFileError(err) {
			m.readErr = err
		}
		return m
	}
	if data, err := inData(m.Dir, p); data {
		m.readErr = err
		m.Err = fmt.Sprintf("%s: program: %q is in the %s folder, which the fingerprint leaves out", ManifestFile, shortPath(raw.Program), DataFolder)
		return m
	}
	m.Program = p
	return m
}

func isFileError(err error) bool {
	const invalidName, nameTooLong = syscall.Errno(123), syscall.Errno(206)
	var code syscall.Errno
	if !errors.As(err, &code) || code == syscall.EINVAL || code == syscall.ENOTDIR || code == syscall.ENAMETOOLONG {
		return false
	}
	return runtime.GOOS != "windows" || code != invalidName && code != nameTooLong
}

func inData(dir, p string) (bool, error) {
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return true, nil
	}
	first, _, sub := strings.Cut(filepath.ToSlash(rel), "/")
	if !sub {
		return false, nil
	}
	if strings.TrimRight(asciiLower(first), ". ") == DataFolder {
		return true, nil
	}
	st, err := os.Stat(filepath.Join(dir, first))
	if err != nil {
		return true, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true, err
	}
	for _, e := range entries {
		if !e.IsDir() || asciiLower(e.Name()) != DataFolder {
			continue
		}
		ds, err := os.Stat(filepath.Join(dir, e.Name()))
		if err != nil || os.SameFile(st, ds) {
			return true, err
		}
	}
	return false, nil
}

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
		return "", unreadable(rel, err)
	}
	if !within(realDir, real) {
		return "", fmt.Errorf("%q is outside the plugin's folder", shortPath(rel))
	}
	fi, err := os.Stat(real)
	if err != nil {
		return "", unreadable(rel, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("%q is not a file", shortPath(rel))
	}
	return p, nil
}

func unreadable(rel string, err error) error {
	var at *fs.PathError
	if errors.As(err, &at) {
		err = at.Err
	}
	return fmt.Errorf("%q cannot be read: %w", shortPath(rel), err)
}

type notThere string

func (e notThere) Error() string { return fmt.Sprintf("%q does not exist", string(e)) }

func within(dir, p string) bool {
	r, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r)
}
