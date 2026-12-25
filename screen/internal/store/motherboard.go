// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type DamagedError struct{ err error }

func (e *DamagedError) Error() string { return e.err.Error() }
func (e *DamagedError) Unwrap() error { return e.err }

func MotherboardSettings(dir string) (*layout.MotherboardFile, error) {
	return layout.LoadMotherboard(dir, nil)
}

func SaveMotherboard(dir, board string, zones []layout.BoardZone) (Result, error) {
	board = strings.TrimSpace(board)
	if board == "" {
		return Result{}, errors.New("the motherboard has no name")
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	f, err := MotherboardSettings(abs)
	if err != nil {
		var unread *fs.PathError
		if errors.As(err, &unread) {
			return Result{}, err
		}
		return Result{}, &DamagedError{otherFile(err)}
	}
	i := slices.IndexFunc(f.Boards, func(b layout.BoardSettings) bool { return strings.TrimSpace(b.Name) == board })
	if i < 0 {
		i = len(f.Boards)
		f.Boards = append(f.Boards, layout.BoardSettings{Name: board})
	}
	for _, z := range zones {
		setZone(&f.Boards[i], z)
	}
	data, err := f.Encode()
	if err != nil {
		return Result{}, err
	}
	if _, err := layout.DecodeMotherboardFile(data); err != nil {
		return Result{}, err
	}
	res := Result{Change: Reload}
	if err := commit(abs, []Write{{Rel: layout.MotherboardSettingsFile, Data: data}}, &res); err != nil {
		return res, err
	}
	res.Version = Version(data)
	return res, nil
}

func setZone(b *layout.BoardSettings, z layout.BoardZone) {
	i := slices.IndexFunc(b.Zones, func(have layout.BoardZone) bool { return have.ID == z.ID })
	if i < 0 {
		b.Zones = append(b.Zones, layout.UnsetBoardZone(z.ID).With(z))
		return
	}
	b.Zones[i] = b.Zones[i].With(z)
}

func motherboardLossless(data []byte) bool {
	f, err := layout.DecodeMotherboardFile(data)
	if err != nil {
		return false
	}
	out, err := f.Encode()
	return err == nil && string(out) == string(data)
}
