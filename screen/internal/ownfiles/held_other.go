// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package ownfiles

import (
	"errors"
	"os"
	"syscall"
)

func openHeld(path string) (*os.File, error) { return openAny(path) }

func openAny(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
}

func openToWrite(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|syscall.O_NOFOLLOW, 0)
}

func moveFile(h *Held, to string, isReplacing bool) error {
	if isReplacing {
		return os.Rename(h.path, to)
	}
	if err := os.Link(h.path, to); err != nil {
		return err
	}
	return os.Remove(h.path)
}

func deleteFile(h *Held) error { return os.Remove(h.path) }

func isBusy(error) bool { return false }

func isUnknown(err error) bool {
	return errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.ENOSYS)
}
