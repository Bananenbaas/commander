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

const (
	owedWord        = "save"
	interruptedWord = "interrupted"
)

const (
	RestDefaults = "defaults"
	RestAsIs     = "asis"
	RestFactory  = "factory"
)

const (
	ChangedFound      = "found"
	ChangedUnfinished = "unfinished"
)

func Dir(config string) string { return folder.Path(config, folder.KB7.Defaults()) }

type fileInfo struct {
	Taken   string `toml:"taken"`
	Version string `toml:"version"`
	Kind    string `toml:"kind"`
}

func checkInfo(info Info) error {
	switch info.Kind {
	case KindFactory, KindFound, KindBuiltin:
		return nil
	}
	return fmt.Errorf("defaults: unknown kind %q", info.Kind)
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

func exists(config string) (bool, error) {
	_, err := os.Stat(filepath.Join(Dir(config), infoFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

var putFile = put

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

func Resolve(config string, managed bool) (*Snapshot, Info, error) {
	s, info, err := Load(config)
	if errors.Is(err, ErrNone) && managed {
		return Builtin(), Info{Kind: KindBuiltin}, nil
	}
	return s, info, err
}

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

func AtRest(config string) (bool, error) {
	_, err := os.Stat(filepath.Join(Dir(config), restFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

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

func SetRest(config, kind string) error {
	switch kind {
	case "", RestDefaults, RestAsIs, RestFactory:
		return setMarker(config, restFile, kind)
	}
	return fmt.Errorf("defaults: unknown kind of rest %q", kind)
}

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

func SetChanged(config, reason string) error {
	switch reason {
	case "", ChangedFound, ChangedUnfinished:
		return setMarker(config, changedFile, reason)
	}
	return fmt.Errorf("defaults: unknown reason %q for a changed keyboard", reason)
}

func Owed(config string) (bool, error) {
	_, ok, err := readMarker(config, owedFile)
	return ok, err
}

func SetOwed(config string, owed bool) error {
	if !owed {
		return setMarker(config, owedFile, "")
	}
	return setMarker(config, owedFile, owedWord)
}

func Interrupted(config string) (bool, error) {
	word, ok, err := readMarker(config, owedFile)
	return ok && word == interruptedWord, err
}

func SetInterrupted(config string) error {
	return setMarker(config, owedFile, interruptedWord)
}
