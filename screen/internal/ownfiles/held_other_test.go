// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package ownfiles

import "syscall"

var noLinksHere error = syscall.EPERM
