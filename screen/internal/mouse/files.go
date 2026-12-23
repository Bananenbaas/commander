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

// Where the mouse defaults came from.
const (
	SourceMouse = "mouse" // read from the mouse before Commander's first write
	SourceFile  = "file"  // a sector file kept from before a write
)

const (
	infoFile      = "defaults.toml"
	directoryFile = "directory.bin"
)

// Snapshot is the mouse defaults: the directory and the enabled profile
// sectors, each as read.
type Snapshot struct {
	Directory []byte            // sector 0000 as read
	Sectors   map[uint16][]byte // every enabled profile sector as read
}

// Info says when and how the mouse defaults were taken.
type Info struct {
	Taken   time.Time
	Version string // Commander's version
	Source  string // SourceMouse or SourceFile
}

// DefaultsDir is the folder of the mouse defaults in the configuration
// folder config.
func DefaultsDir(config string) string {
	return paths.Path(config, paths.G703.Defaults())
}

// sectorFile is the name of the file of a profile sector.
func sectorFile(sector uint16) string {
	return fmt.Sprintf("sector-%04x.bin", sector)
}

// fileInfo is defaults.toml. The time is kept as text.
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

// put writes data to name in dir atomically: a temporary file
// ".<name>.tmp-*" in the same folder, flushed to disk, then renamed.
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
	// CreateTemp makes the file 0600; saved files are 0644 like the others.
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

// create writes a new file at path, which must not exist: of two writers
// the second loses. What was written is removed when anything fails.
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

// putFile writes a sector file and putInfo defaults.toml; the tests
// replace them to let a save fail part-way.
var (
	putFile = put
	putInfo = create
)

// haveDefaults reports whether config holds defaults.toml, which is what
// makes the mouse defaults: it is written last.
func haveDefaults(config string) (bool, error) {
	_, err := os.Stat(filepath.Join(DefaultsDir(config), infoFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// checkSnapshot refuses a snapshot that LoadDefaults would not give back.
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

// SaveDefaults stores s as the mouse defaults of config: the directory and
// one file per sector, each written to a temporary file and renamed, then
// defaults.toml, created exclusively, so that its presence means the
// defaults are complete and a second writer loses. It refuses when the
// folder holds mouse defaults already: they are never replaced.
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
	// A file that cannot be written is ErrDefaultsNotSaved.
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
		// Another writer was first: its defaults are kept.
		return fmt.Errorf("mouse: %s: %w", infoFile, err)
	} else if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrDefaultsNotSaved, infoFile, err)
	}
	return nil
}

// readInfo reads defaults.toml of config; ErrNoDefaults without it, and
// ErrDefaultsUnreadable (wrapped) when it cannot be read or is not valid.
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

// ReadDefaultsInfo reads defaults.toml of config. Without that file there
// are no mouse defaults: ErrNoDefaults.
func ReadDefaultsInfo(config string) (Info, error) {
	_, info, err := readInfo(config)
	return info, err
}

// LoadDefaults reads the mouse defaults of config: ErrNoDefaults without
// defaults.toml. A file that is missing or has another length is an error
// that names it; that and any other file that cannot be read is
// ErrDefaultsUnreadable (wrapped).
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
