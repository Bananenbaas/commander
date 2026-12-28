// SPDX-License-Identifier: GPL-2.0-or-later

package deviceupdate

import (
	"fmt"
	"time"
)

type Source struct {
	Address   string
	Name      string
	Installed map[uint16]string
	Fetch     Fetch
}

type History struct {
	Checked  int64
	Release  uint16
	Learned  map[string]string
	Hidden   string
	Notified string
	Entries  []Entry
}

type Notice struct {
	Firmware string   `json:"firmware"`
	Date     string   `json:"date,omitempty"`
	Changes  []string `json:"changes,omitempty"`
	Checking bool     `json:"checking,omitempty"`
}

func (s Source) known() map[string]string {
	out := make(map[string]string)
	for release, version := range s.Installed {
		out[fmt.Sprintf("%04x", release)] = version
	}
	return out
}

func (h *History) baseline(source Source) string {
	if version := source.Installed[h.Release]; version != "" {
		return version
	}
	return h.Learned[fmt.Sprintf("%04x", h.Release)]
}

func (h *History) accept(source Source, entries []Entry) {
	if h.Release != 0 && h.baseline(source) == "" {
		if h.Learned == nil {
			h.Learned = make(map[string]string)
		}
		h.Learned[fmt.Sprintf("%04x", h.Release)] = entries[0].Version
	}
	oldest := entries[0].Version
	for _, known := range []map[string]string{h.Learned, source.known()} {
		for _, version := range known {
			if compare(version, oldest) < 0 {
				oldest = version
			}
		}
	}
	h.Entries = nil
	for _, e := range entries {
		if compare(e.Version, oldest) > 0 {
			h.Entries = append(h.Entries, e)
		}
	}
}

func (h *History) notice(source Source) Notice {
	var n Notice
	if h.Release == 0 {
		return n
	}
	n.Firmware = fmt.Sprintf("%x.%02x", h.Release>>8, h.Release&0xff)
	floor := h.baseline(source)
	if floor == "" {
		return n
	}
	for _, e := range h.Entries {
		if compare(e.Version, floor) <= 0 || compare(e.Version, h.Hidden) <= 0 {
			break
		}
		if n.Date == "" {
			date, err := time.Parse(time.DateOnly, e.Date)
			if err != nil {
				return n
			}
			n.Date = date.Format("January 2, 2006")
		}
		for _, line := range e.Lines {
			n.Changes = add(n.Changes, line)
		}
		if len(n.Changes) == 12 {
			break
		}
	}
	return n
}
