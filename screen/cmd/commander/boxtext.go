// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/Bananenbaas/commander/screen/internal/sentence"
)

const (
	logReason = "The reason is in the log."
	closeIt   = "Close that program, then try again."
)

var boxLogOK atomic.Bool

const (
	errSharingViolation = syscall.Errno(32)
	errLockViolation    = syscall.Errno(33)
)

func errorBoxText(lead string, err error) string {
	if r := plainReason(err); r != "" {
		return sentence.Join(lead, "") + " " + r
	}
	if !boxLogOK.Load() {
		return strings.TrimSuffix(lead, ".") + ":\n\n" + err.Error()
	}
	return sentence.Join(lead, logReason)
}

func plainReason(err error) string {
	var pe *fs.PathError
	if !errors.As(err, &pe) || pe.Path == "" {
		return ""
	}
	switch {
	case errors.Is(pe.Err, fs.ErrNotExist):
		return pe.Path + " is missing."
	case errors.Is(pe.Err, fs.ErrPermission):
		return "Windows won't let Commander open " + pe.Path + "."
	case inUse(pe.Err):
		return "Another program is using " + pe.Path + ". " + closeIt
	}
	return ""
}

func openFailureText(path string, err error) string {
	shown := path
	if !strings.Contains(path, "://") {
		shown = withoutTrailingSeparator(path)
		if _, serr := os.Stat(path); errors.Is(serr, fs.ErrNotExist) {
			err = &fs.PathError{Op: "open", Path: shown, Err: fs.ErrNotExist}
		}
	}
	return errorBoxText("Can't open "+shown+".", err)
}

func withoutTrailingSeparator(path string) string {
	if len(path) < 2 || (path[len(path)-1] != '\\' && path[len(path)-1] != '/') {
		return path
	}
	cut := path[:len(path)-1]
	if strings.HasSuffix(cut, ":") {
		return path
	}
	return cut
}

func inUse(err error) bool {
	return runtime.GOOS == "windows" && (errors.Is(err, errSharingViolation) || errors.Is(err, errLockViolation))
}
