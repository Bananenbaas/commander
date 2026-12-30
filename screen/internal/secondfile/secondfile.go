// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/plugin"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

type State string

const (
	None       State = "none"
	Ready      State = "ready"
	Missing    State = "missing"
	Other      State = "another file"
	Unreadable State = "can't be read"
)

type Client interface {
	DownloadSecond(ctx context.Context, tag string, s update.Second, dst string) error
}

type Options struct {
	Exe     string
	Version string
	Built   string
	Client  Client
	Lock    func() bool
	Unlock  func()
	Logf    func(string, ...any)
}

type File struct {
	o             Options
	own           update.Second
	askedByItself atomic.Bool

	rename                  func(from, to string) error
	pause, patience         time.Duration
	fetchLimit, updateLimit time.Duration
}

func New(o Options) *File {
	if o.Lock == nil {
		var mu sync.Mutex
		o.Lock, o.Unlock = mu.TryLock, mu.Unlock
	}
	f := &File{
		o: o, rename: os.Rename,
		pause: 250 * time.Millisecond, patience: 5 * time.Second,
		fetchLimit: 5 * time.Minute, updateLimit: time.Minute,
	}
	if _, err := update.ParseVersion(o.Version); err != nil {
		return f
	}
	own, err := update.ParseSecond(o.Built, o.Version)
	if err != nil {
		o.Logf("this Commander has no second file: %v", err)
		return f
	}
	f.own = own
	return f
}

func (f *File) path(name string) string { return filepath.Join(filepath.Dir(f.o.Exe), name) }

func (f *File) usable() bool { return f.own.Name != "" && f.o.Exe != "" }

func (f *File) Program() (path, sum string, ok bool) {
	if !f.usable() {
		return "", "", false
	}
	return f.path(f.own.Name), hex.EncodeToString(f.own.Sum[:]), true
}

func (f *File) Look() State {
	switch {
	case f.own.Name == "":
		return None
	case f.o.Exe == "":
		return Unreadable
	}
	return f.look(f.own)
}

func (f *File) look(s update.Second) State {
	state, err := lookAt(f.path(s.Name), s.Sum)
	if err != nil {
		f.o.Logf("%s can't be read: %v", s.Name, err)
	}
	return state
}

func lookAt(path string, sum [sha256.Size]byte) (State, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return whyNot(err)
	}
	if !fi.Mode().IsRegular() || fi.Size() > update.MaxSecondSize {
		return Other, nil
	}
	held, err := plugin.OpenHeld(path)
	if err != nil {
		return whyNot(err)
	}
	defer held.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(held, update.MaxSecondSize+1)); err != nil {
		return Unreadable, err
	}
	if [sha256.Size]byte(h.Sum(nil)) != sum {
		return Other, nil
	}
	return Ready, nil
}

func whyNot(err error) (State, error) {
	if errors.Is(err, fs.ErrNotExist) {
		return Missing, nil
	}
	return Unreadable, err
}

func (f *File) Keep() {
	if !f.usable() {
		return
	}
	state := f.Look()
	f.o.Logf("%s: %s", f.own.Name, state)
	if state != Ready {
		return
	}
	if err := f.note(f.path(f.own.Name)); err != nil {
		f.o.Logf("%s is not noted: %v", f.own.Name, err)
	}
}
