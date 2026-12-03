// SPDX-License-Identifier: GPL-2.0-or-later

//go:build ignore

// Command gen writes the Windows resources of the programs. Run it in the
// screen module:
//
//	go run internal/icon/gen/main.go [-version v0.2.0]
//
// It writes rsrc_windows_amd64.syso in cmd/commander (the icon, the
// application manifest and the version), cmd/devicetest and cmd/writetest
// (the icon and the version) and cmd/kb7screen (the version),
// cmd/commander/commander.ico and
// internal/icon/helmet-256.png. The committed files carry the version dev
// (0.0.0.0); the release build runs it with the tag and does not commit the
// result.
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/Bananenbaas/commander/screen/internal/icon"
)

func main() {
	tag := flag.String("version", "dev", "the release tag, such as v0.2.0-beta.1")
	flag.Parse()
	files, err := icon.Files(*tag)
	if err != nil {
		log.Fatal(err)
	}
	for name, data := range files {
		path := filepath.FromSlash(name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
