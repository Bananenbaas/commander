// SPDX-License-Identifier: GPL-2.0-or-later

package displaypad

import (
	"slices"

	"github.com/Bananenbaas/commander/screen/internal/layout"
)

func (l *loop) tellInView() {
	if l.d.InView == nil {
		return
	}
	var shown []layout.PluginValue
	if l.shown != "" {
		for _, b := range l.setup.Pad.Buttons[l.shown] {
			if b.Shows != nil {
				shown = append(shown, *b.Shows)
			}
		}
	}
	if !slices.Equal(shown, l.inView) {
		l.inView = shown
		l.d.InView(shown)
	}
}
