// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

func LoadUpdateFiles() (newFile, oldFile string, err error) {
	s, _, err := load()
	if err != nil {
		return "", "", err
	}
	return s.UpdateNew, s.UpdateOld, nil
}

func SaveUpdateFiles(newFile, oldFile string) error {
	return update(func(s *settings) { s.UpdateNew, s.UpdateOld = newFile, oldFile })
}
