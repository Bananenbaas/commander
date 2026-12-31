// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/update"
)

const (
	NewSuffix = ".new"
	OldSuffix = ".old"

	journalSuffix = ".update"
	draftSuffix   = ".update.tmp"
	maxJournal    = 64 << 10
	journalStart  = `{"state":`
)

type State string

const (
	Made   State = "made"
	Tried  State = "tried"
	Up     State = "up"
	Undone State = "undone"
)

type Journal struct {
	State   State  `json:"state"`
	From    string `json:"from"`
	To      string `json:"to"`
	Old     string `json:"old"`
	New     string `json:"new"`
	OldSum  string `json:"oldSum"`
	NewSum  string `json:"newSum"`
	Adopted bool   `json:"adopted,omitempty"`
}

var (
	ErrInTheWay = errors.New("Commander didn't make this file")
	errUnknown  = errors.New("it says nothing that this Commander knows")
)

func isSum(text string) bool {
	b, err := hex.DecodeString(text)
	return err == nil && len(b) == sha256.Size
}

func (j *Journal) isGood(exe string) bool {
	isNamed := func(name, suffix string) bool {
		return update.IsSpareName(strings.ToLower(name), strings.ToLower(exe+suffix))
	}
	return slices.Contains([]State{Made, Tried, Up, Undone}, j.State) &&
		isNamed(j.Old, OldSuffix) && isNamed(j.New, NewSuffix) && isSum(j.OldSum) && isSum(j.NewSum)
}

func (j *Journal) isWayBack(name, sum string) bool {
	return name != "" && strings.EqualFold(j.Old, name) && (sum == "" || j.OldSum == sum)
}

func (j *Journal) isSameUpdate(as Journal) bool {
	return j.isWayBack(as.Old, as.OldSum) && j.NewSum == as.NewSum
}

func isOurs(content []byte) bool {
	return len(bytes.Trim(content, "\x00")) == 0 || bytes.HasPrefix(content, []byte(journalStart))
}

func (d *Disk) content(name string) (content []byte, isThere bool, err error) {
	f, err := openShared(d.at(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	defer f.Close()
	content, err = io.ReadAll(io.LimitReader(f, maxJournal))
	return content, true, err
}

func (d *Disk) ours(name string) (content []byte, isThere bool, err error) {
	err = d.patiently(func() error {
		content, isThere, err = d.content(name)
		return err
	})
	if errors.Is(err, errNoFile) || err == nil && !isOurs(content) {
		err = &fs.PathError{Op: "read", Path: d.at(name), Err: ErrInTheWay}
	}
	return content, isThere, err
}

func (d *Disk) read() (*Journal, error) {
	content, isThere, err := d.ours(d.name() + journalSuffix)
	if err != nil || !isThere {
		return nil, err
	}
	return d.journalIn(content)
}

func (d *Disk) journalIn(content []byte) (*Journal, error) {
	var j Journal
	if err := json.Unmarshal(content, &j); err != nil || !j.isGood(d.name()) {
		return nil, fmt.Errorf("%w: %q", errUnknown, content)
	}
	return &j, nil
}

func (d *Disk) write(j Journal) error {
	text, err := json.Marshal(j)
	if err != nil {
		return err
	}
	text = append(text, '\n')
	content, isThere, err := d.ours(d.name() + journalSuffix)
	if err != nil {
		return err
	}
	err = d.replaceNote(text)
	if err == nil || !isThere {
		return err
	}
	if was, _ := d.journalIn(content); was == nil || !was.isSameUpdate(j) {
		return err
	}
	d.Logf("the note about the update is written over in its place, because there can't be a new one: %v", err)
	return d.overwriteNote(text, len(content))
}

func (d *Disk) replaceNote(text []byte) error {
	name, draft := d.name()+journalSuffix, d.name()+draftSuffix
	if err := d.discard(draft); err != nil {
		return err
	}
	f, err := d.create(d.at(draft))
	if err != nil {
		return err
	}
	_, err = f.Write(text)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		d.between()
		err = d.patiently(func() error { return os.Rename(d.at(draft), d.at(name)) })
	}
	if err != nil {
		os.Remove(d.at(draft))
	}
	return err
}

func (d *Disk) overwriteNote(text []byte, size int) error {
	if n := size - len(text); n > 0 {
		text = append(text, bytes.Repeat([]byte(" "), n)...)
	}
	f, err := regular(d.at(d.name()+journalSuffix), openToWrite)
	if err != nil {
		return err
	}
	_, err = f.WriteAt(text, 0)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func (d *Disk) discard(name string) error {
	_, isThere, err := d.ours(name)
	if err != nil || !isThere {
		return err
	}
	return d.patiently(func() error { return removed(os.Remove(d.at(name))) })
}

func removed(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
