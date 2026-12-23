// SPDX-License-Identifier: GPL-2.0-or-later

// Package defaults holds the defaults of a keyboard: the names table, every
// profile's button, type and lighting tables and the screen settings as the
// keyboard held them before Commander first wrote to it. It knows the factory tables, tells
// factory defaults from ones that were found, keeps the snapshot in
// devices/kb7/defaults/ in the configuration folder and keeps the three
// markers there:
//
//   - rest says that Commander leaves the keyboard alone. "Rest" is the
//     code's name for that state and is never shown: the words a user
//     reads for it are "Commander is not using the KB7", "KB7 on keyboard
//     defaults" when it began with the defaults restored, or "KB7 on factory
//     settings" when it began with a factory reset.
//   - changed says that the keyboard no longer holds what Commander wrote.
//     The words a user reads are "The KB7 no longer has your Commander
//     profiles."
//   - owed says that a save to the keyboard did not reach it, so Commander
//     writes it again once the keyboard answers. The words a user reads are
//     "Not on the KB7 yet."
//
// The package has no keyboard code: reading a snapshot from the keyboard and
// writing it back are the apply package's.
package defaults

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/proto"
)

// Profiles is the number of profiles the keyboard holds.
const Profiles = 5

// The kinds of defaults.
const (
	KindFactory = "factory" // every table equals the factory tables built in
	KindFound   = "found"   // read from the keyboard, not the factory layout
	KindBuiltin = "builtin" // Commander did not see the keyboard before it changed it
)

// Snapshot is the names table and every profile's tables, and the screen
// settings when they were read.
type Snapshot struct {
	Names   *proto.Table16
	Buttons [Profiles]*proto.Table29
	Types   [Profiles]*proto.Table25
	Lights  [Profiles]*proto.Table11
	// Screen is report 0x0d, the KB7's screen settings (its screen
	// timeout), as read; nil in a snapshot taken before Commander read it,
	// and in the factory and builtin defaults, whose value was not read.
	// It does not count for Kind.
	Screen *proto.Table0d
}

// Info is what defaults.toml holds.
type Info struct {
	Taken   time.Time // when they were saved; zero for builtin defaults never written to disk
	Version string    // the Commander version that took it
	Kind    string
}

// ErrNone says the folder holds no snapshot.
var ErrNone = errors.New("defaults: no snapshot")

// factoryFS holds the tables read from a keyboard after a full reset in
// Swarm II (2026-11-29), each file exactly as read. All five profiles are
// kept, because their tables differ in more than the profile number.
//
//go:embed factory
var factoryFS embed.FS

// The files of a snapshot, in the factory folder and in devices/kb7/defaults/
// alike.
const namesFile = "names.bin"

// screenFile holds Snapshot.Screen. It is in devices/kb7/defaults/ only, and
// only in a snapshot taken since Commander reads the screen settings.
const screenFile = "screen.bin"

func buttonsFile(p int) string { return fmt.Sprintf("p%d-buttons.bin", p) }
func typesFile(p int) string   { return fmt.Sprintf("p%d-types.bin", p) }
func lightsFile(p int) string  { return fmt.Sprintf("p%d-lights.bin", p) }

// fileNames lists the sixteen table files of a snapshot.
func fileNames() []string {
	out := []string{namesFile}
	for p := range Profiles {
		out = append(out, buttonsFile(p), typesFile(p), lightsFile(p))
	}
	return out
}

// allFiles lists every file a snapshot can have: the sixteen table files
// and screen.bin.
func allFiles() []string { return append(fileNames(), screenFile) }

func Complete(has func(name string) bool) bool {
	return !slices.ContainsFunc(append(fileNames(), infoFile), func(name string) bool { return !has(name) })
}

// load reads a snapshot from the sixteen files of fsys, and screen.bin when
// it is there. Every file must parse, which checks its length and sum, and
// every profile's tables must name that profile; the error names the file.
func load(fsys fs.FS) (*Snapshot, error) {
	read := func(name string) ([]byte, error) {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("defaults: %s: %w", name, err)
		}
		return data, nil
	}
	bad := func(name string, err error) error { return fmt.Errorf("defaults: %s: %w", name, err) }
	wrong := func(name string, got byte, p int) error {
		return fmt.Errorf("defaults: %s: the table is for profile %d, want %d", name, got, p)
	}

	s := new(Snapshot)
	data, err := read(namesFile)
	if err != nil {
		return nil, err
	}
	if s.Names, err = proto.ParseTable16(data); err != nil {
		return nil, bad(namesFile, err)
	}
	for p := range Profiles {
		name := buttonsFile(p)
		if data, err = read(name); err != nil {
			return nil, err
		}
		if s.Buttons[p], err = proto.ParseTable29(data); err != nil {
			return nil, bad(name, err)
		}
		if got := s.Buttons[p].Profile(); int(got) != p {
			return nil, wrong(name, got, p)
		}

		name = typesFile(p)
		if data, err = read(name); err != nil {
			return nil, err
		}
		if s.Types[p], err = proto.ParseTable25(data); err != nil {
			return nil, bad(name, err)
		}
		if got := s.Types[p].Profile(); int(got) != p {
			return nil, wrong(name, got, p)
		}

		name = lightsFile(p)
		if data, err = read(name); err != nil {
			return nil, err
		}
		if s.Lights[p], err = proto.ParseTable11(data); err != nil {
			return nil, bad(name, err)
		}
		if got := s.Lights[p].Profile(); int(got) != p {
			return nil, wrong(name, got, p)
		}
	}
	data, err = fs.ReadFile(fsys, screenFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Taken before Commander read the screen settings.
	case err != nil:
		return nil, bad(screenFile, err)
	default:
		if s.Screen, err = proto.ParseTable0d(data); err != nil {
			return nil, bad(screenFile, err)
		}
	}
	return s, nil
}

// factoryFiles is the embedded factory folder.
func factoryFiles() fs.FS {
	sub, err := fs.Sub(factoryFS, "factory")
	if err != nil {
		// The folder is part of the program; a test parses every file of it.
		panic(err)
	}
	return sub
}

// Factory returns fresh copies of the factory tables built in.
func Factory() *Snapshot {
	s, err := load(factoryFiles())
	if err != nil {
		// The files are part of the program; a test parses every one.
		panic(err)
	}
	return s
}

// Builtin are the defaults of a keyboard Commander did not see before it
// changed it: the factory tables, with each name field zero-filled after its
// name. The measured names table holds leftover bytes after each name, which
// mean nothing on another keyboard.
func Builtin() *Snapshot {
	s := Factory()
	for i := range Profiles {
		if err := s.Names.SetName(i, s.Names.Name(i)); err != nil {
			// The factory names are valid profile names.
			panic(err)
		}
	}
	return s
}

// Kind tells whether s is the factory layout: KindFactory when every
// profile's button, type and lighting table equals the factory table of that
// profile byte for byte and the five names are the factory names, else
// KindFound. The names table is compared by its names, not by its bytes: the
// bytes after a name's NUL are leftovers that differ from keyboard to
// keyboard. A snapshot that is not complete is KindFound.
func Kind(s *Snapshot) string {
	if s.Check() != nil {
		return KindFound
	}
	f := Factory()
	for i := range Profiles {
		if s.Names.Name(i) != f.Names.Name(i) {
			return KindFound
		}
	}
	for p := range Profiles {
		if !bytes.Equal(s.Buttons[p].Bytes(), f.Buttons[p].Bytes()) ||
			!bytes.Equal(s.Types[p].Bytes(), f.Types[p].Bytes()) ||
			!bytes.Equal(s.Lights[p].Bytes(), f.Lights[p].Bytes()) {
			return KindFound
		}
	}
	return KindFactory
}

// Check reports what makes s unfit to save or to write to a keyboard: a
// table that is missing, or one that belongs to another profile than the
// place it is in.
func (s *Snapshot) Check() error {
	if s == nil {
		return errors.New("defaults: the snapshot is missing")
	}
	if s.Names == nil {
		return errors.New("defaults: the names table is missing")
	}
	for p := range Profiles {
		switch {
		case s.Buttons[p] == nil:
			return fmt.Errorf("defaults: profile %d: the button table is missing", p)
		case s.Types[p] == nil:
			return fmt.Errorf("defaults: profile %d: the type table is missing", p)
		case s.Lights[p] == nil:
			return fmt.Errorf("defaults: profile %d: the lighting table is missing", p)
		case int(s.Buttons[p].Profile()) != p:
			return fmt.Errorf("defaults: profile %d: its button table is for profile %d", p, s.Buttons[p].Profile())
		case int(s.Types[p].Profile()) != p:
			return fmt.Errorf("defaults: profile %d: its type table is for profile %d", p, s.Types[p].Profile())
		case int(s.Lights[p].Profile()) != p:
			return fmt.Errorf("defaults: profile %d: its lighting table is for profile %d", p, s.Lights[p].Profile())
		}
	}
	return nil
}
