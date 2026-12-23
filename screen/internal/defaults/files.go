// SPDX-License-Identifier: GPL-2.0-or-later

package defaults

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/Bananenbaas/commander/screen/internal/folder"
)

const (
	infoFile    = "defaults.toml"
	restFile    = "rest"
	changedFile = "changed"
	owedFile    = "owed"
)

// owedWord is the one word the owed marker holds: a save is owed.
const owedWord = "save"

// How a rest began, the one word the rest marker holds.
const (
	RestDefaults = "defaults" // the defaults were restored on the keyboard
	RestAsIs     = "asis"     // the keyboard was kept as something else made it
	RestFactory  = "factory"  // the keyboard was factory reset on the user's request
)

// Why the keyboard does not hold Commander's layout, the one word the
// changed marker holds.
const (
	ChangedFound      = "found"      // the comparison found the keyboard changed
	ChangedUnfinished = "unfinished" // work of Commander's on the keyboard did not finish
)

// Dir is the folder of the defaults in the configuration folder config. It
// holds the snapshot, the snapshots that were replaced, the rest marker and
// the changed marker.
func Dir(config string) string { return folder.Path(config, folder.KB7.Defaults()) }

// fileInfo is defaults.toml. The time is kept as text, so the file reads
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
	return fmt.Errorf("defaults: unknown kind %q", info.Kind)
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

// exists reports whether config holds a defaults.toml, which is what makes a
// snapshot: it is written last and moved away first.
func exists(config string) (bool, error) {
	_, err := os.Stat(filepath.Join(Dir(config), infoFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// putFile writes one file of devices/kb7/defaults/; the tests replace it to
// let a write fail part-way.
var putFile = put

// write puts the sixteen tables, screen.bin when s has the screen settings,
// and then defaults.toml in devices/kb7/defaults/.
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
	names := fileNames()
	if s.Screen != nil {
		tables[screenFile] = s.Screen.Bytes()
		names = append(names, screenFile)
	} else if err := os.Remove(filepath.Join(dir, screenFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		// One left from a write that did not finish is not this snapshot's.
		return fmt.Errorf("defaults: %s: %w", screenFile, err)
	}
	for _, name := range names {
		if err := putFile(dir, name, tables[name]); err != nil {
			return fmt.Errorf("defaults: %s: %w", name, err)
		}
	}
	var buf bytes.Buffer
	fi := fileInfo{Taken: info.Taken.Format(time.RFC3339Nano), Version: info.Version, Kind: info.Kind}
	if err := toml.NewEncoder(&buf).Encode(fi); err != nil {
		return fmt.Errorf("defaults: %s: %w", infoFile, err)
	}
	if err := putFile(dir, infoFile, buf.Bytes()); err != nil {
		return fmt.Errorf("defaults: %s: %w", infoFile, err)
	}
	return nil
}

// Save stores s as the defaults of config: every table as Bytes gives it,
// which for a table that was read is exactly what was read, and defaults.toml
// last, so that its presence means the snapshot is complete. It refuses when
// the folder holds a snapshot already: the defaults are never replaced without
// the user asking (see Replace).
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
		return fmt.Errorf("defaults: %s holds a snapshot already; it is not replaced", Dir(config))
	}
	return write(config, s, info)
}

// Replace stores s as the defaults of config in place of the ones it holds.
// The old files are moved to a folder devices/kb7/defaults/replaced-<date>, or
// replaced-<date>-2 and so on when that exists, before the new ones are
// written; kept is that folder. The date is the day s was taken. Without a
// snapshot to replace it saves like Save and kept is empty. The markers stay
// where they are.
//
// When the new snapshot cannot be written, the old files are moved back and
// what was written of the new one is removed, so that Load gives the old
// defaults again; kept is then empty. Only when that fails too is kept the
// folder the old files are still in.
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
	// defaults.toml goes first: from here on the folder holds no snapshot
	// until the new one is complete. A table file that is missing made the
	// old snapshot unusable already; what is left of it is still kept.
	for _, name := range append([]string{infoFile}, allFiles()...) {
		err := os.Rename(filepath.Join(dir, name), filepath.Join(kept, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return kept, fmt.Errorf("defaults: keeping %s: %w", name, err)
		}
	}
	werr := write(config, s, info)
	if werr == nil {
		return kept, nil
	}
	if err := putBack(dir, kept); err != nil {
		return kept, errors.Join(werr, fmt.Errorf("defaults: the defaults saved before are in %s and could not be put back: %w", kept, err))
	}
	return "", werr
}

// putBack undoes a Replace whose write failed: it removes what was written
// of the new snapshot from dir, moves the files in kept back and removes
// kept. defaults.toml goes back last, as its presence says the snapshot is
// complete.
func putBack(dir, kept string) error {
	names := append(allFiles(), infoFile)
	for _, name := range names {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, name := range names {
		err := os.Rename(filepath.Join(kept, name), filepath.Join(dir, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Remove(kept)
}

// ReadInfo reads defaults.toml of config. Without that file there is no
// snapshot and it returns ErrNone.
func ReadInfo(config string) (Info, error) {
	data, err := os.ReadFile(filepath.Join(Dir(config), infoFile))
	if errors.Is(err, os.ErrNotExist) {
		return Info{}, ErrNone
	}
	if err != nil {
		return Info{}, fmt.Errorf("defaults: %s: %w", infoFile, err)
	}
	var fi fileInfo
	if err := toml.Unmarshal(data, &fi); err != nil {
		return Info{}, fmt.Errorf("defaults: %s: %w", infoFile, err)
	}
	taken, err := time.Parse(time.RFC3339Nano, fi.Taken)
	if err != nil {
		return Info{}, fmt.Errorf("defaults: %s: taken: %w", infoFile, err)
	}
	info := Info{Taken: taken, Version: fi.Version, Kind: fi.Kind}
	if err := checkInfo(info); err != nil {
		return Info{}, fmt.Errorf("defaults: %s: unknown kind %q", infoFile, fi.Kind)
	}
	return info, nil
}

// Load reads the snapshot of config. Without defaults.toml there is none and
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

// Resolve is the defaults of a folder: the snapshot on disk; without one,
// Builtin with KindBuiltin when managed (the ledger is not Untouched, so
// Commander changed this keyboard before it could take a snapshot), else
// ErrNone. It writes nothing.
func Resolve(config string, managed bool) (*Snapshot, Info, error) {
	s, info, err := Load(config)
	if errors.Is(err, ErrNone) && managed {
		return Builtin(), Info{Kind: KindBuiltin}, nil
	}
	return s, info, err
}

// readMarker reads the marker name of config and returns its one word; ok is
// false when there is no such file. A marker that is there and cannot be read
// is an error.
func readMarker(config, name string) (word string, ok bool, err error) {
	data, err := os.ReadFile(filepath.Join(Dir(config), name))
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("defaults: %s: %w", name, err)
	}
	return strings.TrimSpace(string(data)), true, nil
}

// setMarker writes word to the marker name of config, creating
// devices/kb7/defaults/ when needed, or removes the marker when word is empty;
// removing one that is not there is no error.
func setMarker(config, name, word string) error {
	if word == "" {
		err := os.Remove(filepath.Join(Dir(config), name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("defaults: %s: %w", name, err)
		}
		return nil
	}
	if err := os.MkdirAll(Dir(config), 0o755); err != nil {
		return err
	}
	if err := put(Dir(config), name, []byte(word+"\n")); err != nil {
		return fmt.Errorf("defaults: %s: %w", name, err)
	}
	return nil
}

// AtRest reports whether Commander is at rest for the keyboard of config:
// devices/kb7/defaults/rest exists. That the file is there is the whole state;
// the word in it only says how the rest began (see RestKind). An error means
// the marker may be there and could not be looked at: the caller must then
// leave the keyboard alone, as at rest.
func AtRest(config string) (bool, error) {
	_, err := os.Stat(filepath.Join(Dir(config), restFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// RestKind says how the rest of config began: RestDefaults, RestAsIs or
// RestFactory, and "" when Commander is not at rest. A marker that is empty or holds another
// word, as one written before the kind was recorded, is RestDefaults: the
// only rest there was then began with the defaults restored.
func RestKind(config string) (string, error) {
	word, ok, err := readMarker(config, restFile)
	if err != nil || !ok {
		return "", err
	}
	switch word {
	case RestAsIs, RestFactory:
		return word, nil
	}
	return RestDefaults, nil
}

// SetRest starts the rest of config with how it began, RestDefaults,
// RestAsIs or RestFactory, or ends it when kind is empty. Starting it creates
// devices/kb7/defaults/ when needed; ending a rest that is not on is no error.
func SetRest(config, kind string) error {
	switch kind {
	case "", RestDefaults, RestAsIs, RestFactory:
		return setMarker(config, restFile, kind)
	}
	return fmt.Errorf("defaults: unknown kind of rest %q", kind)
}

// Changed says why the keyboard of config does not hold Commander's layout:
// ChangedFound or ChangedUnfinished, and "" when devices/kb7/defaults/changed
// does not exist, which is a keyboard that holds the layout as far as
// Commander knows. A marker with no word or another one is ChangedFound: that
// it is there says that the keyboard changed.
func Changed(config string) (reason string, err error) {
	word, ok, err := readMarker(config, changedFile)
	if err != nil || !ok {
		return "", err
	}
	if word == ChangedUnfinished {
		return ChangedUnfinished, nil
	}
	return ChangedFound, nil
}

// SetChanged records why the keyboard of config does not hold Commander's
// layout, ChangedFound or ChangedUnfinished, so that it is known after a
// restart; an empty reason removes the marker. Removing one that is not
// there is no error.
func SetChanged(config, reason string) error {
	switch reason {
	case "", ChangedFound, ChangedUnfinished:
		return setMarker(config, changedFile, reason)
	}
	return fmt.Errorf("defaults: unknown reason %q for a changed keyboard", reason)
}

// Owed says whether a save to the keyboard of config is still owed:
// devices/kb7/defaults/owed exists, because a save from Commander did not
// reach the keyboard. That the file is there is the whole state, whatever it
// holds.
func Owed(config string) (bool, error) {
	_, ok, err := readMarker(config, owedFile)
	return ok, err
}

// SetOwed records that a save to the keyboard of config is still owed, or
// that it is not when owed is false, so that it is known after a restart.
// Removing a marker that is not there is no error.
func SetOwed(config string, owed bool) error {
	if !owed {
		return setMarker(config, owedFile, "")
	}
	return setMarker(config, owedFile, owedWord)
}
