// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/Bananenbaas/commander/screen/internal/defaults"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// screenKeyboard is what a keyboard needs for the screen settings, report
// 0x0d; the keyboard package's *KB provides it. A Keyboard without it
// leaves them out of the defaults.
type screenKeyboard interface {
	ReadScreen() (*proto.Table0d, error)
	WriteScreen(t *proto.Table0d) error
}

// ReadDefaults reads the names table, the screen settings (when kb can read
// them) and every profile's 0x29, 0x25 and 0x11, in that order, profile 0 to
// 4. It switches nothing and writes nothing: the tables of a profile that is
// not active read the same. The first read that fails ends it with the table
// and profile named, and there is no snapshot then.
func ReadDefaults(kb Keyboard) (*defaults.Snapshot, error) {
	s := new(defaults.Snapshot)
	var err error
	if s.Names, err = kb.ReadNamesTable(); err != nil {
		return nil, fmt.Errorf("profile names: %w", err)
	}
	if sk, ok := kb.(screenKeyboard); ok {
		if s.Screen, err = sk.ReadScreen(); err != nil {
			return nil, fmt.Errorf("screen settings: %w", err)
		}
	}
	for p := range defaults.Profiles {
		if s.Buttons[p], err = kb.ReadButtons(byte(p)); err != nil {
			return nil, profileErr(p, fmt.Errorf("button table: %w", err))
		}
		if s.Types[p], err = kb.ReadTypes(byte(p)); err != nil {
			return nil, profileErr(p, fmt.Errorf("type table: %w", err))
		}
		if s.Lights[p], err = kb.ReadLightsTable(byte(p)); err != nil {
			return nil, profileErr(p, fmt.Errorf("lighting table: %w", err))
		}
	}
	if err := s.Check(); err != nil {
		return nil, err
	}
	return s, nil
}

// EnsureDefaults saves the defaults when dir has no snapshot and the ledger
// is untouched, which is a keyboard kb7screen never wrote to from this
// folder: it reads the keyboard in full and only then saves, with info.Kind
// set from defaults.Kind. It reports whether it saved them. A read that
// fails leaves no snapshot behind, and the caller must then write nothing.
//
// A ledger that records anything (a position, a picture it uploaded, an
// original) and no snapshot is a keyboard that was changed before a snapshot
// could be taken, also when every position was given back since: the names
// and stored lighting kb7screen wrote are still on it. Nothing is read from
// it, and its defaults are the built-in ones (defaults.Resolve). A
// defaults.toml that cannot be read counts as a snapshot: it is never
// replaced here.
func EnsureDefaults(kb Keyboard, l *ledger.Ledger, dir string, info defaults.Info) (taken bool, err error) {
	if !l.Untouched() || hasSnapshot(dir) {
		return false, nil
	}
	s, err := ReadDefaults(kb)
	if err != nil {
		return false, err
	}
	info.Kind = defaults.Kind(s)
	if err := defaults.Save(dir, s, info); err != nil {
		return false, err
	}
	return true, nil
}

// hasSnapshot reports whether dir holds a defaults.toml, readable or not.
func hasSnapshot(dir string) bool {
	_, err := defaults.ReadInfo(dir)
	return !errors.Is(err, defaults.ErrNone)
}

// WriteDefaults makes the keyboard hold s, in the order ApplyOn writes a
// layout and with ApplyOn's own steps, and writes only what the keyboard
// does not hold already. First, for every profile, 0 to 4: it reads the
// profile's 0x29 and 0x25 tables, and where one differs from the snapshot's
// in any byte it switches to the profile, as a table goes to the profile
// that is active, writes the snapshot's 0x29 and 0x25 and waits for the
// keyboard's redraw. Then, for every profile, 0 to 4: it reads the profile's
// 0x11 table, and where that differs from the snapshot's in any byte it
// switches to the profile and writes the snapshot's. Then it reads the names
// table and, when one of its five names differs from the snapshot's, writes
// the snapshot's. Last, when the snapshot has the screen settings (one taken
// before Commander read them has none, and the screen is then left as it
// is) and kb can read them, it reads them and, when they differ in any byte,
// writes the snapshot's right after that read. When it switched, it ends on
// profile 0; a keyboard that
// held everything is not switched at all. active is the profile the caller
// saw the keyboard on (NoProfile: not known), as for ApplyOn. Only reports
// that Apply sends are sent; the keyboard's own reset command is not among
// them.
//
// No table is written directly after an event of the keyboard (the redraw
// request that follows the notifications report or a 0x25 table, the
// confirmation of a switch): a table read always comes between them, here
// the read of the table itself or the one that follows every switch. See
// readAfterEvent for what was measured. Two orders of this function failed
// on the keyboard on 2026-11-29 for writing right after a redraw request:
// the names and the stored lighting (capture 54-commander-restore-defaults-1)
// and, with those moved, the 0x29 table of the active profile.
//
// Once a profile's 0x29 and 0x25 tables are on the keyboard, written or
// found there, the ledger releases its positions and drops their originals:
// they are no longer kb7screen's. The released positions are reported as
// Restored, and the profile as Written or, when nothing was written to it,
// as Kept; Began says that a table was to be sent at all. The slots keep
// their known content, so a later Apply need not send pictures the keyboard
// still holds. save, which may be nil, is called after every profile of the
// first pass; the caller must also save after WriteDefaults returns, whether
// or not it failed.
//
// Nothing is retried. An error names the profile it stopped at, or the
// profile names, and after a type table the keyboard did not redraw for, no
// switch follows. The profiles done before it stay released, so the ledger
// is true after a failure, and WriteDefaults can be run again: it writes
// what the keyboard does not hold yet. A canceled ctx stops it only before
// a profile of either pass or before the names, never within a profile; it
// then returns ErrStopped.
//
// A reporter in ctx (WithProgress) is told how far it is: StageDefaults
// before each profile of the first pass, also one that holds its defaults,
// StageStored before the second pass and the names, and StageFinishing
// before the last switch.
func WriteDefaults(ctx context.Context, kb Keyboard, s *defaults.Snapshot, l *ledger.Ledger, save func() error, active int) (rep Report, err error) {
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
	for p := range defaults.Profiles {
		if err := stopped(ctx); err != nil {
			return rep, err
		}
		ReportProgress(ctx, Progress{Stage: StageDefaults, Done: p, Total: defaults.Profiles})
		t29, err := kb.ReadButtons(byte(p))
		if err != nil {
			return rep, profileErr(p, err)
		}
		t25, err := kb.ReadTypes(byte(p))
		if err != nil {
			return rep, profileErr(p, err)
		}
		if bytes.Equal(t29.Bytes(), s.Buttons[p].Bytes()) && bytes.Equal(t25.Bytes(), s.Types[p].Bytes()) {
			rep.Kept = append(rep.Kept, byte(p))
		} else {
			if err := sess.switchTo(byte(p)); err != nil {
				return rep, err
			}
			rep.Began = true
			if err := kb.WriteButtons(s.Buttons[p]); err != nil {
				return rep, profileErr(p, err)
			}
			if err := writeTypes(kb, s.Types[p]); err != nil {
				return rep, profileErr(p, err)
			}
			rep.Written = append(rep.Written, byte(p))
		}
		rep.Restored = append(rep.Restored, l.Owners(p)...)
		l.ReleaseProfile(p)
		if err := saveLedger(save); err != nil {
			return rep, err
		}
	}
	ReportProgress(ctx, Progress{Stage: StageStored})
	for p := range defaults.Profiles {
		if err := stopped(ctx); err != nil {
			return rep, err
		}
		have, err := readStored(sess, byte(p))
		if err != nil {
			return rep, err
		}
		if bytes.Equal(have.Bytes(), s.Lights[p].Bytes()) {
			continue
		}
		rep.Began = true
		if err := writeStored(sess, s.Lights[p]); err != nil {
			return rep, err
		}
	}
	if err := stopped(ctx); err != nil {
		return rep, err
	}
	wrote, err := writeNames(kb, s.Names)
	rep.Began = rep.Began || wrote
	if err != nil {
		return rep, err
	}
	// The names are the defaults' now, so no profile's name is kb7screen's.
	for _, p := range l.Named() {
		l.Unname(p)
	}
	if sk, ok := kb.(screenKeyboard); ok && s.Screen != nil {
		wrote, err := writeScreen(sk, s.Screen)
		rep.Began = rep.Began || wrote
		if err != nil {
			return rep, err
		}
	}
	ReportProgress(ctx, Progress{Stage: StageFinishing})
	if !sess.switched {
		// Nothing made it leave the profile the keyboard is on. One last
		// look, so that On says where the keyboard is now.
		if sess.active != noProfile {
			sess.follow()
		}
		return rep, nil
	}
	return rep, sess.switchTo(0)
}

// writeNames reads the names table and writes want when one of the five
// names on the keyboard differs from the one in want. The bytes after a
// name's NUL are leftovers and do not count. It reports whether it sent the
// table, also when that write failed.
func writeNames(kb Keyboard, want *proto.Table16) (sent bool, err error) {
	have, err := kb.ReadNamesTable()
	if err != nil {
		return false, fmt.Errorf("profile names: %w", err)
	}
	same := true
	for p := range defaults.Profiles {
		same = same && have.Name(p) == want.Name(p)
	}
	if same {
		return false, nil
	}
	if err := kb.WriteNamesTable(want); err != nil {
		return true, fmt.Errorf("profile names: %w", err)
	}
	return true, nil
}

// writeScreen reads the screen settings and writes want, right after that
// read, when they differ from it in any byte. It reports whether it sent
// the report, also when that write failed.
func writeScreen(kb screenKeyboard, want *proto.Table0d) (sent bool, err error) {
	have, err := kb.ReadScreen()
	if err != nil {
		return false, fmt.Errorf("screen settings: %w", err)
	}
	if bytes.Equal(have.Bytes(), want.Bytes()) {
		return false, nil
	}
	if err := kb.WriteScreen(want); err != nil {
		return true, fmt.Errorf("screen settings: %w", err)
	}
	return true, nil
}

// RestoreDefaults resolves the defaults of dir and writes them with
// WriteDefaults. The defaults are the snapshot in dir. A folder without one
// whose ledger is not untouched manages a keyboard that was changed before a
// snapshot could be taken: its defaults are the built-in factory layout,
// which is saved to dir first, with info and kind builtin, so that it stays
// the defaults once the ledger is empty; the report says so in a note. With
// doubt set, every slot's content is forgotten before the write, for a
// keyboard whose pictures may have been changed by other software.
//
// With no snapshot and an untouched ledger kb7screen never wrote to this
// keyboard: the defaults are saved instead and nothing is written, with a
// note.
//
// A snapshot that does not load is an error, and nothing is written or
// forgotten then. Going to rest afterward is the caller's.
func RestoreDefaults(ctx context.Context, kb Keyboard, l *ledger.Ledger, save func() error, dir string, info defaults.Info, doubt bool, active int) (Report, error) {
	rep := Report{On: NoProfile}
	s, have, err := defaults.Resolve(dir, !l.Untouched())
	if errors.Is(err, defaults.ErrNone) {
		if _, err := EnsureDefaults(kb, l, dir, info); err != nil {
			return rep, err
		}
		rep.Notes = append(rep.Notes, "Commander never changed the KB7, so its current settings are saved as its default settings.")
		return rep, nil
	}
	if err != nil {
		return rep, err
	}
	var notes []string
	if have.Kind == defaults.KindBuiltin {
		if !hasSnapshot(dir) {
			info.Kind = defaults.KindBuiltin
			if err := defaults.Save(dir, s, info); err != nil {
				return rep, err
			}
		}
		notes = append(notes, "Commander did not see the KB7 before it changed it. The default settings are the factory settings.")
	}
	if doubt {
		l.Forget()
	}
	rep, err = WriteDefaults(ctx, kb, s, l, save, active)
	rep.Notes = append(notes, rep.Notes...)
	return rep, err
}

// KeepAsIs makes the keyboard as it is the state Commander rests on. When
// dir has no snapshot, what read returns becomes the defaults; read is not
// called otherwise, as the defaults are never replaced here. Then every
// position is released and every slot's content forgotten: the keyboard was
// changed by something else, so neither the positions nor the pictures are
// known to be kb7screen's any more. The ledger is emptied whole on purpose:
// it is untouched again, and the folder has a snapshot by then. It reports
// whether the defaults were saved. When read fails there is no snapshot and
// the ledger is unchanged. The caller saves the ledger.
func KeepAsIs(l *ledger.Ledger, dir string, info defaults.Info, read func() (*defaults.Snapshot, error)) (taken bool, err error) {
	if !hasSnapshot(dir) {
		s, err := read()
		if err != nil {
			return false, err
		}
		info.Kind = defaults.Kind(s)
		if err := defaults.Save(dir, s, info); err != nil {
			return false, err
		}
		taken = true
	}
	l.ReleaseAll()
	l.Forget()
	return taken, nil
}

// SaveDefaultsAgain replaces the defaults of dir with the keyboard as it is
// now. The keyboard is read in full first; the old snapshot is then moved to
// a folder of its own under devices/kb7/defaults/, which kept names (empty
// when there was none). A read that fails leaves the defaults saved before in
// place.
func SaveDefaultsAgain(kb Keyboard, dir string, info defaults.Info) (kept string, err error) {
	s, err := ReadDefaults(kb)
	if err != nil {
		return "", err
	}
	info.Kind = defaults.Kind(s)
	return defaults.Replace(dir, s, info)
}
