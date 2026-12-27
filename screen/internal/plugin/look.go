// SPDX-License-Identifier: GPL-2.0-or-later

package plugin

import (
	"path/filepath"
	"slices"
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
	name, dir, v, on, has := m.shown(*b.Shows)
	text := saying(b.Shows.Text, v, has)
	if !on && b.Shows.Text != "" {
		text = OffText(name)
	}
	if has && v.Color != nil {
		b.Color = *v.Color
	}
	if has && v.Picture != "" {
		if b.PictureText {
			b.PictureText, b.Crop = false, picture.Crop{}
		}
		b.Picture, b.Symbol, b.Title = v.Picture, "", ""
		return b
	}
	if own := pluginSymbol(b.Symbol, b.Shows.Plugin); own && v.Symbol == "" {
		b.Dim = v.Text == ""
	} else if own {
		b.Symbol = filepath.Join(dir, symbolsFolder, v.Symbol+".png")
	}
	if b.HideTitle {
		text = ""
	}
	if !b.PictureText {
		b.Picture = ""
	}
	b.Title = text
	b.Title, b.TitleSize = picture.FitTitle(b.Style(nil).OnPad())
	return b
}

func (m *Manager) Cuts(b layout.Button) bool {
	if b.Shows == nil || b.HideTitle {
		return false
	}
	_, _, v, _, has := m.shown(*b.Shows)
	if v.Picture != "" {
		return false
	}
	b.Title = saying(b.Shows.Text, v, has)
	drawn, _ := picture.FitTitle(b.Style(nil).OnPad())
	return !slices.Equal(strings.Fields(drawn), strings.Fields(b.Title))
}

func (m *Manager) shown(sv layout.PluginValue) (name, dir string, v Value, on, has bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.plugins[sv.Plugin]
	if p == nil {
		return sv.Plugin, "", v, false, false
	}
	if on = m.onLocked(sv.Plugin); on {
		v, has = p.values[sv.Value]
	}
	return p.man.Name, p.man.Dir, v, on, has
}

func saying(text string, v Value, has bool) string {
	value := NoValue
	if has && v.Picture == "" {
		value = v.Text
	}
	return strings.ReplaceAll(text, layout.ValueMark, value)
}
