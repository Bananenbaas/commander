// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"fmt"
	"slices"
	"strings"
)

const betweenPaths = "|"

func splitPaths(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, betweenPaths)
}

func LoadDevicesFiles() ([]string, error) {
	s, _, err := load()
	return splitPaths(s.DevicesFiles), err
}

func ChangeDevicesFiles(change func(now []string) []string) error {
	var refused error
	err := updateIf(func(s *settings) bool {
		paths := change(splitPaths(s.DevicesFiles))
		if i := slices.IndexFunc(paths, func(p string) bool { return p == "" || strings.Contains(p, betweenPaths) }); i >= 0 {
			refused = fmt.Errorf("the path %q can't be noted", paths[i])
			return false
		}
		text := strings.Join(paths, betweenPaths)
		isDifferent := text != s.DevicesFiles
		s.DevicesFiles = text
		return isDifferent
	})
	if err != nil {
		return err
	}
	return refused
}
