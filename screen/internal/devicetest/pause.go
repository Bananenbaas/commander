// SPDX-License-Identifier: GPL-2.0-or-later

package devicetest

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/deviceread"
)

func skipReason(err error) string {
	var blocked *BlockedError
	var open *openError
	switch {
	case errors.As(err, &blocked):
		return blocked.reason()
	case errors.Is(err, errGone):
		return "it wasn't connected anymore"
	case errors.As(err, &open):
		return "it couldn't be opened"
	}
	return "you chose to skip this device"
}

func (e *BlockedError) reason() string {
	switch {
	case e.Windows && e.Err != nil:
		return "the test couldn't check Dynamic Lighting in Windows"
	case e.Unset:
		return "Dynamic Lighting in Windows may have been on"
	case e.Windows:
		return "Dynamic Lighting in Windows was on"
	case e.Err != nil:
		return "the test couldn't check which programs were running"
	}
	last := len(e.Programs) - 1
	if last == 0 {
		return e.Programs[0] + " was running"
	}
	return strings.Join(e.Programs[:last], ", ") + " and " + e.Programs[last] + " were running"
}

func (r *runner) inUse(j *job) error {
	names, err := r.running()
	if found := programsIn(names, makerPrograms[j.group[0].Vendor], generalPrograms); err == nil && len(found) > 0 {
		return &BlockedError{Programs: found, Files: names}
	}
	return &openError{err: errors.New("another program may be using it")}
}

func (r *runner) requests(j *job, own []device.HIDCollection) (res deviceread.Result, err error) {
	first := j.group[0]
	access := r.sys.Access
	access.Stop = func() bool { return r.stopTyped() != nil }
	for {
		res = deviceread.Requests(r.noteLines(), deviceread.Device{Vendor: first.Vendor, Product: first.Product, Name: j.name, Collections: own}, access)
		if res.Stopped {
			return res, errStopped
		}
		if !res.Unopened || j.color {
			return res, nil
		}
		for _, l := range res.Summary {
			r.note("%s", r.outside(l))
		}
		held := r.inUse(j)
		if r.cools(first) {
			j.unread = skipReason(held)
			return res, nil
		}
		again, err := r.paused(j, held, r.pauseText(j, held), true)
		if err != nil {
			return res, err
		}
		if !again {
			j.unread = skipReason(held)
			return res, nil
		}
	}
}

func (r *runner) cools(c device.HIDCollection) bool {
	return slices.ContainsFunc(r.sys.Devices, func(d Device) bool {
		w := d.Watch
		return w != nil && (slices.ContainsFunc(w.Devices, func(o Device) bool { return o.is(c) }) || w.Unread != nil && w.Unread(c))
	})
}

func (r *runner) paused(j *job, why error, text string, final bool) (again bool, err error) {
	r.note("%s Paused: %s", r.clock(), r.outside(why.Error()))
	again, err = r.pause(j, text, final)
	switch {
	case err != nil:
	case again:
		r.note("%s %s", r.clock(), textTriedAgain)
	default:
		r.note("%s %s", r.clock(), textTesterSkips)
	}
	return again, err
}

func (r *runner) test(j *job, final bool) error {
	for {
		err := r.pass(j)
		text := r.pauseText(j, err)
		if text == "" {
			return err
		}
		r.close(j)
		var blocked *BlockedError
		unset := errors.As(err, &blocked) && blocked.Unset
		again, stopped := r.paused(j, err, text, final)
		if stopped != nil {
			return stopped
		}
		if !again {
			j.reason = skipReason(err)
			return errAside
		}
		if unset {
			j.looked = true
			r.note("%s", textLooked)
			for _, l := range r.windowsLightingLines(j) {
				r.note("%s", l)
			}
		}
	}
}

func (r *runner) pauseText(j *job, err error) string {
	var blocked *BlockedError
	var open *openError
	switch {
	case errors.As(err, &blocked) && blocked.Windows && blocked.Err != nil:
		return textCantCheck
	case errors.As(err, &blocked) && blocked.Unset:
		return fmt.Sprintf(textMaybeOn, j.name)
	case errors.As(err, &blocked) && blocked.Windows:
		return fmt.Sprintf(textTurnOff, j.name)
	case errors.As(err, &blocked) && blocked.Err != nil:
		return textUnchecked
	case errors.As(err, &blocked):
		others := slices.Clone(blocked.Programs)
		var texts []string
		for _, p := range j.dev.Programs {
			if i := slices.Index(others, p.Name); i >= 0 && p.Hint != "" && slices.ContainsFunc(blocked.Files, p.is) {
				others = slices.Delete(others, i, i+1)
				texts = append(texts, p.Hint)
			}
		}
		if len(others) > 0 {
			them := "it"
			if len(others) > 1 {
				them = "them"
			}
			texts = slices.Insert(texts, 0, fmt.Sprintf(textRunning, strings.Join(others, ", "), them))
		}
		return strings.Join(texts, "\n")
	case errors.Is(err, errGone):
		return fmt.Sprintf(textGone, j.name)
	case errors.As(err, &open):
		return fmt.Sprintf(textNotOpened, j.name)
	}
	return ""
}

func (r *runner) pause(j *job, text string, final bool) (again bool, err error) {
	skip := textSkip
	if final {
		skip = textSkipForGood
	}
	shown := r.sys.Now()
	for {
		r.say("")
		r.say(text)
		r.say(fmt.Sprintf(skip, j.name))
		l, err := r.line(shown, "s")
		if err != nil {
			return false, err
		}
		switch strings.ToLower(l) {
		case "":
			return true, nil
		case "s":
			return false, nil
		}
	}
}
