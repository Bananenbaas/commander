// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"strings"

	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

// NoValue stands for the value in a button's text while the plugin has
// not given one.
const NoValue = "-"

// OffText is what a button shows while its plugin is off or not there:
// "<plugin> is off.".
func OffText(name string) string { return name + " is off." }

// Fill returns b as it is to be drawn now: for a button that shows a
// plugin value, its text with the value in it, in the plugin's colour when
// it gives one, or the plugin's picture. Any other button is returned as
// it is. A text that does not fit is drawn small, and cut when it does not
// fit then either.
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
		if e := m.entries[sv.Plugin]; e.On && e.Asked {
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

// fitTitle makes b's title fit: at its own size, else small, else cut.
func fitTitle(b *layout.Button) {
	fits := func() bool {
		ok, err := picture.TitleFits(b.Style(nil))
		return ok || err != nil // a font that cannot be read fails when drawn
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

// FillConfig returns cfg with every button filled (Fill); cfg is not
// changed. A nil cfg is nil.
func (m *Manager) FillConfig(cfg *layout.Config) *layout.Config {
	if cfg == nil {
		return nil
	}
	out := *cfg
	out.Profiles = make([]layout.Profile, len(cfg.Profiles))
	for i, p := range cfg.Profiles {
		p.Buttons = append([]layout.Button(nil), p.Buttons...)
		for j, b := range p.Buttons {
			p.Buttons[j] = m.Fill(b)
		}
		out.Profiles[i] = p
	}
	return &out
}
