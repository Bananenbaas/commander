// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"os"
	"strings"
)

const maxID = 64

func ValidUnit(id string) bool {
	return ValidPart(id) && strings.Contains(id, "-")
}

func ValidPart(id string) bool {
	if id == "" || len(id) > maxID || strings.HasPrefix(id, "-") || strings.HasSuffix(id, "-") {
		return false
	}
	return strings.IndexFunc(id, notInID) < 0
}

func notInID(r rune) bool {
	return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
}

func Units(dir string) []Device {
	entries, err := os.ReadDir(Path(dir, Devices))
	if err != nil {
		return nil
	}
	var out []Device
	for _, e := range entries {
		if !e.IsDir() || !ValidUnit(e.Name()) {
			continue
		}
		d := Device(e.Name())
		if fi, err := os.Stat(Path(dir, d.Settings())); err == nil && fi.Mode().IsRegular() {
			out = append(out, d)
		}
	}
	return out
}
