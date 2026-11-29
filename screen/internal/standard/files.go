// SPDX-License-Identifier: GPL-2.0-or-later

package standard

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

const (
	dirName  = "standard"
	infoFile = "standard.toml"
	restFile = "rest"
)

// Dir is the folder of the standard in the configuration folder config. It
// holds the snapshot, the snapshots that were replaced and the rest marker.
func Dir(config string) string { return filepath.Join(config, dirName) }

// fileInfo is standard.toml. The time is kept as text, so the file reads
// taken = "2026-11-29T17:11:05+01:00".
type fileInfo struct {
	Taken   string `toml:"taken"`
	Version string `toml:"version"`
	Kind    string `toml:"kind"`
}

// checkInfo refuses an Info that ReadInfo would not give back.
func checkInfo(info Info) error {
	switch info.Kind {
	case KindFactory, KindFound, KindBuiltin:
		return nil
	}
	return fmt.Errorf("standard: unknown kind %q", info.Kind)
}

// put writes data to name in dir atomically: a temporary file ".<name>.tmp-*"
// in the same folder, flushed to disk, then renamed. The temporary file is
// removed when anything fails.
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

// exists reports whether config holds a standard.toml, which is what makes a
// snapshot: it is written last and moved away first.
func exists(config string) (bool, error) {
	_, err := os.Stat(filepath.Join(Dir(config), infoFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// write puts the sixteen tables and then standard.toml in standard/.
func write(config string, s *Snapshot, info Info) error {
	dir := Dir(config)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tables := map[string][]byte{namesFile: s.Names.Bytes()}
	for p := range Profiles {
		tables[buttonsFile(p)] = s.Buttons[p].Bytes()
		tables[typesFile(p)] = s.Types[p].Bytes()
		tables[lightsFile(p)] = s.Lights[p].Bytes()
	}
	for _, name := range fileNames() {
		if err := put(dir, name, tables[name]); err != nil {
			return fmt.Errorf("standard: %s: %w", name, err)
		}
	}
	var buf bytes.Buffer
	fi := fileInfo{Taken: info.Taken.Format(time.RFC3339Nano), Version: info.Version, Kind: info.Kind}
	if err := toml.NewEncoder(&buf).Encode(fi); err != nil {
		return fmt.Errorf("standard: %s: %w", infoFile, err)
	}
	if err := put(dir, infoFile, buf.Bytes()); err != nil {
		return fmt.Errorf("standard: %s: %w", infoFile, err)
	}
	return nil
}

// Save stores s as the standard of config: every table as Bytes gives it,
// which for a table that was read is exactly what was read, and standard.toml
// last, so that its presence means the snapshot is complete. It refuses when
// the folder holds a snapshot already: a standard is never replaced without
// the player asking (see Replace).
func Save(config string, s *Snapshot, info Info) error {
	if err := s.Check(); err != nil {
		return err
	}
	if err := checkInfo(info); err != nil {
		return err
	}
	have, err := exists(config)
	if err != nil {
		return err
	}
	if have {
		return fmt.Errorf("standard: %s holds a snapshot already; it is not replaced", Dir(config))
	}
	return write(config, s, info)
}

// Replace stores s as the standard of config in place of the one it holds.
// The old files are moved to a folder standard/replaced-<date>, or
// replaced-<date>-2 and so on when that exists, before the new ones are
// written; kept is that folder. The date is the day s was taken. Without a
// snapshot to replace it saves like Save and kept is empty. The rest marker
// stays where it is.
func Replace(config string, s *Snapshot, info Info) (kept string, err error) {
	if err := s.Check(); err != nil {
		return "", err
	}
	if err := checkInfo(info); err != nil {
		return "", err
	}
	have, err := exists(config)
	if err != nil {
		return "", err
	}
	if !have {
		return "", write(config, s, info)
	}
	dir := Dir(config)
	stamp := info.Taken
	if stamp.IsZero() {
		stamp = time.Now()
	}
	base := filepath.Join(dir, "replaced-"+stamp.Format("2006-01-02"))
	for n := 1; ; n++ {
		kept = base
		if n > 1 {
			kept = fmt.Sprintf("%s-%d", base, n)
		}
		err := os.Mkdir(kept, 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	// standard.toml goes first: from here on the folder holds no snapshot
	// until the new one is complete. A table file that is missing made the
	// old snapshot unusable already; what is left of it is still kept.
	for _, name := range append([]string{infoFile}, fileNames()...) {
		err := os.Rename(filepath.Join(dir, name), filepath.Join(kept, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return kept, fmt.Errorf("standard: keeping %s: %w", name, err)
		}
	}
	return kept, write(config, s, info)
}

// ReadInfo reads standard.toml of config. Without that file there is no
// snapshot and it returns ErrNone.
func ReadInfo(config string) (Info, error) {
	data, err := os.ReadFile(filepath.Join(Dir(config), infoFile))
	if errors.Is(err, os.ErrNotExist) {
		return Info{}, ErrNone
	}
	if err != nil {
		return Info{}, fmt.Errorf("standard: %s: %w", infoFile, err)
	}
	var fi fileInfo
	if err := toml.Unmarshal(data, &fi); err != nil {
		return Info{}, fmt.Errorf("standard: %s: %w", infoFile, err)
	}
	taken, err := time.Parse(time.RFC3339Nano, fi.Taken)
	if err != nil {
		return Info{}, fmt.Errorf("standard: %s: taken: %w", infoFile, err)
	}
	info := Info{Taken: taken, Version: fi.Version, Kind: fi.Kind}
	if err := checkInfo(info); err != nil {
		return Info{}, fmt.Errorf("standard: %s: unknown kind %q", infoFile, fi.Kind)
	}
	return info, nil
}

// Load reads the snapshot of config. Without standard.toml there is none and
// it returns ErrNone; a snapshot with a table file that is missing, has
// another length, a wrong sum or another profile's number is an error that
// names the file.
func Load(config string) (*Snapshot, Info, error) {
	info, err := ReadInfo(config)
	if err != nil {
		return nil, Info{}, err
	}
	s, err := load(os.DirFS(Dir(config)))
	if err != nil {
		return nil, Info{}, err
	}
	return s, info, nil
}

// Resolve is the standard of a folder: the snapshot on disk; without one,
// Builtin with KindBuiltin when managed (the ledger holds positions, so
// Commander changed this keyboard before it could take a snapshot), else
// ErrNone. It writes nothing.
func Resolve(config string, managed bool) (*Snapshot, Info, error) {
	s, info, err := Load(config)
	if errors.Is(err, ErrNone) && managed {
		return Builtin(), Info{Kind: KindBuiltin}, nil
	}
	return s, info, err
}

// AtRest reports whether Commander is at rest for the keyboard of config:
// standard/rest exists. That file is the whole state.
func AtRest(config string) (bool, error) {
	_, err := os.Stat(filepath.Join(Dir(config), restFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// SetRest starts or ends the rest. Starting it creates standard/ when
// needed; ending a rest that is not on is no error.
func SetRest(config string, on bool) error {
	name := filepath.Join(Dir(config), restFile)
	if !on {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(Dir(config), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}
