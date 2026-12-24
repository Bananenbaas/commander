// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	portableFolder = "config"
	portableOwn    = "commander"
)

func portableConfig(exe string) string {
	if exe == "" {
		return ""
	}
	dir := filepath.Join(filepath.Dir(exe), portableFolder)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return ""
	}
	return dir
}

func portableHome(config string) string {
	return filepath.Join(config, portableOwn)
}

func samePath(a, b string) bool {
	aa, err := filepath.Abs(a)
	if err != nil {
		return false
	}
	bb, err := filepath.Abs(b)
	if err != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}
