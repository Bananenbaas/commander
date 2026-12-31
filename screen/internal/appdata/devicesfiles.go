// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"fmt"
	"strings"
)

const (
	betweenPaths = "|"
	beforeSum    = "*"
)

type DevicesFile struct{ Path, Sum string }

func readDevicesFiles(text string) []DevicesFile {
	if text == "" {
		return nil
	}
	var all []DevicesFile
	for _, note := range strings.Split(text, betweenPaths) {
		path, sum, _ := strings.Cut(note, beforeSum)
		all = append(all, DevicesFile{path, sum})
	}
	return all
}

func (f DevicesFile) note() string {
	if f.Sum == "" {
		return f.Path
	}
	return f.Path + beforeSum + f.Sum
}

func (f DevicesFile) canBeNoted() bool {
	return f.Path != "" && !strings.ContainsAny(f.Path+f.Sum, betweenPaths+beforeSum)
}

func LoadDevicesFiles() ([]DevicesFile, error) {
	s, _, err := load()
	return readDevicesFiles(s.DevicesFiles), err
}

func ChangeDevicesFiles(change func(now []DevicesFile) []DevicesFile) error {
	var refused error
	err := updateIf(func(s *settings) bool {
		var notes []string
		for _, f := range change(readDevicesFiles(s.DevicesFiles)) {
			if !f.canBeNoted() {
				refused = fmt.Errorf("the path %q can't be noted", f.Path)
				return false
			}
			notes = append(notes, f.note())
		}
		text := strings.Join(notes, betweenPaths)
		isDifferent := text != s.DevicesFiles
		s.DevicesFiles = text
		return isDifferent
	})
	if err != nil {
		return err
	}
	return refused
}
