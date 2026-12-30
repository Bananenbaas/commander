// SPDX-License-Identifier: GPL-2.0-or-later

package secondfile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/appdata"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

type Outcome string

const (
	Fetched    Outcome = "ready"
	Busy       Outcome = "busy"
	NoInternet Outcome = "noInternet"
	CantSave   Outcome = "cantSave"
	Gone       Outcome = "gone"
	Failed     Outcome = "failed"
)

var (
	errNotSaved = errors.New("not saved")
	errGone     = errors.New("gone after the download")
	errHeld     = errors.New("another program holds it")
)

func (f *File) Fetch(ctx context.Context) Outcome {
	isLocked := f.o.Lock()
	if isLocked {
		defer f.o.Unlock()
	}
	switch state := f.Look(); {
	case state == Ready:
		return Fetched
	case !f.usable():
		f.o.Logf("there is no second file to fetch")
		return Failed
	case !isLocked:
		return Busy
	}
	ctx, cancel := context.WithTimeout(ctx, f.fetchLimit)
	defer cancel()
	if err := f.get(ctx, f.o.Version, f.own); err != nil {
		f.o.Logf("%s is not fetched: %v", f.own.Name, err)
		return outcomeOf(err)
	}
	outcome := f.afterwards(ctx)
	f.o.Logf("%s after the download: %s", f.own.Name, outcome)
	return outcome
}

func outcomeOf(err error) Outcome {
	switch {
	case errors.Is(err, update.ErrNotConnected):
		return NoInternet
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return Failed
	case errors.Is(err, errGone):
		return Gone
	case errors.Is(err, errNotSaved):
		return CantSave
	}
	return Failed
}

func (f *File) afterwards(ctx context.Context) Outcome {
	state := Unreadable
	_ = f.patiently(ctx, func() error {
		if state = f.Look(); state == Unreadable {
			return errHeld
		}
		return nil
	})
	switch state {
	case Ready:
		return Fetched
	case Missing:
		return Gone
	case Unreadable:
		return CantSave
	}
	return Failed
}

func (f *File) ByItself(ctx context.Context, isUpdated, isNeeded bool) (outcome Outcome, isAsked bool) {
	if !isUpdated || !isNeeded || !f.usable() || f.Look() == Ready || f.askedByItself.Swap(true) {
		return "", false
	}
	return f.Fetch(ctx), true
}

func (f *File) WithUpdate(ctx context.Context, tag string, sums []byte) {
	if f.o.Exe == "" {
		return
	}
	s, err := update.PickSecond(sums, tag)
	if err != nil {
		f.o.Logf("the update to %s goes on without a second file: %v", tag, err)
		return
	}
	if s.Name == f.own.Name && s.Sum != f.own.Sum {
		f.o.Logf("%s has another sum in %s than in this Commander, so it stays as it is", s.Name, tag)
		return
	}
	if f.look(s) == Ready {
		f.o.Logf("%s is unchanged in %s", s.Name, tag)
		return
	}
	f.o.Logf("downloading %s", s.Name)
	ctx, cancel := context.WithTimeout(ctx, f.updateLimit)
	defer cancel()
	if err := f.get(ctx, tag, s); err != nil {
		f.o.Logf("the update to %s goes on without %s: %v", tag, s.Name, err)
		return
	}
	f.o.Logf("%s is there for Commander %s", s.Name, tag)
}

func (f *File) get(ctx context.Context, tag string, s update.Second) error {
	path := f.path(s.Name)
	download, err := update.SpareName(path + newSuffix)
	if err == nil {
		err = f.note(download)
	}
	if err != nil {
		return notSaved(err)
	}
	err = f.o.Client.DownloadSecond(ctx, tag, s, download)
	isAboutTheFile := isAbout(err, download)
	switch {
	case isAboutTheFile && errors.Is(err, fs.ErrExist):
		return notSaved(errors.Join(err, forget(download)))
	case isAboutTheFile:
		err = notSaved(err)
	case err == nil:
		err = f.place(ctx, download, path)
	}
	if err == nil {
		if ferr := forget(download); ferr != nil {
			f.o.Logf("the note of a download stays: %v", ferr)
		}
		return nil
	}
	if rerr := remove(download); rerr != nil {
		f.o.Logf("the download of %s is left for the next start: %v", s.Name, rerr)
		return err
	}
	return errors.Join(err, forget(download))
}

func (f *File) place(ctx context.Context, download, path string) error {
	if err := f.clear(ctx, path); err != nil {
		return notSaved(err)
	}
	if err := f.note(path); err != nil {
		return notSaved(err)
	}
	err := f.patiently(ctx, func() error { return f.rename(download, path) })
	if err == nil {
		return nil
	}
	if !isThere(path) {
		err = errors.Join(err, forget(path))
	}
	if !isThere(download) {
		return fmt.Errorf("%w: %w", errGone, err)
	}
	return notSaved(err)
}

func (f *File) clear(ctx context.Context, path string) error {
	if !isThere(path) {
		return nil
	}
	notes, err := appdata.LoadDevicesFiles()
	if err != nil {
		return err
	}
	if slices.Contains(notes, path) {
		return f.patiently(ctx, func() error { return remove(path) })
	}
	aside, err := update.SpareName(path + oldSuffix)
	if err != nil {
		return err
	}
	if err := f.patiently(ctx, func() error { return f.rename(path, aside) }); err != nil {
		return err
	}
	f.o.Logf("Commander didn't make the file %s, so it is kept as %s", path, aside)
	return nil
}

func (f *File) patiently(ctx context.Context, try func() error) error {
	deadline := time.Now().Add(f.patience)
	for {
		err := try()
		if err == nil || errors.Is(err, fs.ErrNotExist) || !time.Now().Before(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), err)
		case <-time.After(f.pause):
		}
	}
}

func notSaved(err error) error { return fmt.Errorf("%w: %w", errNotSaved, err) }

func isAbout(err error, path string) bool {
	var pe *fs.PathError
	return errors.As(err, &pe) && pe.Path == path
}
