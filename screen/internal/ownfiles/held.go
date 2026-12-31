// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

var (
	ErrOtherFile = errors.New("it is not the file that was checked")
	errNoFile    = errors.New("it is no ordinary file")
)

type Held struct {
	f    *os.File
	path string
}

func Hold(path, sum string) (*Held, error) {
	f, err := regular(path, openHeld)
	if err != nil {
		return nil, err
	}
	got, err := sumOf(f)
	if err == nil && got != sum {
		err = fmt.Errorf("%s: %w", path, ErrOtherFile)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &Held{f, path}, nil
}

func (h *Held) File() *os.File { return h.f }

func (h *Held) Path() string { return h.path }

func (h *Held) Close() error { return h.f.Close() }

func (h *Held) MoveToFree(path string) error { return h.move(path, false) }

func (h *Held) replace(path string) error { return h.move(path, true) }

func (h *Held) move(to string, isReplacing bool) error {
	if err := moveFile(h, to, isReplacing); err != nil {
		return &os.LinkError{Op: "rename", Old: h.path, New: to, Err: err}
	}
	h.path = to
	return nil
}

func (h *Held) Delete() error {
	if err := deleteFile(h); err != nil {
		return &fs.PathError{Op: "remove", Path: h.path, Err: err}
	}
	return nil
}

func openShared(path string) (*os.File, error) { return regular(path, openAny) }

func regular(path string, open func(string) (*os.File, error)) (*os.File, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	none := &fs.PathError{Op: "open", Path: path, Err: errNoFile}
	if !fi.Mode().IsRegular() {
		return nil, none
	}
	f, err := open(path)
	if err != nil {
		return nil, err
	}
	if fi, err = f.Stat(); err == nil && !fi.Mode().IsRegular() {
		err = none
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func sumOf(f *os.File) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func SumOf(path string) (string, error) {
	f, err := openShared(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return sumOf(f)
}

func IsOther(err error) bool { return errors.Is(err, ErrOtherFile) || errors.Is(err, errNoFile) }
