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

// openFailureText is the text of the box for a path or address the shell
// could not open. A path is said to be missing only when it really does not
// exist: the shell reports "file not found" also for a file that exists whose
// type has no program to open it, and that is another cause, in the log. A
// path is shown without one trailing separator, except a drive's root.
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

// withoutTrailingSeparator drops one separator at the end of a folder path,
// but not from a root such as C:\ or a lone separator.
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

// inUse reports whether err is Windows' sharing or lock violation.
func inUse(err error) bool {
	return runtime.GOOS == "windows" && (errors.Is(err, errSharingViolation) || errors.Is(err, errLockViolation))
}
