// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
)

func DrySystem(devs []Device, out io.Writer) System {
	all := slices.Concat(devs, watched(devs), boardExamples())
	var cs []device.HIDCollection
	for i, d := range all {
		c := d.Example
		c.Path = fmt.Sprintf("example %d", i+1)
		cs = append(cs, c)
	}
	return System{
		Dry:      true,
		Devices:  devs,
		Access:   dryAccess(out),
		Out:      out,
		List:     func() ([]device.HIDCollection, error) { return cs, nil },
		Programs: func() ([]string, error) { return nil, nil },
		WindowsLighting: func(string) (WindowsLighting, error) {
			return WindowsLighting{}, nil
		},
		Open: func(c device.HIDCollection, _ Use) (Handle, error) {
			for _, d := range all {
				if d.takes(c) {
					return NewFake(d, c), nil
				}
			}
			return nil, errors.New("devicetest: no example of this device")
		},
		Now:   time.Now,
		Sleep: func(time.Duration) {},
	}
}
