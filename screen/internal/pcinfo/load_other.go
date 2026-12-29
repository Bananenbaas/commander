// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package pcinfo

import (
	"errors"
	"time"
)

var errWindows = errors.New("pcinfo: the PC's load is read on Windows only")

type noSource struct{}

func newSource() source { return noSource{} }

func (noSource) processor() (idle, total uint64, err error) { return 0, 0, errWindows }
func (noSource) memory() (float64, error)                   { return 0, errWindows }
func (noSource) network() ([]link, error)                   { return nil, errWindows }
func (noSource) disk() (float64, bool, error)               { return 0, false, errWindows }
func (noSource) gpu() (map[string]float64, bool, error)     { return nil, false, errWindows }
func (noSource) close()                                     {}

func LocalTime() time.Time {
	t := time.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}
