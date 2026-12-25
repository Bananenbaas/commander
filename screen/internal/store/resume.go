// SPDX-License-Identifier: GPL-2.0-or-later

package store

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	paths "github.com/Bananenbaas/commander/screen/internal/folder"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func readInto(abs, folder, into string) ([]Write, error) {
	entries, err := os.ReadDir(filepath.Join(abs, filepath.FromSlash(folder)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var out []Write
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(folder), e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, Write{Rel: into + "/" + e.Name(), Data: data})
	}
	return out, nil
}

func (r *rewrite) addCopies(abs string) error {
	copies, err := readInto(abs, layout.CopiesFolder, layout.KB7ProfilesFolder)
	for _, c := range copies {
		if fileBytes(r.kb7, c.Rel) == nil {
			r.kb7 = append(r.kb7, c)
		}
	}
	return err
}

func (r *rewrite) readStaged(abs string) (bool, error) {
	if !fileThere(abs, stagedReady) {
		return false, nil
	}
	var err error
	if r.kb7, err = readInto(abs, stagedProfiles, layout.KB7ProfilesFolder); err != nil {
		return false, err
	}
	staged, err := readInto(abs, stagedGames, paths.Profiles)
	if err != nil {
		return false, err
	}
	for _, w := range staged {
		data, err := stagedGame(abs, w)
		if err != nil {
			return false, err
		}
		if data != nil {
			r.games = append(r.games, Write{Rel: w.Rel, Data: data})
		}
	}
	if r.roots, err = layout.Leftovers(abs); err != nil {
		return false, err
	}
	made := len(r.kb7)
	if err = r.addCopies(abs); err != nil {
		return false, err
	}
	r.added = r.kb7[made:]
	if _, err := layout.LoadWith(abs, r.files()); err != nil {
		r.kb7, r.games, r.roots, r.added = nil, nil, nil, nil
		return false, nil
	}
	r.staged = true
	return true, nil
}

func stagedGame(abs string, w Write) ([]byte, error) {
	staged, err := layout.DecodeGameFile(w.Data)
	if err != nil {
		return w.Data, nil
	}
	data, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(w.Rel)))
	if errors.Is(err, fs.ErrNotExist) {
		if staged.Program != "" {
			return nil, nil
		}
		return w.Data, nil
	}
	if err != nil || bytes.Equal(data, w.Data) {
		return data, err
	}
	now, err := layout.DecodeGameFile(data)
	if err != nil {
		return nil, otherFile(fmt.Errorf("%s: %w", w.Rel, err))
	}
	if _, isOn := staged.Devices["kb7"]; !isOn {
		delete(now.Devices, "kb7")
	}
	if now.ShortName == "" {
		now.ShortName = staged.ShortName
	}
	return now.Encode()
}
