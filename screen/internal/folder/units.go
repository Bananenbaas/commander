// SPDX-License-Identifier: GPL-2.0-or-later

package folder

import (
	"os"
	"regexp"
	"strings"
)

const maxID = 64

var deviceTable = regexp.MustCompile(`(?m)^\x{FEFF}?[ \t]*\[{0,2}[ \t]*device[ \t]*([\].=]|\r?$)`)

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

func LightingProfile(rel string) (game string, ok bool) {
	parts := strings.Split(rel, "/")
	if len(parts) != 4 || !strings.EqualFold(parts[0], Devices) || !strings.EqualFold(parts[2], Profiles) {
		return "", false
	}
	id := strings.ToLower(parts[1])
	if id != string(Everest) && !ValidUnit(id) {
		return "", false
	}
	return Profiles + "/" + parts[3], true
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
		if describesDevice(Path(dir, d.Settings())) {
			out = append(out, d)
		}
	}
	return out
}

func describesDevice(path string) bool {
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	data, err := os.ReadFile(path)
	return err != nil || deviceTable.Match(data)
}
