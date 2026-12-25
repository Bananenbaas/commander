// SPDX-License-Identifier: GPL-2.0-or-later

package store

func fileInUse(error) bool { return false }

func notReplaced(_ string, err error) error { return pathError(err) }
