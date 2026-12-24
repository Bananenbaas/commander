// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/BurntSushi/toml"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/g703"
)

const (
	SourceMouse = "mouse"
	SourceFile  = "file"
)

const (
	infoFile      = "defaults.toml"
	directoryFile = "directory.bin"
)

type Snapshot struct {
	Directory []byte
	Sectors   map[uint16][]byte
}

type Info struct {
	Taken   time.Time
	Version string
	Source  string
}

func DefaultsDir(config string) string {
	return paths.Path(config, paths.G703.Defaults())
}

func sectorFile(sector uint16) string {
	return fmt.Sprintf("sector-%04x.bin", sector)
}

type fileInfo struct {
	Taken   string `toml:"taken"`
	Version string `toml:"version"`
	Source  string `toml:"source"`
	Sectors []int  `toml:"sectors"`
}

func Complete(info []byte, has func(name string) bool) bool {
	var fi fileInfo
	if toml.Unmarshal(info, &fi) != nil || len(fi.Sectors) == 0 || !has(infoFile) || !has(directoryFile) {
		return false
	}
	return !slices.ContainsFunc(fi.Sectors, func(n int) bool { return n <= 0 || n > 0xffff || !has(sectorFile(uint16(n))) })
}

func put(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, filepath.Join(dir, name)); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func create(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

var (
	putFile = put
	putInfo = create
)

func haveDefaults(config string) (bool, error) {
	_, err := os.Stat(filepath.Join(DefaultsDir(config), infoFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func checkSnapshot(s Snapshot, info Info) error {
	if len(s.Directory) != g703.SectorSize {
		return fmt.Errorf("mouse: the directory has %d bytes, not %d", len(s.Directory), g703.SectorSize)
	}
	if len(s.Sectors) == 0 {
		return errors.New("mouse: the mouse defaults hold no profile sector")
	}
	for n, b := range s.Sectors {
		if n == 0 {
			return errors.New("mouse: sector 0000 is the directory, not a profile")
		}
		if len(b) != g703.SectorSize {
			return fmt.Errorf("mouse: sector %04x has %d bytes, not %d", n, len(b), g703.SectorSize)
		}
	}
	switch info.Source {
	case SourceMouse, SourceFile:
	default:
		return fmt.Errorf("mouse: unknown source %q", info.Source)
	}
	return nil
}

func SaveDefaults(config string, s Snapshot, info Info) error {
	if config == "" {
		return errors.New("mouse: no configuration folder for the mouse defaults")
	}
	if err := checkSnapshot(s, info); err != nil {
		return err
	}
	have, err := haveDefaults(config)
	if err != nil {
		return fmt.Errorf("mouse: %s: %w", infoFile, err)
	}
	if have {
		return fmt.Errorf("mouse: %s holds mouse defaults already; they are not replaced", DefaultsDir(config))
	}
	dir := DefaultsDir(config)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("%w: %w", ErrDefaultsNotSaved, err)
	}
	if err := putFile(dir, directoryFile, s.Directory); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrDefaultsNotSaved, directoryFile, err)
	}
	sectors := make([]int, 0, len(s.Sectors))
	for n := range s.Sectors {
		sectors = append(sectors, int(n))
	}
	slices.Sort(sectors)
	for _, n := range sectors {
		name := sectorFile(uint16(n))
		if err := putFile(dir, name, s.Sectors[uint16(n)]); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrDefaultsNotSaved, name, err)
		}
	}
	var buf bytes.Buffer
	fi := fileInfo{Taken: info.Taken.Format(time.RFC3339Nano), Version: info.Version, Source: info.Source, Sectors: sectors}
	if err := toml.NewEncoder(&buf).Encode(fi); err != nil {
		return fmt.Errorf("mouse: %s: %w", infoFile, err)
	}
	if err := putInfo(filepath.Join(dir, infoFile), buf.Bytes()); errors.Is(err, os.ErrExist) {
		return fmt.Errorf("mouse: %s: %w", infoFile, err)
	} else if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrDefaultsNotSaved, infoFile, err)
	}
	return nil
}

func readInfo(config string) (fileInfo, Info, error) {
	data, err := os.ReadFile(filepath.Join(DefaultsDir(config), infoFile))
	if errors.Is(err, os.ErrNotExist) {
		return fileInfo{}, Info{}, ErrNoDefaults
	}
	if err != nil {
		return fileInfo{}, Info{}, fmt.Errorf("%w: %s: %w", ErrDefaultsUnreadable, infoFile, err)
	}
	var fi fileInfo
	if err := toml.Unmarshal(data, &fi); err != nil {
		return fileInfo{}, Info{}, fmt.Errorf("%w: %s: %w", ErrDefaultsUnreadable, infoFile, err)
	}
	taken, err := time.Parse(time.RFC3339Nano, fi.Taken)
	if err != nil {
		return fileInfo{}, Info{}, fmt.Errorf("%w: %s: taken: %w", ErrDefaultsUnreadable, infoFile, err)
	}
	switch fi.Source {
	case SourceMouse, SourceFile:
	default:
		return fileInfo{}, Info{}, fmt.Errorf("%w: %s: unknown source %q", ErrDefaultsUnreadable, infoFile, fi.Source)
	}
	return fi, Info{Taken: taken, Version: fi.Version, Source: fi.Source}, nil
}

func ReadDefaultsInfo(config string) (Info, error) {
	_, info, err := readInfo(config)
	return info, err
}

func LoadDefaults(config string) (Snapshot, Info, error) {
	fi, info, err := readInfo(config)
	if err != nil {
		return Snapshot{}, Info{}, err
	}
	if len(fi.Sectors) == 0 {
		return Snapshot{}, Info{}, fmt.Errorf("%w: %s lists no sector", ErrDefaultsUnreadable, infoFile)
	}
	dir := DefaultsDir(config)
	load := func(name string) ([]byte, error) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrDefaultsUnreadable, name, err)
		}
		if len(b) != g703.SectorSize {
			return nil, fmt.Errorf("%w: %s has %d bytes, not %d", ErrDefaultsUnreadable, name, len(b), g703.SectorSize)
		}
		return b, nil
	}
	s := Snapshot{Sectors: map[uint16][]byte{}}
	if s.Directory, err = load(directoryFile); err != nil {
		return Snapshot{}, Info{}, err
	}
	for _, n := range fi.Sectors {
		if n <= 0 || n > 0xffff {
			return Snapshot{}, Info{}, fmt.Errorf("%w: %s lists sector %d", ErrDefaultsUnreadable, infoFile, n)
		}
		b, err := load(sectorFile(uint16(n)))
		if err != nil {
			return Snapshot{}, Info{}, err
		}
		s.Sectors[uint16(n)] = b
	}
	return s, info, nil
}
