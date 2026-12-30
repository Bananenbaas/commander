// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

func LoadShowDisconnected() (bool, error) {
	s, _, err := load()
	return s.ShowDisconnected == nil || *s.ShowDisconnected, err
}

func SaveShowDisconnected(on bool) error {
	return update(func(s *settings) { s.ShowDisconnected = &on })
}
