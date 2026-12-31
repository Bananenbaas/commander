// SPDX-License-Identifier: GPL-2.0-or-later

package ownfiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/update"
)

type Left struct {
	Old, OldSum string
	New         string
	From, To    string
	KnownSum    string
	IsFirst     bool
}

type Disk struct {
	Exe  string
	Logf func(string, ...any)

	link            func(from, to string) error
	create          func(path string) (*os.File, error)
	replace         func(h *Held, to string) error
	between         func()
	noLinks         bool
	pause, patience time.Duration
	held            *Held
	own             Journal
}

func NewDisk(exe string, logf func(string, ...any)) *Disk {
	return &Disk{
		Exe: exe, Logf: logf,
		link: os.Link, create: createNew, replace: (*Held).replace, between: func() {},
		pause: 100 * time.Millisecond, patience: 5 * time.Second,
	}
}

func createNew(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
}

func (d *Disk) name() string { return filepath.Base(d.Exe) }

func (d *Disk) at(name string) string { return filepath.Join(filepath.Dir(d.Exe), name) }

func (d *Disk) InPlace() *os.File {
	if d.held == nil {
		return nil
	}
	return d.held.File()
}

func (d *Disk) LetGo() {
	if d.held != nil {
		d.held.Close()
		d.held = nil
	}
}

func (d *Disk) IsPending() bool {
	j, err := d.read()
	return err != nil && !errors.Is(err, errUnknown) || j != nil && j.State != Up
}

func (d *Disk) IsClean() bool {
	for _, suffix := range []string{journalSuffix, draftSuffix} {
		_, isThere, err := d.ours(d.name() + suffix)
		if isThere && !errors.Is(err, ErrInTheWay) {
			return false
		}
	}
	return true
}

func (d *Disk) Forget() error {
	return errors.Join(d.discard(d.name()+draftSuffix), d.discard(d.name()+journalSuffix))
}

func (d *Disk) CheckRoom() error {
	for _, suffix := range []string{journalSuffix, draftSuffix} {
		if _, _, err := d.ours(d.name() + suffix); err != nil {
			return err
		}
	}
	return nil
}

func (d *Disk) Hold(path, sum string) (held *Held, err error) {
	err = d.patiently(func() (err error) {
		held, err = Hold(path, sum)
		return err
	})
	return held, err
}

func (d *Disk) Swap(j Journal, in *Held) error {
	sum, err := SumOf(d.Exe)
	if err != nil {
		return err
	}
	if j.OldSum != "" && j.OldSum != sum {
		return fmt.Errorf("%s: %w", d.Exe, ErrOtherFile)
	}
	d.LetGo()
	d.held = in
	j.OldSum = sum
	d.own = j
	err = d.exchange(func() ([]Step, Then) {
		return Plan(Swap, Seen{Journal: &j, Exe: Old, New: New, NoLinks: d.noLinks}, d.name())
	})
	if err == nil {
		return nil
	}
	for range 2 {
		d.LetGo()
		if _, _, back := d.Run(Failed, Left{}); back != nil {
			d.Logf("the update that failed isn't cleaned up: %v", back)
		}
	}
	return err
}

func (d *Disk) Run(m Moment, left Left) (Seen, Then, error) {
	var seen Seen
	var then Then
	isStuck := false
	plan := func() (steps []Step, _ Then) {
		seen = d.look(left)
		seen.IsStuck = isStuck
		steps, then = Plan(m, seen, d.name())
		return steps, then
	}
	err := d.exchange(plan)
	if err != nil && then == StartOld && seen.Exe == Unread {
		d.Logf("%s can't be replaced, so it is moved aside: %v", d.name(), err)
		isStuck = true
		err = d.exchange(plan)
	}
	if m == Ready && seen.Trouble != nil && !errors.Is(seen.Trouble, ErrInTheWay) {
		err = seen.Trouble
	}
	if err != nil && then == StartOld && d.look(left).Exe != Old {
		then = GoOn
		if m == Start {
			then = OnTrial
		}
	}
	switch {
	case seen.Journal != nil:
	case seen.IsUnknown && (m == Clean || m == Setup):
		err = errors.Join(err, d.Forget())
	case m == Start || m == Clean || m == Setup:
		err = errors.Join(err, d.discard(d.name()+draftSuffix))
	}
	return seen, then, err
}

func (d *Disk) exchange(plan func() ([]Step, Then)) error {
	steps, _ := plan()
	err := d.do(steps)
	if errors.Is(err, errNoLinks) {
		d.noLinks = true
		steps, _ = plan()
		err = d.do(steps)
	}
	return err
}

func (d *Disk) look(left Left) Seen {
	s := Seen{NoLinks: d.noLinks}
	j, err := d.read()
	if err != nil {
		d.Logf("the note of an update can't be used: %v", err)
		s.IsUnknown = errors.Is(err, errUnknown)
		if !s.IsUnknown {
			s.Trouble = err
			return s
		}
	}
	if j != nil {
		s.Exe = d.kind(d.name(), j)
	}
	if left.Old != "" && (j == nil || s.Exe == Other || j.Adopted && left.IsFirst) {
		if earlier := d.earlier(left); earlier != nil {
			j = earlier
			s.Exe = d.kind(d.name(), j)
		}
	}
	if j == nil {
		return s
	}
	s.Journal, s.Old, s.New = j, d.kind(j.Old, j), d.kind(j.New, j)
	s.IsNoted = j.isWayBack(d.own.Old, d.own.OldSum) || j.isWayBack(left.Old, left.OldSum) || left.KnownSum != "" && left.KnownSum == j.OldSum
	if s.Spare, err = d.spare(); err != nil {
		d.Logf("there is no free name for a program: %v", err)
	}
	return s
}

func (d *Disk) spare() (string, error) {
	path, err := update.SpareName(d.Exe + NewSuffix)
	return filepath.Base(path), err
}

func (d *Disk) earlier(left Left) *Journal {
	oldSum, err := d.sum(left.Old)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			d.Logf("the program of before an update can't be read: %v", err)
		}
		return nil
	}
	if left.OldSum != "" && left.OldSum != oldSum {
		d.Logf("%s isn't the program of before an update", left.Old)
		return nil
	}
	newSum, err := d.sum(d.name())
	if err != nil {
		d.Logf("Commander can't read its own program: %v", err)
		return nil
	}
	name := left.New
	if name == "" {
		name = d.name() + NewSuffix
	}
	if _, err := os.Lstat(d.at(name)); !errors.Is(err, fs.ErrNotExist) {
		if name, err = d.spare(); err != nil {
			return nil
		}
	}
	return &Journal{State: Made, From: left.From, To: left.To, Old: left.Old, New: name, OldSum: oldSum, NewSum: newSum, Adopted: true}
}

func (d *Disk) sum(name string) (sum string, err error) {
	err = d.patiently(func() (err error) {
		sum, err = SumOf(d.at(name))
		return err
	})
	return sum, err
}

func (d *Disk) kind(name string, j *Journal) Kind {
	sum, err := d.sum(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return None
	case IsOther(err):
		return Other
	case err != nil:
		d.Logf("%s can't be read: %v", name, err)
		return Unread
	case sum == j.OldSum:
		return Old
	case sum == j.NewSum:
		return New
	}
	return Other
}

var errNoLinks = errors.New("no second name for a file here")

func (d *Disk) do(steps []Step) error {
	for i, s := range steps {
		err := d.step(s)
		if err == nil {
			continue
		}
		err = fmt.Errorf("%s %s: %w", s.Do, s.From, err)
		if s.Do == Write && s.Journal.State == Undone {
			d.Logf("going back without a note about it: %v", err)
			continue
		}
		if i > 0 && steps[i-1].Do == Aside {
			err = errors.Join(err, os.Rename(d.at(steps[i-1].To), d.Exe))
		}
		return err
	}
	return nil
}

func (d *Disk) step(s Step) error {
	switch s.Do {
	case Write:
		if err := d.write(s.Journal); err != nil {
			return err
		}
		d.Logf("noted about the update: %s", s.Journal.State)
	case Link:
		if err := d.patiently(func() error { return d.link(d.at(s.From), d.at(s.To)) }); err != nil {
			if !isUnknown(err) {
				return err
			}
			d.Logf("%s gets no second name: %v", s.From, err)
			return errNoLinks
		}
		d.Logf("%s is also %s now", s.From, s.To)
	case Aside:
		if err := d.patiently(func() error { return os.Rename(d.at(s.From), d.at(s.To)) }); err != nil {
			return err
		}
		d.Logf("%s became %s", s.From, s.To)
	case Put:
		if err := d.put(s); err != nil {
			return err
		}
		d.Logf("%s became %s", s.From, s.To)
	case Delete:
		return d.delete(s)
	case Drop:
		if err := d.Forget(); err != nil {
			return err
		}
		d.Logf("removed the note about the update")
	}
	return nil
}

func (d *Disk) put(s Step) error {
	return d.patiently(func() error {
		if d.held == nil || d.held.Path() != d.at(s.From) {
			d.LetGo()
			held, err := Hold(d.at(s.From), s.Sum)
			if err != nil {
				return err
			}
			d.held = held
		}
		return d.replace(d.held, d.at(s.To))
	})
}

func (d *Disk) delete(s Step) error {
	held, err := Hold(d.at(s.From), s.Sum)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case IsOther(err):
		d.Logf("%s stays: %v", s.From, err)
		return nil
	case err != nil:
		return err
	}
	defer held.Close()
	if err := held.Delete(); err != nil {
		return err
	}
	d.Logf("removed %s", s.From)
	return nil
}

func (d *Disk) patiently(try func() error) error {
	deadline := time.Now().Add(d.patience)
	for {
		err := try()
		if err == nil || !isBusy(err) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(d.pause)
	}
}
