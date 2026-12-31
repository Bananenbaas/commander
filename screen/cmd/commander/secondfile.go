// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/ownfiles"
	"github.com/Bananenbaas/commander/screen/internal/secondfile"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

func newUpdateClient(web http.RoundTripper, logf func(string, ...any)) *update.Client {
	return &update.Client{HTTP: &http.Client{Transport: web}, UserAgent: "Commander/" + version, Logf: logf}
}

func newSecondFile(exe string, client secondfile.Client, u *updater, logf func(string, ...any)) *secondfile.File {
	f := secondfile.New(secondfile.Options{
		Exe: exe, Version: version, Built: devices, Client: client, Logf: logf,
		Lock: func() (func(), error) { return u.lockFiles(exe, logf) },
	})
	u.second = f.WithUpdate
	return f
}

func (u *updater) lockFiles(exe string, logf func(string, ...any)) (unlock func(), err error) {
	if !u.begin() {
		return nil, secondfile.ErrBusy
	}
	if exe == "" {
		return u.end, nil
	}
	release, err := ownfiles.Lock(filepath.Dir(exe), 0)
	if err != nil {
		u.end()
		if errors.Is(err, ownfiles.ErrLocked) {
			err = fmt.Errorf("%w: %w", secondfile.ErrBusy, err)
		}
		return nil, err
	}
	return func() {
		if err := release(); err != nil {
			logf("letting go of the files beside Commander: %v", err)
		}
		u.end()
	}, nil
}
