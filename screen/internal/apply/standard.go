// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"context"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/standard"
)

// ReadStandard reads the names table and every profile's 0x29, 0x25 and
// 0x11, in that order, profile 0 to 4. It switches nothing and writes
// nothing: the tables of a profile that is not active read the same. The
// first read that fails ends it with the table and profile named, and there
// is no snapshot then.
func ReadStandard(kb Keyboard) (*standard.Snapshot, error) {
	s := new(standard.Snapshot)
	var err error
	if s.Names, err = kb.ReadNamesTable(); err != nil {
		return nil, fmt.Errorf("profile names: %w", err)
	}
	for p := range standard.Profiles {
		if s.Buttons[p], err = kb.ReadButtons(byte(p)); err != nil {
			return nil, fmt.Errorf("profile %d: button table: %w", p, err)
		}
		if s.Types[p], err = kb.ReadTypes(byte(p)); err != nil {
			return nil, fmt.Errorf("profile %d: type table: %w", p, err)
		}
		if s.Lights[p], err = kb.ReadLightsTable(byte(p)); err != nil {
			return nil, fmt.Errorf("profile %d: lighting table: %w", p, err)
		}
	}
	if err := s.Check(); err != nil {
		return nil, err
	}
	return s, nil
}

// EnsureStandard takes the standard when dir has no snapshot and the ledger
// is untouched, which is a keyboard kb7screen never wrote to from this
// folder: it reads the keyboard in full and only then saves, with info.Kind
// set from standard.Kind. It reports whether it took one. A read that fails
// leaves no snapshot behind, and the caller must then write nothing.
//
// A ledger that records anything (a position, a picture it uploaded, an
// original) and no snapshot is a keyboard that was changed before a snapshot
// could be taken, also when every position was given back since: the names
// and stored lighting kb7screen wrote are still on it. Nothing is read from
// it, and its standard is the built-in one (standard.Resolve). A
// standard.toml that cannot be read counts as a snapshot: it is never
// replaced here.
func EnsureStandard(kb Keyboard, l *ledger.Ledger, dir string, info standard.Info) (taken bool, err error) {
	if !l.Untouched() || hasSnapshot(dir) {
		return false, nil
	}
	s, err := ReadStandard(kb)
	if err != nil {
		return false, err
	}
	info.Kind = standard.Kind(s)
	if err := standard.Save(dir, s, info); err != nil {
		return false, err
	}
	return true, nil
}

// hasSnapshot reports whether dir holds a standard.toml, readable or not.
func hasSnapshot(dir string) bool {
	_, err := standard.ReadInfo(dir)
	return !errors.Is(err, standard.ErrNone)
}

// WriteStandard writes s to the keyboard, whole: the names table, and then
// for every profile, 0 to 4, its 0x29 table, its 0x25 table, after which it
// waits for the keyboard's redraw, and its 0x11 table. It switches to each
// profile to write it, as a table goes to the profile that is active, and
// ends on profile 0. active is the profile the caller saw the keyboard on
// (NoProfile: not known), as for ApplyOn. Only reports that Apply sends are
// sent; the keyboard's own reset command is not among them.
//
// Once a profile is written, the ledger releases its positions and drops
// their originals: they are no longer kb7screen's. The released positions
// are reported as Restored and the profile as Written; Began says that a
// table was sent at all. The slots keep their
// known content, so a later Apply need not send pictures the keyboard still
// holds. save, which may be nil, is called after every profile; the caller
// must also save after WriteStandard returns, whether or not it failed.
//
// Nothing is retried. An error names the profile it stopped at, and after a
// type table the keyboard did not redraw for, no switch follows. The profiles
// written before it stay released, so the ledger is true after a failure, and
// WriteStandard can be run again: it writes everything again. A cancelled ctx
// stops it only before a profile, never within one; it then returns
// ErrStopped.
func WriteStandard(ctx context.Context, kb Keyboard, s *standard.Snapshot, l *ledger.Ledger, save func() error, active int) (rep Report, err error) {
	rep.On = NoProfile
	if err := s.Check(); err != nil {
		return rep, err
	}
	if err := stopped(ctx); err != nil {
		return rep, err
	}
	if err := kb.EnableNotifications(); err != nil {
		return rep, err
	}
	sess := newSession(kb, active)
	defer func() { rep.On = sess.active }()
	// The names need no profile to be active.
	rep.Began = true
	if err := kb.WriteNamesTable(s.Names); err != nil {
		return rep, fmt.Errorf("profile names: %w", err)
	}
	for p := range standard.Profiles {
		if err := stopped(ctx); err != nil {
			return rep, err
		}
		if err := sess.switchTo(byte(p)); err != nil {
			return rep, err
		}
		if err := kb.WriteButtons(s.Buttons[p]); err != nil {
			return rep, fmt.Errorf("profile %d: %w", p, err)
		}
		if err := writeTypes(kb, s.Types[p]); err != nil {
			return rep, fmt.Errorf("profile %d: %w", p, err)
		}
		if err := kb.WriteLightsTable(s.Lights[p]); err != nil {
			return rep, fmt.Errorf("profile %d: stored lighting: %w", p, err)
		}
		rep.Restored = append(rep.Restored, l.Owners(p)...)
		l.ReleaseProfile(p)
		rep.Written = append(rep.Written, byte(p))
		if err := saveLedger(save); err != nil {
			return rep, err
		}
	}
	return rep, sess.switchTo(0)
}

// BackToStandard resolves the standard of dir and writes it with
// WriteStandard. The standard is the snapshot in dir. A folder without one
// whose ledger is not untouched manages a keyboard that was changed before a
// snapshot could be taken: its standard is the built-in factory layout, which
// is saved to dir first, with info and kind builtin, so that it stays the
// standard once the ledger is empty; the report says so in a note. With doubt
// set, every slot's content is forgotten before the write, for a keyboard
// whose pictures may have been changed by other software.
//
// With no snapshot and an untouched ledger kb7screen never wrote to this
// keyboard: the standard is taken instead and nothing is written, with a
// note.
//
// A snapshot that does not load is an error, and nothing is written or
// forgotten then. Going to rest afterwards is the caller's.
func BackToStandard(ctx context.Context, kb Keyboard, l *ledger.Ledger, save func() error, dir string, info standard.Info, doubt bool, active int) (Report, error) {
	rep := Report{On: NoProfile}
	s, have, err := standard.Resolve(dir, !l.Untouched())
	if errors.Is(err, standard.ErrNone) {
		if _, err := EnsureStandard(kb, l, dir, info); err != nil {
			return rep, err
		}
		rep.Notes = append(rep.Notes, "Commander never wrote to this keyboard; the keyboard as it is was taken as the standard and nothing was written")
		return rep, nil
	}
	if err != nil {
		return rep, err
	}
	var notes []string
	if have.Kind == standard.KindBuiltin {
		if !hasSnapshot(dir) {
			info.Kind = standard.KindBuiltin
			if err := standard.Save(dir, s, info); err != nil {
				return rep, err
			}
		}
		notes = append(notes, "Commander did not see this keyboard before it changed it; the standard is the factory layout")
	}
	if doubt {
		l.Forget()
	}
	rep, err = WriteStandard(ctx, kb, s, l, save, active)
	rep.Notes = append(notes, rep.Notes...)
	return rep, err
}

// KeepAsIs makes the keyboard as it is the state Commander rests on. When
// dir has no snapshot, what read returns becomes the standard; read is not
// called otherwise, as a standard is never replaced here. Then every position
// is released and every slot's content forgotten: the keyboard was changed by
// something else, so neither the positions nor the pictures are known to be
// kb7screen's any more. The ledger is emptied whole on purpose: it is
// untouched again, and the folder has a snapshot by then. It reports whether a standard was taken. When read
// fails there is no snapshot and the ledger is unchanged. The caller saves
// the ledger.
func KeepAsIs(l *ledger.Ledger, dir string, info standard.Info, read func() (*standard.Snapshot, error)) (taken bool, err error) {
	if !hasSnapshot(dir) {
		s, err := read()
		if err != nil {
			return false, err
		}
		info.Kind = standard.Kind(s)
		if err := standard.Save(dir, s, info); err != nil {
			return false, err
		}
		taken = true
	}
	l.ReleaseAll()
	l.Forget()
	return taken, nil
}

// RetakeStandard replaces the standard of dir with the keyboard as it is
// now. The keyboard is read in full first; the old snapshot is then moved to
// a folder of its own under standard/, which kept names (empty when there
// was none). A read that fails leaves the old standard in place.
func RetakeStandard(kb Keyboard, dir string, info standard.Info) (kept string, err error) {
	s, err := ReadStandard(kb)
	if err != nil {
		return "", err
	}
	info.Kind = standard.Kind(s)
	return standard.Replace(dir, s, info)
}
