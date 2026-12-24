// SPDX-License-Identifier: GPL-2.0-or-later

//go:build ignore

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
