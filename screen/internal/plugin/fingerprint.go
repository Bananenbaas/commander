// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DataFolder is the folder directly inside a plugin's folder where the
// plugin may write. The fingerprint leaves it out (any letter case).
const DataFolder = "data"

// The most a fingerprint reads: the sum of the bytes hashed, and the number
// of files. Over either, Fingerprint fails with ErrPluginTooBig.
const (
	MaxPluginBytes = 256 << 20
	MaxPluginFiles = 10000
)

var (
	// ErrPluginLink: the folder holds an entry that is neither a regular
	// file nor a real folder (a symbolic link, a junction, a device).
	ErrPluginLink = errors.New("plugin folder holds a link or special file")
	// ErrPluginTooBig: the folder is over MaxPluginBytes or MaxPluginFiles.
	ErrPluginTooBig = errors.New("plugin folder is too big")
)

// The limits in force. Tests set smaller ones and restore them.
var (
	limitBytes int64 = MaxPluginBytes
	limitFiles       = MaxPluginFiles
)

// fingerprintPrefix starts every fingerprint and names the format.
const fingerprintPrefix = "sha256-v1:"

// heldFile is a file already open for hashing; rel is its path inside the
// plugin folder with forward slashes.
type heldFile struct {
	rel string
	f   *os.File
}

// candidate is a regular file the walk found: its relative path, its full
// path and what the walk saw of it.
type candidate struct {
	rel  string
	path string
	info fs.FileInfo
}

// beforeOpen is a test hook that runs between the walk and the opening of
// the files.
var beforeOpen func()

// Fingerprint returns the fingerprint of every regular file under dir,
// plugin.toml included. It leaves out a top-level folder named DataFolder
// and files named desktop.ini or Thumbs.db (names compared with ASCII case
// folding only). It refuses links and special files (ErrPluginLink) and
// folders over the limits (ErrPluginTooBig). Errors name files relative to
// dir, never by absolute path.
//
// The fingerprint does not cover NTFS alternate data streams, file
// permission bits, empty folders, or anything under the top-level
// DataFolder. All files are open at the same time while it runs, so a
// folder needs one handle per file.
func Fingerprint(dir string) (string, error) {
	held, err := holdFiles(dir)
	defer release(held)
	if err != nil {
		return "", err
	}
	return fingerprintFrom(held)
}

// release closes files that holdFiles opened.
func release(held []heldFile) {
	for _, h := range held {
		h.f.Close()
	}
}

// holdFiles opens every file the fingerprint covers with openHeld, which on
// Windows keeps them from being changed, renamed or removed until they are
// closed. The caller closes them with release, also after an error: the
// files opened by then are returned with it.
func holdFiles(dir string) ([]heldFile, error) {
	var cands []candidate
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk %s: %w", relOf(dir, path), stripPath(err))
		}
		if path == dir {
			if !d.IsDir() {
				return fmt.Errorf("walk .: %w", ErrPluginLink)
			}
			return nil
		}
		rel := relOf(dir, path)
		name := d.Name()
		if d.IsDir() && !strings.Contains(rel, "/") && asciiLower(name) == DataFolder {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: %w", rel, ErrPluginLink)
		}
		if n := asciiLower(name); n == "desktop.ini" || n == "thumbs.db" {
			return nil
		}
		if len(cands) >= limitFiles {
			return fmt.Errorf("%s: more than %d files: %w", rel, limitFiles, ErrPluginTooBig)
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", rel, stripPath(err))
		}
		cands = append(cands, candidate{rel: rel, path: path, info: info})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if beforeOpen != nil {
		beforeOpen()
	}

	var held []heldFile
	for _, c := range cands {
		f, err := openHeld(c.path)
		if err != nil {
			return held, fmt.Errorf("open %s: %w", c.rel, stripPath(err))
		}
		held = append(held, heldFile{rel: c.rel, f: f})
		st, err := f.Stat()
		if err != nil {
			return held, fmt.Errorf("stat %s: %w", c.rel, stripPath(err))
		}
		if !st.Mode().IsRegular() || !os.SameFile(st, c.info) {
			return held, fmt.Errorf("%s changed while it was read: %w", c.rel, ErrPluginLink)
		}
	}
	return held, nil
}

// asciiLower lowers only the letters A to Z, so names are compared the way
// a case-insensitive Windows folder does and never by Unicode folding.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// fingerprintFrom hashes files from their open handles, from offset 0, and
// builds the fingerprint string. The order of files does not matter. It
// does not close the files.
func fingerprintFrom(files []heldFile) (string, error) {
	if len(files) > limitFiles {
		return "", fmt.Errorf("more than %d files: %w", limitFiles, ErrPluginTooBig)
	}
	sorted := make([]heldFile, len(files))
	copy(sorted, files)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].rel < sorted[j].rel })

	tree := sha256.New()
	var total int64
	for _, h := range sorted {
		if _, err := h.f.Seek(0, io.SeekStart); err != nil {
			return "", fmt.Errorf("read %s: %w", h.rel, stripPath(err))
		}
		fileSum := sha256.New()
		n, err := io.Copy(fileSum, io.LimitReader(h.f, limitBytes-total+1))
		if err != nil {
			return "", fmt.Errorf("read %s: %w", h.rel, stripPath(err))
		}
		total += n
		if total > limitBytes {
			return "", fmt.Errorf("%s: more than %d bytes: %w", h.rel, limitBytes, ErrPluginTooBig)
		}
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(n))
		tree.Write([]byte(h.rel))
		tree.Write([]byte{0})
		tree.Write(size[:])
		tree.Write(fileSum.Sum(nil))
	}
	return fingerprintPrefix + hex.EncodeToString(tree.Sum(nil)), nil
}

// relOf is path relative to dir with forward slashes; it falls back to "."
// so an absolute path never reaches an error text.
func relOf(dir, path string) string {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return "."
	}
	return filepath.ToSlash(rel)
}

// stripPath drops the absolute path an *fs.PathError carries.
func stripPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
