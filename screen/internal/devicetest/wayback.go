// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type AskBack struct {
	First string
	Ask   string
	Brief string
	IfNot string
}

func (r *runner) wayBack(j *job, goesOn bool) error {
	defer r.close(j)
	if !j.changed || j.back {
		return nil
	}
	j.back = true
	r.note("")
	packets := slices.Clone(j.dev.Restore)
	if j.dev.Back != nil {
		packets = append(packets, j.dev.Back(j.shown)...)
	}
	var missing []string
	for i, z := range j.dev.Zones {
		if z.Before == "" || !j.touched[i] {
			continue
		}
		if p, ok := j.before.packets[z.Before]; ok {
			packets = append(packets, p)
		} else {
			missing = append(missing, z.Name)
		}
	}
	err := r.sendBack(j, packets)
	if err != nil {
		r.both(textBackNotSent)
		r.note("Cause: %s", r.outside(err.Error()))
	} else if len(packets) > 0 {
		r.both(cmp.Or(j.dev.PutBack, textPutBack))
	}
	if len(missing) > 0 {
		r.both(fmt.Sprintf(textNotPutBack, strings.Join(missing, ", ")))
	}
	if j.dev.AskBack == nil || !goesOn || err != nil {
		r.both(j.dev.WayBack)
		return nil
	}
	r.close(j)
	return r.askBack(j, *j.dev.AskBack)
}

func (r *runner) askBack(j *job, back AskBack) error {
	if back.First != "" {
		r.both(back.First)
	}
	r.say("")
	q := deckAsk(back.Ask, back.Ask+"\n"+textYesNoOther, "")
	q.Dry = "n"
	a, err := r.question(q)
	if err != nil {
		r.both(j.dev.WayBack)
		return err
	}
	j.lightsBack = fmt.Sprintf(back.Brief, deckAnswerWord(a.Result))
	if a.Result != "y" {
		r.both(back.IfNot)
	}
	return nil
}

func (r *runner) sendBack(j *job, packets []Packet) error {
	if len(packets) == 0 {
		return nil
	}
	r.note("%s Old lighting back", r.clock())
	if j.gate == nil {
		if err := r.open(j); err != nil {
			return err
		}
	}
	var failed error
	for _, p := range packets {
		err := j.gate.send(p)
		var refused *DeviceError
		if err != nil && !errors.As(err, &refused) {
			return err
		}
		failed = cmp.Or(failed, err)
	}
	return failed
}
