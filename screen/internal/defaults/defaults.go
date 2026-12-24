// SPDX-License-Identifier: GPL-2.0-or-later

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

const Profiles = 5

const (
	KindFactory = "factory"
	KindFound   = "found"
	KindBuiltin = "builtin"
)

type Snapshot struct {
	Names   *proto.Table16
	Buttons [Profiles]*proto.Table29
	Types   [Profiles]*proto.Table25
	Lights  [Profiles]*proto.Table11
	Screen  *proto.Table0d
}

type Info struct {
	Taken   time.Time
	Version string
	Kind    string
}

var ErrNone = errors.New("defaults: no snapshot")

//go:embed factory
var factoryFS embed.FS

const namesFile = "names.bin"

const screenFile = "screen.bin"

func buttonsFile(p int) string { return fmt.Sprintf("p%d-buttons.bin", p) }
func typesFile(p int) string   { return fmt.Sprintf("p%d-types.bin", p) }
func lightsFile(p int) string  { return fmt.Sprintf("p%d-lights.bin", p) }

func fileNames() []string {
	out := []string{namesFile}
	for p := range Profiles {
		out = append(out, buttonsFile(p), typesFile(p), lightsFile(p))
	}
	return out
}

func allFiles() []string { return append(fileNames(), screenFile) }

func Complete(has func(name string) bool) bool {
	return !slices.ContainsFunc(append(fileNames(), infoFile), func(name string) bool { return !has(name) })
}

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
	case err != nil:
		return nil, bad(screenFile, err)
	default:
		if s.Screen, err = proto.ParseTable0d(data); err != nil {
			return nil, bad(screenFile, err)
		}
	}
	return s, nil
}

func factoryFiles() fs.FS {
	sub, err := fs.Sub(factoryFS, "factory")
	if err != nil {
		panic(err)
	}
	return sub
}

func Factory() *Snapshot {
	s, err := load(factoryFiles())
	if err != nil {
		panic(err)
	}
	return s
}

func Builtin() *Snapshot {
	s := Factory()
	for i := range Profiles {
		if err := s.Names.SetName(i, s.Names.Name(i)); err != nil {
			panic(err)
		}
	}
	return s
}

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
