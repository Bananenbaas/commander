// SPDX-License-Identifier: GPL-2.0-or-later

package guestdevices

import (
	"context"
	"testing"
	"time"

	"github.com/Bananenbaas/commander/screen/internal/guest"
)

func (r *rig) linesOf(what string, do func()) int {
	r.Helper()
	r.mu.Lock()
	before := len(r.lines)
	r.mu.Unlock()
	do()
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := len(r.lines) - before; n > 20 {
		r.Errorf("%s: %d lines, the last ones %q", what, n, r.lines[len(r.lines)-5:])
	}
	return len(r.lines) - before
}

func (r *rig) hourOf(every func()) func() {
	return func() {
		for range 60 {
			every()
			r.d.PluggedChanged()
			time.Sleep(time.Minute)
		}
	}
}

func TestAnHourWithTroubleGivesFewLines(t *testing.T) {
	onRig(t, func(r *rig) {
		r.light(keyboardID, desktop, "#FF0000")
		r.p.set(func() { r.p.noFile = true })
		r.p.plugsIn(theKeyboard)
		r.linesOf("the file is missing", func() { r.begins(); r.hourOf(func() {})() })

		r.p.set(func() { r.p.noFile = false })
		r.d.FileIsThere(context.Background())
		tells := func(state guest.State, reasons string) func() {
			return r.hourOf(func() {
				r.p.mu.Lock()
				defer r.p.mu.Unlock()
				for _, u := range r.p.uses {
					u.says(says(state, reasons))
				}
			})
		}
		r.linesOf("the maker's program holds it", tells("held", "maker_software"))
		r.linesOf("it hangs", tells("silent", ""))
		r.linesOf("firmware that nobody tried", tells("ready", "firmware"))
		r.linesOf("USB can't be listed", func() {
			r.mu.Lock()
			r.lookFails = true
			r.mu.Unlock()
			r.hourOf(func() {})()
		})
	})
}
