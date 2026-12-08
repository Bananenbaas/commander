// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"fmt"
	"sync/atomic"
)

// The levels of the log (Settings, "Log detail"). Normal writes what
// Commander always wrote; Detailed also writes what a save from the window
// changed, each write to a device, why the active game profile changed, and
// the retries and timeouts on the way.
const (
	LogNormal   = "normal"
	LogDetailed = "detailed"
)

// detail is the level in use and where its lines go. It is read by every
// goroutine that writes to a device, so it is kept in atomics: asking
// whether the log is detailed costs one load.
var detail struct {
	on   atomic.Bool
	logf atomic.Pointer[func(string, ...any)]
}

// SetDetailLog makes logf the writer of the detailed lines: Commander's own
// log. nil writes them nowhere, whatever the level.
func SetDetailLog(logf func(string, ...any)) {
	if logf == nil {
		detail.logf.Store(nil)
		return
	}
	detail.logf.Store(&logf)
}

// SetLogDetail puts the log at level, LogNormal or LogDetailed, at once;
// any other value is LogNormal. It does not save the level (SaveLogDetail
// does).
func SetLogDetail(level string) {
	detail.on.Store(level == LogDetailed)
}

// Detailed reports whether the log is detailed and has a writer. A caller
// that has to work to build a detailed line asks this first; a plain line
// goes through Detailf, which asks itself.
func Detailed() bool {
	return detail.on.Load() && detail.logf.Load() != nil
}

// Detailf writes one detailed line, formatted as fmt.Sprintf does, when the
// log is detailed; at Normal it returns before any formatting.
func Detailf(format string, args ...any) {
	if !detail.on.Load() {
		return
	}
	if p := detail.logf.Load(); p != nil {
		(*p)(format, args...)
	}
}

// validLogDetail reports whether level is one of the levels.
func validLogDetail(level string) bool { return level == LogNormal || level == LogDetailed }

// LoadLogDetail returns the level of the log: LogNormal or LogDetailed. It
// is LogNormal when there are no settings, the key is missing or it holds an
// unknown value.
func LoadLogDetail() (string, error) {
	s, _, err := load()
	if err != nil {
		return "", err
	}
	if s.LogDetail != LogDetailed {
		return LogNormal, nil
	}
	return LogDetailed, nil
}

// SaveLogDetail remembers the level of the log, LogNormal or LogDetailed,
// and keeps the other settings. A settings file that cannot be read is an
// error and is left alone. It does not change the level in use
// (SetLogDetail does).
func SaveLogDetail(level string) error {
	if !validLogDetail(level) {
		return fmt.Errorf("unknown log detail %q", level)
	}
	s, _, err := load()
	if err != nil {
		return err
	}
	s.LogDetail = level
	return save(s)
}
