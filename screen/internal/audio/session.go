// SPDX-License-Identifier: GPL-2.0-or-later

package audio

type Session struct {
	ID     string
	Name   string
	Level  int
	Muted  bool
	Active bool
}
