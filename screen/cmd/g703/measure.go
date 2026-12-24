// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/hidpp"
)

const pingByte = 0xaa

var looked = []uint16{
	hidpp.FeatureName,
	hidpp.FeatureOnboardProfiles,
	hidpp.FeatureBatteryVoltage,
	hidpp.FeatureAdjustableDPI,
	hidpp.FeatureReportRate,
}

func measure(w io.Writer, d *hidpp.Device, procNames []string, now time.Time) error {
	m := &measurer{w: w, d: d}
	fmt.Fprintln(w, "g703 measure: requests that only read, with the raw answers")

	r, err := m.ask(0x0000, 0x00, 1, 0x00, 0x00, pingByte)
	if err != nil {
		tail(w, procNames, now)
		return fmt.Errorf("the mouse does not answer: %w", err)
	}
	fmt.Fprintf(w, "protocol: HID++ %d.%d\n", r[0], r[1])

	if r, err := m.ask(0x0000, 0x00, 0, byte(hidpp.FeatureSet>>8), byte(hidpp.FeatureSet)); err == nil && r[0] != 0 {
		set := r[0]
		if r, err := m.ask(hidpp.FeatureSet, set, 0); err == nil {
			for i := byte(1); i <= r[0] && i != 0; i++ {
				m.ask(hidpp.FeatureSet, set, 1, i)
			}
		}
	}

	index := map[uint16]byte{}
	for _, id := range looked {
		r, err := m.ask(0x0000, 0x00, 0, byte(id>>8), byte(id))
		switch {
		case err != nil:
		case r[0] == 0:
			fmt.Fprintf(w, "feature %04x is not there: its requests are left out\n", id)
		default:
			index[id] = r[0]
		}
	}

	if ix, ok := index[hidpp.FeatureName]; ok {
		if r, err := m.ask(hidpp.FeatureName, ix, 0); err == nil {
			var name []byte
			for len(name) < int(r[0]) {
				part, err := m.ask(hidpp.FeatureName, ix, 1, byte(len(name)))
				if err != nil {
					break
				}
				name = append(name, part...)
			}
			fmt.Fprintf(w, "name: %q\n", name[:min(len(name), int(r[0]))])
		}
	}
	if ix, ok := index[hidpp.FeatureOnboardProfiles]; ok {
		m.ask(hidpp.FeatureOnboardProfiles, ix, 0)
		m.ask(hidpp.FeatureOnboardProfiles, ix, 2)
		m.ask(hidpp.FeatureOnboardProfiles, ix, 4)
	}
	if ix, ok := index[hidpp.FeatureBatteryVoltage]; ok {
		m.ask(hidpp.FeatureBatteryVoltage, ix, 0)
	}
	if ix, ok := index[hidpp.FeatureAdjustableDPI]; ok {
		m.ask(hidpp.FeatureAdjustableDPI, ix, 0)
		m.ask(hidpp.FeatureAdjustableDPI, ix, 1, 0x00)
	}
	if ix, ok := index[hidpp.FeatureReportRate]; ok {
		m.ask(hidpp.FeatureReportRate, ix, 0)
	}
	tail(w, procNames, now)
	return nil
}

type measurer struct {
	w io.Writer
	d *hidpp.Device
}

func (m *measurer) ask(id uint16, index, function byte, params ...byte) ([]byte, error) {
	start := time.Now()
	r, err := m.d.Request(index, function, params...)
	ms := float64(time.Since(start).Microseconds()) / 1000
	p := "-"
	if len(params) > 0 {
		p = fmt.Sprintf("% x", params)
	}
	line := fmt.Sprintf("feature %04x index %02x function %d params %s", id, index, function, p)
	if err != nil {
		fmt.Fprintf(m.w, "%s error %v (%.1f ms)\n", line, err, ms)
	} else {
		fmt.Fprintf(m.w, "%s answer % x (%.1f ms)\n", line, r, ms)
	}
	return r, err
}

func tail(w io.Writer, procNames []string, now time.Time) {
	if procNames == nil {
		fmt.Fprintln(w, "processes lghub*, logi*: the list could not be read")
	} else {
		var found []string
		for _, n := range procNames {
			l := strings.ToLower(n)
			if strings.HasPrefix(l, "lghub") || strings.HasPrefix(l, "logi") {
				found = append(found, n)
			}
		}
		slices.Sort(found)
		found = slices.Compact(found)
		list := "none"
		if len(found) > 0 {
			list = strings.Join(found, ", ")
		}
		fmt.Fprintf(w, "processes lghub*, logi*: %s\n", list)
	}
	fmt.Fprintf(w, "date %s\n", now.Format("2006-01-02 15:04:05 -0700"))
}
