// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	paths "github.com/Bananenbaas/commander/screen/internal/folder"
)

func Version(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:16]
}

type Write struct {
	Rel  string
	Data []byte
	had  *content
}

type content struct {
	data  []byte
	there bool
}

func had(data []byte) *content { return &content{data, data != nil} }

func (w *writer) read(rel string) (content, error) {
	data, err := os.ReadFile(w.abs(rel))
	if errors.Is(err, os.ErrNotExist) {
		return content{}, nil
	}
	return content{data, true}, err
}

func (w *writer) unchanged(rel string, had *content) error {
	if had == nil {
		return nil
	}
	now, err := w.read(rel)
	if err == nil && (now.there != had.there || !bytes.Equal(now.data, had.data)) {
		err = ErrChanged
	}
	return err
}

type writer struct {
	dir       string
	now       func() time.Time
	writeFile func(path string, data []byte) error
	rename    func(from, to string) error
	wait      func(time.Duration)
	remove    func(path string) error
}

func newWriter(dir string) *writer {
	return &writer{
		dir:       dir,
		now:       time.Now,
		writeFile: writeSynced,
		rename:    os.Rename,
		wait:      time.Sleep,
		remove:    os.Remove,
	}
}

func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (w *writer) abs(rel string) string { return filepath.Join(w.dir, filepath.FromSlash(rel)) }

func (w *writer) backup(rel string, lossless func([]byte) bool) (string, error) {
	data, err := os.ReadFile(w.abs(rel))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if lossless(data) {
		return "", nil
	}
	base := strings.ReplaceAll(strings.TrimSuffix(rel, path.Ext(rel)), "/", "-")
	stamp := w.now().Format("20060102-150405")
	if err := os.MkdirAll(w.abs(paths.Changed), 0o755); err != nil {
		return "", err
	}
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s/%s-%s.toml", paths.Changed, base, stamp)
		if n > 1 {
			name = fmt.Sprintf("%s/%s-%s-%d.toml", paths.Changed, base, stamp, n)
		}
		f, err := os.OpenFile(w.abs(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if werr != nil || cerr != nil {
			os.Remove(w.abs(name))
			return "", errors.Join(werr, cerr)
		}
		appdata.Detailf("configuration folder: copied %s to %s before writing it", rel, name)
		return name, nil
	}
}

func (w *writer) put(rel string, data []byte) error { return w.putAt(rel, data, time.Time{}) }

func (w *writer) putAt(rel string, data []byte, at time.Time) error {
	return w.replace(rel, data, at, nil)
}

func (w *writer) replace(rel string, data []byte, at time.Time, had *content) error {
	target := w.abs(rel)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".tmp-*")
	if errors.Is(err, os.ErrPermission) {
		return &os.PathError{Op: "write", Path: filepath.Dir(target), Err: os.ErrPermission}
	}
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := w.writeFile(name, data); err != nil {
		os.Remove(name)
		return err
	}
	if !at.IsZero() {
		if err := os.Chtimes(name, at, at); err != nil {
			appdata.Detailf("configuration folder: the time of %s was not kept: %v", rel, err)
		}
	}
	if err := w.renameTemp(name, target, rel, had); err != nil {
		os.Remove(name)
		return err
	}
	appdata.Detailf("configuration folder: wrote %s", rel)
	return nil
}

func (w *writer) renameTemp(name, target, rel string, had *content) error {
	pause := 10 * time.Millisecond
	remaining := time.Second
	for {
		err := w.unchanged(rel, had)
		if err == nil {
			err = w.rename(name, target)
		}
		if err == nil {
			return nil
		}
		if !fileInUse(err) || pause > remaining {
			return notReplaced(target, err)
		}
		w.wait(pause)
		remaining -= pause
		pause = min(2*pause, 100*time.Millisecond)
	}
}
