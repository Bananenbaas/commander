// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
	"github.com/Bananenbaas/commander/screen/internal/testtool"
)

const nameMax = 60

func gamingDevices(cs []device.HIDCollection) (list []device.HIDCollection, left int) {
	for _, d := range deviceread.Group(cs) {
		if deviceread.NoGamingDevice(d.Collections) {
			left++
		} else {
			list = append(list, d.Collections...)
		}
	}
	return list, left
}

func (sys System) plainJob(group []device.HIDCollection) *job {
	ids := fmt.Sprintf("%04x:%04x", group[0].Vendor, group[0].Product)
	raw := nameOf(group)
	name := testtool.Name(sys.words(raw))
	j := &job{name: name, ids: ids, group: group, receiver: raw == deviceread.ReceiverName, unnamed: name == "" || deviceread.SaysNothing(raw)}
	if name == "" || strings.HasPrefix(strings.ToUpper(raw), "HID") {
		j.name = textNoName
	}
	return j
}

func (r *runner) askNames() error {
	for _, j := range r.jobs {
		if j.color || !j.unnamed || r.sys.Dry {
			continue
		}
		r.say("")
		r.say(j.label())
		if names := r.sys.windowsNames(j.group); names != "" {
			r.say(fmt.Sprintf(textWindowsName, names))
		}
		r.note("%s Question: %s", r.clock(), textBrand)
		name, err := r.words(textBrand)
		if err != nil {
			return err
		}
		r.note("%s Answer: %s", r.clock(), name)
		if name != "?" {
			name = testtool.Name(name)
			j.name = cmp.Or(strings.TrimSpace(string([]rune(name)[:min(len([]rune(name)), nameMax)])), j.name)
		}
	}
	return nil
}

func (r *runner) throughReceiver(j *job, name string) {
	name = testtool.Name(r.sys.words(name))
	if !j.receiver || name == "" {
		return
	}
	j.name = name
	r.note(textThrough, name, deviceread.ReceiverName, j.ids)
}

func (r *runner) alsoRunning(j *job) {
	names, err := r.running()
	if err != nil {
		r.note("%s", r.outside((&BlockedError{Err: err}).Error()))
		return
	}
	if found := programsIn(names, j.dev.Programs, j.dev.Background, makerPrograms[j.group[0].Vendor], makerServices[j.group[0].Vendor], generalPrograms); len(found) > 0 {
		r.note(textAlsoRunning, strings.Join(found, ", "))
	}
}
