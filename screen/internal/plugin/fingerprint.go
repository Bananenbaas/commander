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
	"runtime"
	"sort"
	"strings"
	"syscall"
)

const DataFolder = "data"

const (
	MaxPluginBytes = 256 << 20
	MaxPluginFiles = 10000
)

var (
	ErrPluginLink   = errors.New("plugin folder holds a link or special file")
	ErrPluginTooBig = errors.New("plugin folder is too big")
	ErrFiles        = errors.New("the plugin's files cannot be read")
)

func filesCause(err error) string {
	if errors.Is(err, ErrPluginLink) || errors.Is(err, ErrPluginTooBig) {
		return ""
	}
	if isInUse(err) {
		return StatusFilesInUse
	}
	return StatusFiles
}

func isInUse(err error) bool {
	const sharing, lock = syscall.Errno(32), syscall.Errno(33)
	return runtime.GOOS == "windows" && (errors.Is(err, sharing) || errors.Is(err, lock))
}

func FilesReason(err error) string {
	if isInUse(err) {
		return filesInUse + " Close that program, then try again."
	}
	return filesUnreadable
}

func filesError(id string, err error) error {
	err = fmt.Errorf("fingerprinting plugin %s: %w", id, err)
	if filesCause(err) == "" {
		return err
	}
	return fmt.Errorf("%w: %w", ErrFiles, err)
}

var (
	limitBytes int64 = MaxPluginBytes
	limitFiles       = MaxPluginFiles
)

const fingerprintPrefix = "sha256-v1:"

type heldFile struct {
	rel string
	f   *os.File
}

type candidate struct {
	rel  string
	path string
	info fs.FileInfo
}

var beforeOpen func()

func Fingerprint(dir string) (string, error) {
	held, err := holdFiles(dir)
	defer release(held)
	if err != nil {
		return "", err
	}
	return fingerprintFrom(held)
}

func release(held []heldFile) {
	for _, h := range held {
		h.f.Close()
	}
}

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
		f, err := OpenHeld(c.path)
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

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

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

func relOf(dir, path string) string {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return "."
	}
	return filepath.ToSlash(rel)
}

func stripPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}
