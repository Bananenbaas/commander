// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package control

import "syscall"

var (
	diskFull = []error{syscall.ENOSPC, syscall.EDQUOT}
	inUse    = []error{syscall.EBUSY, syscall.ETXTBSY}
)
