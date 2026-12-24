// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package displaypad

import (
	"time"

	"golang.org/x/sys/unix"
)

func changeOf(path string) (changed time.Time, id uint64, err error) {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return time.Time{}, 0, err
	}
	return time.Unix(st.Ctim.Unix()), st.Ino, nil
}
