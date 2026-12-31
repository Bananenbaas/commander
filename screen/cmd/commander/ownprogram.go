// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	trialTime     = 10 * time.Second
	startLockWait = 2 * time.Second
	cleanPause    = 500 * time.Millisecond
	cleanTries    = 10
)

type ownProgram struct {
	disk  *ownfiles.Disk
	files updateFiles
	logf  func(string, ...any)

	trial, lockWait, pause time.Duration

	hadFiles bool
	isBack   bool
	from     string

	mu        sync.Mutex
	unlock    func() error
	isOnTrial bool
	wasUp     bool
}

func newOwnProgram(exe string, files updateFiles, logf func(string, ...any)) *ownProgram {
	return &ownProgram{
		disk: ownfiles.NewDisk(exe, logf), files: files, logf: logf,
		trial: trialTime, lockWait: startLockWait, pause: cleanPause,
	}
}

func (o *ownProgram) lock() bool {
	unlock, err := ownfiles.Lock(filepath.Dir(o.disk.Exe), o.lockWait)
	if err != nil {
		o.logf("the files of an update stay as they are: %v", err)
		return false
	}
	o.unlock = unlock
	return true
}

func (o *ownProgram) release() {
	if o.unlock == nil {
		return
	}
	if err := o.unlock(); err != nil {
		o.logf("letting go of the files of an update: %v", err)
	}
	o.unlock = nil
}

const lastWithoutNotes = "v0.3.0-beta.3"

func notedNothing(tag string) bool {
	v, err := update.ParseVersion(tag)
	last, lerr := update.ParseVersion(lastWithoutNotes)
	return err == nil && lerr == nil && v.Compare(last) <= 0
}

func (o *ownProgram) left(updatedFrom string) ownfiles.Left {
	left, err := o.files.left(o.disk.Exe)
	if err != nil {
		o.logf("what an update left isn't known: %v", err)
		return ownfiles.Left{}
	}
	if left == (ownfiles.Left{}) && notedNothing(updatedFrom) {
		left.Old = filepath.Base(o.disk.Exe) + oldSuffix
	}
	if left.Old != "" {
		left.From, left.To = updatedFrom, version
	}
	return left
}

func (o *ownProgram) start(updatedFrom string) ownfiles.Then {
	left := o.left(updatedFrom)
	if left == (ownfiles.Left{}) && o.disk.IsClean() {
		return ownfiles.GoOn
	}
	o.hadFiles = true
	if !o.lock() {
		return ownfiles.GoOn
	}
	seen, then, err := o.disk.Run(ownfiles.Start, left)
	if err != nil {
		o.logf("after an update: %v", err)
	}
	if j := seen.Journal; j != nil {
		o.from = j.From
		o.wasUp = j.State == ownfiles.Up && seen.Exe == ownfiles.New
		o.isBack = j.State == ownfiles.Undone && seen.Exe == ownfiles.Old && !j.Adopted
		if then == ownfiles.StartOld {
			o.noteWayBack(seen)
		}
	}
	o.isOnTrial = then == ownfiles.OnTrial
	return then
}

func (o *ownProgram) noteWayBack(seen ownfiles.Seen) {
	name := seen.Journal.New
	if slices.Contains([]ownfiles.Kind{ownfiles.Other, ownfiles.Unread}, seen.New) {
		name = seen.Spare
	}
	if err := o.files.save(beside(o.disk.Exe, name), beside(o.disk.Exe, seen.Journal.Old)); err != nil {
		o.logf("the files of an update are not noted: %v", err)
	}
}

func (o *ownProgram) startOld(start starter, args []string) error {
	o.release()
	defer o.disk.LetGo()
	_, err := start(o.disk.Exe, args, o.disk.InPlace())
	return err
}

func (o *ownProgram) onTrial() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.isOnTrial
}

func (o *ownProgram) comeUp() (isFirst bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.isOnTrial {
		return false
	}
	if _, _, err := o.disk.Run(ownfiles.Ready, ownfiles.Left{}); err != nil {
		o.logf("that Commander came up isn't noted: %v", err)
		if err := o.disk.Forget(); err != nil {
			o.logf("the note of the update stays: %v", err)
		}
	}
	o.isOnTrial = false
	return true
}

func (o *ownProgram) ended() {
	if o != nil {
		o.comeUp()
	}
}

func (o *ownProgram) settle(ctx context.Context, isUp func()) (isClean bool) {
	if o == nil || !o.hadFiles {
		return true
	}
	if o.unlock == nil {
		return false
	}
	if o.onTrial() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(o.trial):
		}
		o.wasUp = o.comeUp()
	}
	if o.wasUp {
		isUp()
	}
	defer o.release()
	var err error
	for range cleanTries {
		if err = o.clean(ownfiles.Clean, ownfiles.Left{}); err == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(o.pause):
		}
	}
	o.logf("files of an update stay until the next start: %v", err)
	return false
}

func (o *ownProgram) clean(m ownfiles.Moment, left ownfiles.Left) error {
	seen, _, err := o.disk.Run(m, left)
	if err != nil {
		return err
	}
	if !o.disk.IsClean() {
		return errOldStays
	}
	return o.files.forget(o.disk.Exe, seen.Journal == nil)
}

func (o *ownProgram) setup() {
	left := o.left("")
	if left == (ownfiles.Left{}) && o.disk.IsClean() || !o.lock() {
		return
	}
	defer o.release()
	if err := o.clean(ownfiles.Setup, left); err != nil {
		o.logf("setup: files of an update stay: %v", err)
	}
}
