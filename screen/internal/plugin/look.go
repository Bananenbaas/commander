// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

const NoValue = "-"

func OffText(name string) string { return name + " is off." }

func (m *Manager) Fill(b layout.Button) layout.Button {
	if b.Shows == nil {
		return b
	}
	sv := *b.Shows
	m.mu.Lock()
	p := m.plugins[sv.Plugin]
	text := OffText(sv.Plugin)
	var v Value
	has := false
	if p != nil {
		text = OffText(p.man.Name)
		if m.onLocked(sv.Plugin) {
			v, has = p.values[sv.Value]
			text = strings.ReplaceAll(sv.Text, layout.ValueMark, NoValue)
			if has && v.Picture == "" {
				text = strings.ReplaceAll(sv.Text, layout.ValueMark, v.Text)
			}
		}
	}
	m.mu.Unlock()
	if has && v.Color != nil {
		b.Color = *v.Color
	}
	if has && v.Picture != "" {
		b.Picture, b.Symbol, b.Title = v.Picture, "", ""
		return b
	}
	b.Picture, b.Title = "", text
	fitTitle(&b)
	return b
}

func fitTitle(b *layout.Button) {
	fits := func() bool {
		ok, err := picture.TitleFits(b.Style(nil))
		return ok || err != nil
	}
	if fits() {
		return
	}
	b.TitleSize = picture.SizeSmall
	for !fits() {
		r := []rune(b.Title)
		if len(r) <= 1 {
			b.Title = ""
			return
		}
		b.Title = string(r[:len(r)-1])
	}
}
