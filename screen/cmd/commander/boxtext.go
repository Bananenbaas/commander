// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"errors"
	"io/fs"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/Bananenbaas/commander/screen/internal/sentence"
)

// logReason is the reason a message box gives when it cannot say a plain
// one; the raw error is in the log.
const logReason = "The reason is in the log."

// boxLogOK says whether this process's log is open, so that a box may point
// to it. Set once the log is opened.
var boxLogOK atomic.Bool

// Windows' ERROR_SHARING_VIOLATION and ERROR_LOCK_VIOLATION: another program
// has the file open or locked.
const (
	errSharingViolation = syscall.Errno(32)
	errLockViolation    = syscall.Errno(33)
)

// errorBoxText is the text of a message box for a failure: the lead as a
// sentence, then the reason as one, never the raw error. The reason names
// the path of a missing file or folder, one Windows refuses or one another
// program uses; any other cause is in the log, which the caller writes.
// When the log is not open the raw error stays in the box, in the form
// "lead:" and a blank line, as it is written nowhere else.
func errorBoxText(lead string, err error) string {
	if r := plainReason(err); r != "" {
		// The path stands as it is, so the reason is not made a sentence
		// again.
		return sentence.Join(lead, "") + " " + r
	}
	if !boxLogOK.Load() {
		return strings.TrimSuffix(lead, ".") + ":\n\n" + err.Error()
	}
	return sentence.Join(lead, logReason)
}

// plainReason is the reason sentence for err when it is about a path, ""
// when the cause is another one.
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
		return "Another program is using " + pe.Path + "."
	}
	return ""
}

// inUse reports whether err is Windows' sharing or lock violation.
func inUse(err error) bool {
	return runtime.GOOS == "windows" && (errors.Is(err, errSharingViolation) || errors.Is(err, errLockViolation))
}
