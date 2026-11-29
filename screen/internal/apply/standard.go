// SPDX-License-Identifier: GPL-2.0-or-later

package apply

import (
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
// holds no position, which is a keyboard kb7screen never wrote to from this
// folder: it reads the keyboard in full and only then saves, with info.Kind
// set from standard.Kind. It reports whether it took one. A read that fails
// leaves no snapshot behind, and the caller must then write nothing.
//
// A ledger with positions and no snapshot is a keyboard that was changed
// before a snapshot could be taken; nothing is read from it, and its standard
// is the built-in one (standard.Resolve). A standard.toml that cannot be read
// counts as a snapshot: it is never replaced here.
func EnsureStandard(kb Keyboard, l *ledger.Ledger, dir string, info standard.Info) (taken bool, err error) {
	if l.Positions() > 0 {
		return false, nil
	}
	if _, err := standard.ReadInfo(dir); !errors.Is(err, standard.ErrNone) {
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
