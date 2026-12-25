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

type screenKeyboard interface {
	ReadScreen() (*proto.Table0d, error)
	WriteScreen(t *proto.Table0d) error
}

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

func hasSnapshot(dir string) bool {
	_, err := defaults.ReadInfo(dir)
	return !errors.Is(err, defaults.ErrNone)
}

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
		if sess.active != noProfile {
			sess.follow()
		}
		return rep, nil
	}
	return rep, sess.switchTo(0)
}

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

func RestoreDefaults(ctx context.Context, kb Keyboard, l *ledger.Ledger, save func() error, dir string, info defaults.Info, doubt bool, active int) (Report, error) {
	rep := Report{On: NoProfile}
	s, have, err := defaults.Resolve(dir, !l.Untouched())
	if errors.Is(err, defaults.ErrNone) {
		if _, err := EnsureDefaults(kb, l, dir, info); err != nil {
			return rep, err
		}
		rep.Notes = append(rep.Notes, "Commander hasn't changed the KB7 yet, so it saved the current settings as the default settings.")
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
		notes = append(notes, "Commander has no copy of the KB7's settings from before its first change, so the factory settings are the default settings.")
	}
	if doubt {
		l.Forget()
	}
	rep, err = WriteDefaults(ctx, kb, s, l, save, active)
	rep.Notes = append(notes, rep.Notes...)
	return rep, err
}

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

func SaveDefaultsAgain(kb Keyboard, dir string, info defaults.Info) (kept string, err error) {
	s, err := ReadDefaults(kb)
	if err != nil {
		return "", err
	}
	info.Kind = defaults.Kind(s)
	return defaults.Replace(dir, s, info)
}
