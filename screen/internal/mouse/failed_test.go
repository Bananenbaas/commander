// SPDX-License-Identifier: GPL-2.0-or-later

package mouse

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/hidpp"
	"github.com/Bananenbaas/commander/screen/internal/procs"
)

func TestAMouseThatFailsIsNotGone(t *testing.T) {
	var err error
	ghub := false
	var told []Verdict
	var log []string
	o := &Owner{
		Open: func() (*hidpp.Device, error) { return nil, err },
		Running: func([]string) (map[string]bool, error) {
			return map[string]bool{procs.GHub[0]: ghub}, nil
		},
		OnVerdict: func(v Verdict) { told = append(told, v) },
		Logf:      func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) },
	}
	for _, c := range []struct {
		err  error
		want device.RefusalKind
	}{
		{errors.New("access is denied"), device.Failed}, {errors.New("access is denied"), device.Failed}, {hidpp.ErrNotFound, device.NotRefused},
		{errors.New("access is denied"), device.Failed}, {hidpp.ErrUnsupported, device.NotRefused},
	} {
		err = c.err
		if o.Check() || o.Refusal().Kind != c.want {
			t.Errorf("%v: %+v, want kind %d", c.err, o.Refusal(), c.want)
		}
	}
	if len(told) != 4 {
		t.Errorf("told %+v, want each change once", told)
	}
	if len(log) != 2 || log[0] != "mouse: access is denied" {
		t.Errorf("the log %q, want the reason of each failure once", log)
	}
	err, ghub = errors.New("access is denied"), true
	o.Battery()
	if o.Refusal() != (device.Refusal{}) {
		t.Errorf("while G HUB runs: %+v", o.Refusal())
	}
}
