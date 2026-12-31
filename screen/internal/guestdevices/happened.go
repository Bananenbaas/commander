// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"time"

	"github.com/Bananenbaas/commander/screen/internal/device"
	"github.com/Bananenbaas/commander/screen/internal/guest"
	"github.com/Bananenbaas/commander/screen/internal/layout"
)

type (
	happened any
	deed     any
)

type (
	known struct {
		id string
		on bool
	}

	begun   struct{ units []known }
	plugged struct {
		list []device.Plugged
		err  error
	}
	pluggedChanged struct{}
	switched       struct{ on map[string]bool }
	became         struct{ now guest.Now }
	found          struct {
		at guest.Place
		f  guest.Found
	}
	gone   struct{ at guest.Place }
	listed struct {
		run int
		err error
	}
	blamed     struct{ usb string }
	fileThere  struct{}
	pauseAsked struct{}
	resumed    struct{}
	stopAsked  struct{}
	stopEnded  struct{ ok bool }
	tick       struct{}
)

type (
	look  struct{}
	start struct{}
	again struct{}
	skip  struct{ numbers []string }
	list  struct{}
	end   struct{}
	put   struct {
		unit layout.Unit
		at   guest.Place
	}
	take struct{ id string }
	lose struct {
		id  string
		why device.Refusal
	}
	tell     struct{ missing string }
	fileDone struct{}
	note     struct{ text string }
	wakeAt   struct{ at time.Time }
)
