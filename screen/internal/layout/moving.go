// SPDX-License-Identifier: GPL-2.0-or-later

package layout

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

var MovingFile = kb7Dir + "/moving.toml"

type Moving struct {
	Profiles []MovingProfile `toml:"profile"`
}

type MovingProfile struct {
	File string `toml:"file"`
	From int64  `toml:"from"`
	To   int64  `toml:"to"`
}

func (m *Moving) Encode() ([]byte, error) { return encode(m) }

func readMoving(dir string, files map[string][]byte) (*Moving, error) {
	if b, ok := files[MovingFile]; ok && b == nil {
		return nil, nil
	}
	data, err := fileBytes(dir, MovingFile, files)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", MovingFile, err)
	}
	var m Moving
	if decodeStrict(data, &m) != nil {
		return nil, nil
	}
	return &m, nil
}

func isShared(places map[string]byte) bool {
	taken := map[byte]bool{}
	for _, at := range places {
		if taken[at] {
			return true
		}
		taken[at] = true
	}
	return false
}

func (m *Moving) unfinished(places map[string]byte, isNewer func(file string) bool) []MovingProfile {
	var left []MovingProfile
	isChangedSince, hasBegun, isTorn := false, false, isShared(places)
	after := map[string]byte{}
	for file, at := range places {
		after[file] = at
	}
	for _, p := range m.Profiles {
		at, isOn := places[p.File]
		isPlace := p.To >= 0 && p.To <= maxProfile
		switch {
		case isOn && isPlace && int64(at) == p.From:
			left = append(left, p)
			isChangedSince = isChangedSince || isNewer(p.File)
			after[p.File] = byte(p.To)
		case isOn && isPlace && int64(at) == p.To:
			hasBegun = true
		case !isTorn:
			return nil
		}
	}
	if !hasBegun || isShared(after) || isChangedSince && !isTorn {
		return nil
	}
	return left
}

func finishMoving(dir string, files map[string][]byte, byFile map[string]*Game) error {
	m, err := readMoving(dir, files)
	if err != nil || m == nil {
		return err
	}
	places := map[string]byte{}
	for file, g := range byFile {
		if g.KB7 != nil {
			places[file] = *g.KB7
		}
	}
	timeOf := func(file string) time.Time {
		fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file)))
		if err != nil {
			return time.Time{}
		}
		return fi.ModTime()
	}
	began := timeOf(MovingFile)
	for _, p := range m.unfinished(places, func(file string) bool { return timeOf(file).After(began) }) {
		to := byte(p.To)
		byFile[p.File].KB7 = &to
	}
	return nil
}
