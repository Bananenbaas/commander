// SPDX-License-Identifier: GPL-2.0-or-later

package tray

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf16"
)

type Item struct {
	Label     string
	LabelFunc func() string
	Visible   func() bool
	Checked   func() bool
	OnClick   func()
	Separator bool
}

type Options struct {
	Icon           []byte
	FailedIcon     []byte
	AlertIcon      []byte
	Tip            string
	Items          []Item
	OnEndSession   func()
	OnClick        func()
	OnDeviceChange func()
	OnSuspend      func()
	OnResume       func()
}

const (
	mainIconID   = 1
	secondIconID = 2
)

type step int

const (
	stepNone step = iota
	stepAdd
	stepModify
	stepDelete
)

func secondStep(want, added, changed bool) step {
	switch {
	case want && !added:
		return stepAdd
	case want && changed:
		return stepModify
	case !want && added:
		return stepDelete
	}
	return stepNone
}

func eventIcon(v4 bool, wParam, lParam uintptr) uint32 {
	if v4 {
		return uint32(lParam>>16) & 0xFFFF
	}
	return uint32(wParam)
}

const (
	wmDeviceChange     = 0x0219
	dbtDevNodesChanged = 0x0007
)

func deviceChanged(wParam uintptr) bool { return wParam == dbtDevNodesChanged }

const (
	wmPowerBroadcast      = 0x0218
	pbtAPMSuspend         = 0x0004
	pbtAPMResumeAutomatic = 0x0012
)

func suspends(wParam uintptr) bool { return wParam == pbtAPMSuspend }

func resumed(wParam uintptr) bool { return wParam == pbtAPMResumeAutomatic }

const blinkEvery = 500

type shown int

const (
	shownNormal shown = iota
	shownFailed
	shownAlert
)

func shownIcon(failed, alert, hasAlert, lit bool) shown {
	switch {
	case alert && hasAlert && lit:
		return shownAlert
	case failed:
		return shownFailed
	}
	return shownNormal
}

func useMain(hasMain, failed, alert bool) bool {
	return hasMain && !failed && !alert
}

const (
	wmContextMenu = 0x007B
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	ninSelect     = 0x0400 + 0
	ninKeySelect  = 0x0400 + 1
)

type action int

const (
	actionNone action = iota
	actionMenu
	actionClick
)

func clickAction(v4 bool, event uintptr, hasOnClick bool) action {
	left, right := event == wmLButtonUp, event == wmRButtonUp
	if v4 {
		left = event == ninSelect || event == ninKeySelect
		right = event == wmContextMenu
	}
	switch {
	case left && hasOnClick:
		return actionClick
	case left || right:
		return actionMenu
	}
	return actionNone
}

const (
	maxTip   = 127
	maxInfo  = 255
	maxTitle = 63
)

func cutTip(s string) string { return cutUnits(s, maxTip) }

func cutUnits(s string, n int) string {
	used := 0
	for i, r := range s {
		w := utf16.RuneLen(r)
		if w < 0 {
			w = 1
		}
		if used+w > n {
			return s[:i]
		}
		used += w
	}
	return s
}

const maxBalloons = 5

type balloon struct {
	title, text string
	action      func()
}

func queueBalloon(q []balloon, title, text string, action func()) []balloon {
	if text == "" {
		title, text = "", title
	}
	if text == "" {
		return q
	}
	q = append(q, balloon{title, text, action})
	if len(q) > maxBalloons {
		q = append(q[:0:0], q[len(q)-maxBalloons:]...)
	}
	return q
}

type balloonClicks struct{ action func() }

func (c *balloonClicks) shown(action func()) { c.action = action }

func (c *balloonClicks) forget() { c.action = nil }

func (c *balloonClicks) click() func() {
	f := c.action
	c.action = nil
	return f
}

type entry struct {
	ID        uintptr
	Label     string
	Checked   bool
	Separator bool
}

func menuEntries(items []Item) []entry {
	es := make([]entry, 0, len(items))
	for i, it := range items {
		if it.Separator {
			es = append(es, entry{Separator: true})
			continue
		}
		if it.Visible != nil && !it.Visible() {
			continue
		}
		label := it.Label
		if it.LabelFunc != nil {
			label = it.LabelFunc()
		}
		es = append(es, entry{
			ID:      menuID(i),
			Label:   label,
			Checked: it.Checked != nil && it.Checked(),
		})
	}
	return es
}

func menuID(i int) uintptr { return uintptr(i) + 1 }

func itemIndex(items []Item, id uintptr) (int, bool) {
	if id == 0 || id > uintptr(len(items)) {
		return 0, false
	}
	i := int(id - 1)
	if items[i].Separator {
		return 0, false
	}
	return i, true
}

func pickICO(ico []byte, want int) (data []byte, size int, err error) {
	le := binary.LittleEndian
	if len(ico) < 6 || le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 {
		return nil, 0, errors.New("tray: not an ICO file")
	}
	n := int(le.Uint16(ico[4:]))
	if n == 0 {
		return nil, 0, errors.New("tray: ICO file without images")
	}
	if len(ico) < 6+16*n {
		return nil, 0, errors.New("tray: ICO directory cut short")
	}
	best, bestSize := -1, 0
	for i := 0; i < n; i++ {
		s := int(ico[6+16*i])
		if s == 0 {
			s = 256
		}
		switch {
		case best < 0,
			s >= want && (bestSize < want || s < bestSize),
			s < want && bestSize < want && s > bestSize:
			best, bestSize = i, s
		}
	}
	e := ico[6+16*best:]
	length, off := uint64(le.Uint32(e[8:])), uint64(le.Uint32(e[12:]))
	if length == 0 || off+length > uint64(len(ico)) {
		return nil, 0, fmt.Errorf("tray: ICO entry of %d pixels lies outside the file", bestSize)
	}
	return ico[off : off+length], bestSize, nil
}
