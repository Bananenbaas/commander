// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/ledger"
)

// Side is the buttons of one game profile of one device in a save of
// several: the layout of a KB7 profile, or a file of displaypad/.
type Side struct {
	Slot       byte                // the KB7 profile (0-4) when Pad is ""
	Pad        string              // the file of displaypad/, such as "desktop.toml"
	Base       string              // the version of the buttons the save started from
	Buttons    []layout.FileButton // the KB7's buttons
	PadButtons []layout.PadButton  // the DisplayPad's buttons
}

// SideError is a save of several sides refused because of one of them.
type SideError struct {
	Side int // the index of the side
	Err  error
}

func (e *SideError) Error() string { return e.Err.Error() }

func (e *SideError) Unwrap() error { return e.Err }

// SidesResult tells what SaveSides did. Change is what the KB7 needs; the
// DisplayPad's loop reloads when Pad is set.
type SidesResult struct {
	Result
	Versions []string // the new version of the buttons of each side, in order
	Pad      bool     // a file of displaypad/ was saved
}

// SaveSides saves the buttons of several game profiles, of one device or
// of both, as one: a button moved from one to another is never lost or
// doubled by a save that stops half way. Every side must still have its
// base version (ErrChanged otherwise), and nothing is written unless the
// folder loads with all of them. The files are then written in turn; when
// one cannot be written, the ones written before it get their old bytes
// back (a file that was not there is removed again) and the error is
// returned, with Written false once that worked.
func SaveSides(dir string, sides []Side) (SidesResult, error) {
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return SidesResult{}, err
	}
	layouts, err := readLayouts(abs)
	if err != nil {
		return SidesResult{}, err
	}
	type kb7Side struct {
		i    int
		rel  string
		slot byte
		file *layout.File
	}
	var kb7 []kb7Side
	var padWrites []Write
	res := SidesResult{Versions: make([]string, len(sides))}
	seen := map[string]bool{}
	for i, sd := range sides {
		if sd.Pad != "" {
			rel, err := padRel(sd.Pad)
			if err != nil {
				return SidesResult{}, err
			}
			if seen[rel] {
				return SidesResult{}, fmt.Errorf("%s is saved twice", rel)
			}
			seen[rel] = true
			f, err := PadFile(abs, sd.Pad)
			if err != nil {
				return SidesResult{}, otherFile(err)
			}
			if PadButtonsVersion(f) != sd.Base {
				return SidesResult{}, ErrChanged
			}
			f.Buttons = sd.PadButtons
			data, err := f.Encode()
			if err != nil {
				return SidesResult{}, err
			}
			padWrites = append(padWrites, Write{Rel: rel, Data: data})
			res.Versions[i] = PadButtonsVersion(f)
			continue
		}
		saved, err := pickLayout(abs, layouts, sd.Slot)
		if err != nil {
			return SidesResult{}, err
		}
		if seen[saved.rel] {
			return SidesResult{}, fmt.Errorf("%s is saved twice", saved.rel)
		}
		seen[saved.rel] = true
		if ButtonsVersion(saved.file) != sd.Base {
			return SidesResult{}, ErrChanged
		}
		if err := checkPlaces(sd.Buttons); err != nil {
			return SidesResult{}, &SideError{Side: i, Err: err}
		}
		edited := *saved.file
		edited.Buttons = append([]layout.FileButton(nil), sd.Buttons...)
		kb7 = append(kb7, kb7Side{i: i, rel: saved.rel, slot: sd.Slot, file: &edited})
	}

	var writes []Write
	if len(kb7) > 0 {
		// refuse names the side whose layout an error of loading is about.
		refuse := func(err error) error {
			for _, k := range kb7 {
				if strings.HasPrefix(err.Error(), k.rel+": ") {
					return &SideError{Side: k.i, Err: refusal(err, k.rel, k.file.Buttons)}
				}
			}
			return otherFile(err)
		}
		for _, k := range kb7 {
			data, err := k.file.Encode()
			if err != nil {
				return SidesResult{}, err
			}
			writes = append(writes, Write{Rel: k.rel, Data: data})
		}
		cfg, err := layout.LoadWith(abs, asFiles(writes))
		if err != nil {
			return SidesResult{}, refuse(err)
		}
		for _, p := range cfg.Profiles {
			res.Migrated = res.Migrated || p.SwitchWhenRunning != ""
		}
		if res.Migrated {
			files := map[string]*layout.File{}
			for _, l := range layouts {
				if l.file != nil {
					files[l.rel] = l.file
				}
			}
			for _, k := range kb7 {
				files[k.rel] = k.file
			}
			migration, err := Migration(cfg, files)
			if err != nil {
				return SidesResult{}, err
			}
			for _, w := range writes {
				if fileBytes(migration, w.Rel) == nil {
					migration = append(migration, w)
				}
			}
			writes = migration
			if cfg, err = layout.LoadWith(abs, asFiles(writes)); err != nil {
				return SidesResult{}, refuse(err)
			}
		}
		n, err := apply.CheckPictures(cfg)
		if err != nil {
			return SidesResult{}, refuse(err)
		}
		if n > ledger.MaxSlot {
			return SidesResult{}, fmt.Errorf("The KB7 holds %d different pictures; this would be %d.", ledger.MaxSlot, n)
		}
		old, oldErr := layout.Load(abs)
		for _, k := range kb7 {
			final, err := layout.DecodeFile(fileBytes(writes, k.rel))
			if err != nil {
				return SidesResult{}, err
			}
			res.Versions[k.i] = ButtonsVersion(final)
			var oldP *layout.Profile
			if oldErr == nil {
				oldP = profileOf(old, k.slot)
			}
			res.Change = max(res.Change, Decide(oldP, profileOf(cfg, k.slot)))
		}
		if res.Migrated && res.Change < Reload {
			res.Change = Reload
		}
	}
	if len(padWrites) > 0 {
		if _, err := layout.LoadPad(abs, asFiles(padWrites)); err != nil {
			return SidesResult{}, otherFile(err)
		}
		res.Pad = true
	}
	writes = append(writes, padWrites...)
	if err := commitAll(abs, writes, &res.Result); err != nil {
		return res, err
	}
	return res, nil
}

// commitAll is commit for writes that belong together: when one fails, the
// files written before it get their old bytes back, the last first, and a
// file that was not there is removed again. Written is false after that
// worked; when it did not, the error says so too.
func commitAll(abs string, writes []Write, res *Result) error {
	type before struct {
		data  []byte
		there bool
	}
	olds := make([]before, len(writes))
	for i, wr := range writes {
		data, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(wr.Rel)))
		switch {
		case err == nil:
			olds[i] = before{data: data, there: true}
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
	}
	w := newSaveWriter(abs)
	for i, wr := range writes {
		err := commitOne(w, wr, res)
		if err == nil {
			continue
		}
		var undo []error
		for j := i - 1; j >= 0; j-- {
			rel := writes[j].Rel
			if olds[j].there {
				if uerr := w.put(rel, olds[j].data); uerr != nil {
					undo = append(undo, fmt.Errorf("could not put %s back: %w", rel, uerr))
				}
			} else if uerr := os.Remove(w.abs(rel)); uerr != nil && !errors.Is(uerr, fs.ErrNotExist) {
				undo = append(undo, fmt.Errorf("could not remove %s again: %w", rel, uerr))
			}
		}
		if len(undo) > 0 {
			return errors.Join(append([]error{err}, undo...)...)
		}
		res.Written = false
		return err
	}
	return nil
}
