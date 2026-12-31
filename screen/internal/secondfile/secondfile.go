// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"context"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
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
	Lock    func() (unlock func(), err error)
	Logf    func(string, ...any)
}

var ErrBusy = errors.New("an update or a download is busy")

type File struct {
	o             Options
	own           update.Second
	askedByItself atomic.Bool

	aside                   func(from, to string) error
	promote                 func(h *ownfiles.Held, to string) error
	pause, patience         time.Duration
	fetchLimit, updateLimit time.Duration
}

func New(o Options) *File {
	if o.Lock == nil {
		var mu sync.Mutex
		o.Lock = func() (func(), error) {
			if !mu.TryLock() {
				return nil, ErrBusy
			}
			return mu.Unlock, nil
		}
	}
	f := &File{
		o: o, aside: os.Rename, promote: (*ownfiles.Held).MoveToFree,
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
	return f.path(f.own.Name), sumText(f.own), true
}

func (f *File) Look() State {
	switch {
	case f.own.Name == "":
		return None
	case f.o.Exe == "":
		return Unreadable
	}
	state, err := lookAt(f.path(f.own.Name), sumText(f.own))
	if err != nil {
		f.o.Logf("%s can't be read: %v", f.own.Name, err)
	}
	return state
}

func sumText(s update.Second) string { return hex.EncodeToString(s.Sum[:]) }

func lookAt(path, sum string) (State, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return whyNot(err)
	}
	if !fi.Mode().IsRegular() || fi.Size() > update.MaxSecondSize {
		return Other, nil
	}
	got, err := ownfiles.SumOf(path)
	switch {
	case ownfiles.IsOther(err):
		return Other, nil
	case err != nil:
		return whyNot(err)
	case got != sum:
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
	if err := f.note(f.path(f.own.Name), sumText(f.own)); err != nil {
		f.o.Logf("%s is not noted: %v", f.own.Name, err)
	}
}
