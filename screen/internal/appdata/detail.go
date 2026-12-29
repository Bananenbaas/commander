// SPDX-License-Identifier: GPL-2.0-or-later

package appdata

import (
	"fmt"
	"sync/atomic"
)

const (
	LogNormal   = "normal"
	LogDetailed = "detailed"
)

var detail struct {
	on   atomic.Bool
	logf atomic.Pointer[func(string, ...any)]
}

func SetDetailLog(logf func(string, ...any)) {
	if logf == nil {
		detail.logf.Store(nil)
		return
	}
	detail.logf.Store(&logf)
}

func SetLogDetail(level string) {
	detail.on.Store(level == LogDetailed)
}

func Detailed() bool {
	return detail.on.Load() && detail.logf.Load() != nil
}

func Detailf(format string, args ...any) {
	if detail.on.Load() {
		Notef(format, args...)
	}
}

func Notef(format string, args ...any) {
	if p := detail.logf.Load(); p != nil {
		(*p)(format, args...)
	}
}

func validLogDetail(level string) bool { return level == LogNormal || level == LogDetailed }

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

func SaveLogDetail(level string) error {
	if !validLogDetail(level) {
		return fmt.Errorf("unknown log detail %q", level)
	}
	return update(func(s *settings) { s.LogDetail = level })
}
