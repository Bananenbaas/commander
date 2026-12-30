// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"net/http"

	"github.com/Bananenbaas/commander/screen/internal/secondfile"
	"github.com/Bananenbaas/commander/screen/internal/update"
)

func newUpdateClient(logf func(string, ...any)) *update.Client {
	return &update.Client{HTTP: &http.Client{}, UserAgent: "Commander/" + version, Logf: logf}
}

func newSecondFile(exe string, client secondfile.Client, u *updater, logf func(string, ...any)) *secondfile.File {
	f := secondfile.New(secondfile.Options{
		Exe: exe, Version: version, Built: devices,
		Client: client, Lock: u.begin, Unlock: u.end, Logf: logf,
	})
	u.second = f.WithUpdate
	return f
}
